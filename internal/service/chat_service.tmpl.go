package service

import (
	"context"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

// ChatService 是前端看到的 AI 入口。两条硬约束（spec §6、计划二 §0.7）：
//  1. 凭据只以构造参数与内存字段存在——不入库、不作任何方法的返回值、
//     不写成导出字段（Wails 会把导出字段序列化给前端）。
//  2. 本文件 import internal/ai，反过来不行：ai 层不认识服务与设置。
type ChatService struct {
	store       *store.Store
	settings    *SettingsService
	runner      *ai.Runner
	factory     ai.ModelFactory
	emitter     ai.Emitter
	credentials credentialStore
	registry    *ai.ToolRegistry
	confirmer   *ai.ConfirmGate
}

// NewChatService 接收 runner 而不是自己 new：组合根要持有同一个实例做关窗清理，
// 又不能把清理方法暴露成 Wails 服务方法（那会给前端多一个不该有的能力）。
// 参数列表是绑定层的稳定面，不在这里加 store 注入参数；测试用包内构造函数。
func NewChatService(s *store.Store, settings *SettingsService, envCredential string, factory ai.ModelFactory, emitter ai.Emitter, runner *ai.Runner, registry *ai.ToolRegistry, confirmer *ai.ConfirmGate) *ChatService {
	return newChatServiceWithStore(s, settings, factory, emitter, runner, registry, confirmer, newMemoryCredentialStore(envCredential))
}

func newChatServiceWithStore(s *store.Store, settings *SettingsService, factory ai.ModelFactory, emitter ai.Emitter, runner *ai.Runner, registry *ai.ToolRegistry, confirmer *ai.ConfirmGate, credentials credentialStore) *ChatService {
	return &ChatService{
		store:       s,
		settings:    settings,
		runner:      runner,
		factory:     factory,
		emitter:     emitter,
		credentials: credentials,
		registry:    registry,
		confirmer:   confirmer,
	}
}

func (svc *ChatService) currentCredential() string {
	return svc.credentials.Get()
}

// HasCredential 只回答"有没有凭据"，绝不把凭据本身返回给前端。
// 方法名里不出现 key/api 字样：绑定层的守卫会 grep 生成物（含注释），"凭据"这个词无害。
func (svc *ChatService) HasCredential() (bool, error) {
	return svc.credentials.Has(), nil
}

// SetCredential 是内存覆盖，空串表示清除。绝不落库：settings 表白名单里没有相关键，
// 这里也不新开键（TestCredentialNeverLeaksThroughSettingsDump 钉着行数）。
func (svc *ChatService) SetCredential(credential string) error {
	svc.credentials.Set(credential)
	return nil
}

// --- 会话 CRUD：纯转发，但码必须透传（不包 fmt.Errorf("%w")，见包注释）---

// ListSessions 只列当前工作区的会话。工作区是前端从 UI store 传进来的，
// 不放在服务里记"上次用的"——那会让多个窗口互相改对方的当前值。
func (svc *ChatService) ListSessions(workspaceID int64) ([]*model.ChatSession, error) {
	return svc.store.Chat.ListSessionsIn(workspaceID)
}

// CreateSession 的 title 由前端按当前语言给（locales 的 chat.newSession），
// Go 不硬编码任何语言的默认标题——那是把 i18n 做反了。
func (svc *ChatService) CreateSession(workspaceID int64, title string) (*model.ChatSession, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, apperr.New(apperr.ValidationFailed, "session title is required")
	}
	if _, err := svc.store.Workspace.Get(workspaceID); err != nil {
		return nil, err
	}
	cfg, err := svc.settings.AIConfig()
	if err != nil {
		return nil, err
	}
	id, err := svc.store.Chat.CreateSessionIn(title, cfg.Model, workspaceID)
	if err != nil {
		return nil, err
	}
	return svc.store.Chat.GetSession(id)
}

func (svc *ChatService) RenameSession(id int64, title string) error {
	return svc.store.Chat.RenameSession(id, strings.TrimSpace(title))
}

func (svc *ChatService) DeleteSession(id int64) error { return svc.store.Chat.DeleteSession(id) }

// Messages 取整段历史给 UI（不是 AI 的截断上下文，那条是 RecentMessages）。
func (svc *ChatService) Messages(id int64) ([]*model.ChatMessage, error) {
	return svc.store.Chat.AllMessages(id)
}

// --- 运行 ---

// Send 起一轮对话并立刻返回；token、工具、错误、结束都走注册事件。
// 前置顺序是刻意的：校验文本 → 读设置 → 查凭据 → 建模型 → 落用户消息 → 起 Runner。
// 建模型放在落库之前，因为"没配好就跑"不该在库里留一条没有回答的用户消息。
func (svc *ChatService) Send(sessionID int64, userText string) error {
	text := strings.TrimSpace(userText)
	if text == "" {
		return apperr.New(apperr.ValidationFailed, "message is empty")
	}
	// 占位检查放在任何写库之前：Runner.Start 自己也会挡（它给的也是 validation.failed），
	// 但那时用户消息已经落库了——一条没有回答的行会留在历史里，下次整段重放给模型。
	if svc.runner.Busy() {
		return apperr.New(apperr.ValidationFailed, "a run is already in progress")
	}
	cfg, err := svc.settings.AIConfig()
	if err != nil {
		return err
	}
	if cfg.BaseURL == "" || cfg.Model == "" {
		return apperr.New(apperr.ValidationFailed, "ai baseUrl and model must be configured")
	}
	credential := svc.currentCredential()
	if credential == "" {
		return apperr.New(apperr.AIKeyMissing, "no credential configured")
	}
	cm, err := svc.factory(context.Background(), ai.ModelConfig{
		BaseURL: cfg.BaseURL, Model: cfg.Model, APIKey: credential,
		Temperature: cfg.Temperature, Timeout: time.Duration(cfg.Timeout) * time.Second,
	})
	if err != nil {
		return err
	}
	// 工作区从会话反查，不信前端另传的 id：会话归属和工作区记忆/技能必须同出一源。
	session, err := svc.store.Chat.GetSession(sessionID)
	if err != nil {
		return err
	}
	workspaceID := session.WorkspaceID
	// 工具只读用户为工作区选的目录（没有则回落历史默认目录）；
	// 目录不存在时工具自己返回可读错误，Send 不替用户创建路径。
	dir, err := svc.store.Workspace.ResolveDir(workspaceID)
	if err != nil {
		return err
	}
	instruction, enabled, err := svc.workspaceContext(workspaceID)
	if err != nil {
		return err
	}
	files := &workspaceFileSource{dir: dir}
	scope := ai.ToolScope{
		SessionID:   sessionID,
		WorkspaceID: workspaceID,
		Items:       &demoItemSource{repo: svc.store.Demo, workspaceID: workspaceID},
		Files:       files,
		Writes:      files,
	}
	if svc.registry == nil {
		return apperr.New(apperr.ValidationFailed, "tool registry is not configured")
	}
	tools, err := svc.registry.Resolve(ai.WithToolScope(context.Background(), scope), enabled)
	if err != nil {
		return err
	}
	history, err := svc.store.Chat.RecentMessages(sessionID, cfg.ContextN)
	if err != nil {
		return err
	}
	if _, err := svc.store.Chat.AppendMessage(sessionID, "user", text, ""); err != nil {
		return err
	}
	return svc.runner.Start(ai.RunParams{
		Instruction: instruction,
		Model:       cm,
		Tools:       tools,
		History:     toSchemaMessages(history),
		UserText:    text,
		Emitter:     svc.emitter,
		SessionID:   sessionID,
		ModelName:   cfg.Model,
		// 落库与事件是同一次收尾的两件事：saveTrace 自己吞掉写失败（见 chat_trace.go），
		// 所以这一轮的结果不受诊断数据影响。
		OnTrace: svc.saveTrace,
		Finish: func(assistantText string) error {
			_, err := svc.store.Chat.AppendMessage(sessionID, "assistant", assistantText, "")
			return err
		},
	})
}

// Stop 取消当前轮次；没有在跑时返回 false，不报错。
// 取消后这轮的半截文本不落库（口径在 ai.RunParams.Finish 的注释里）。
func (svc *ChatService) Stop() (bool, error) {
	return svc.runner.Cancel(), nil
}

func (svc *ChatService) Busy() (bool, error) {
	return svc.runner.Busy(), nil
}

// ConfirmTool 回传 ai:confirm 的用户决定。id 已处理/已超时时返回 false，
// 不报错：重复点击不该在 UI 上弹一个无意义的失败提示。
func (svc *ChatService) ConfirmTool(id string, approved bool) (bool, error) {
	if svc.confirmer == nil {
		return false, nil
	}
	return svc.confirmer.Resolve(id, approved), nil
}

// workspaceContext 把工作区的记忆与启用的技能拼进系统提示词，并给出工具开关。
// 这段文本是用户可编辑的数据，不是代码——它位于提示词末尾，覆盖不了前面的固定指令措辞。
func (svc *ChatService) workspaceContext(workspaceID int64) (string, map[string]bool, error) {
	memory, err := svc.store.Workspace.Memory(workspaceID)
	if err != nil {
		return "", nil, err
	}
	skills, err := svc.store.Workspace.Skills(workspaceID, false)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	b.WriteString(ai.Instruction)
	if strings.TrimSpace(memory) != "" {
		b.WriteString("\n\n以下是本工作区的记忆，只在本工作区生效：\n")
		b.WriteString(memory)
	}
	enabled := make(map[string]bool, len(skills))
	for _, sk := range skills {
		if sk.Kind == model.SkillKindTool {
			enabled[sk.Name] = sk.Enabled
			continue
		}
		if sk.Enabled && strings.TrimSpace(sk.Content) != "" {
			b.WriteString("\n\n工作区技能「")
			b.WriteString(sk.Name)
			b.WriteString("」：\n")
			b.WriteString(sk.Content)
		}
	}
	return b.String(), enabled, nil
}

// toSchemaMessages 只映 user/assistant 且内容非空的行。
// 工具行不进上下文：那是过程，重放它等于让模型以为那次调用的结果还看得到。
func toSchemaMessages(rows []*model.ChatMessage) []*schema.Message {
	out := make([]*schema.Message, 0, len(rows))
	for _, r := range rows {
		if r == nil || strings.TrimSpace(r.Content) == "" {
			continue
		}
		switch r.Role {
		case "user":
			out = append(out, schema.UserMessage(r.Content))
		case "assistant":
			out = append(out, schema.AssistantMessage(r.Content, nil))
		}
	}
	return out
}

// demoItemSource 把 store.DemoRepo 适配成 ai.ItemSource。
// 这是本包唯一知道"工具的数据从哪来"的地方——模板用户接自己的表时改这一个类型。
type demoItemSource struct {
	repo        *store.DemoRepo
	workspaceID int64
}

func (d *demoItemSource) QueryItems(name string, limit int) ([]ai.ItemRow, error) {
	res, err := d.repo.ListIn(store.ListQuery{Page: 1, Size: limit, Search: name}, d.workspaceID)
	if err != nil {
		return nil, err
	}
	rows := make([]ai.ItemRow, 0, len(res.Items))
	for _, it := range res.Items {
		if it == nil {
			continue
		}
		rows = append(rows, ai.ItemRow{Name: it.Name, Price: it.Price, Quantity: it.Quantity})
	}
	return rows, nil
}
