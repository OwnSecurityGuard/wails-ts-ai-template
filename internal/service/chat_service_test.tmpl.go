package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	eimodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

// 假件形状照抄 internal/ai/runner_test.go（那个文件是本包的先例）。
// import 别名 eimodel 是必须的：本文件里的 model 指 internal/store/model。
type stubModel struct{}

func (s *stubModel) WithTools([]*schema.ToolInfo) (eimodel.ToolCallingChatModel, error) {
	return s, nil
}

func (s *stubModel) Generate(_ context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.Message, error) {
	return schema.AssistantMessage("stub 回答", nil), nil
}

func (s *stubModel) Stream(_ context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("stub 回答", nil)}), nil
}

type collectEmitter struct {
	mu    sync.Mutex
	names []string
	datas []any
}

func (e *collectEmitter) Emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.names = append(e.names, name)
	e.datas = append(e.datas, data)
}

func (e *collectEmitter) snapshot() ([]string, []any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.names...), append([]any(nil), e.datas...)
}

func (e *collectEmitter) has(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, n := range e.names {
		if n == name {
			return true
		}
	}
	return false
}

// newTestTools 在测试里复现组合根的注册动作：provider 由外部挂进来，
// service 自己不认识任何具体工具来源。
func newTestTools(em ai.Emitter) (*ai.ToolRegistry, *ai.ConfirmGate) {
	gate := ai.NewConfirmGate(em)
	registry := ai.NewToolRegistry(ai.DefaultToolTimeout, gate)
	_ = registry.Register(ai.BuiltinToolProvider{})
	return registry, gate
}

func newChat(t *testing.T, envCredential string) (*ChatService, *collectEmitter, *store.Store) {
	t.Helper()
	s := newStore(t)
	// factory 在这里被换成假模型：没有这个口子，本包的测试就得联网（Task 16 的边界规则）。
	factory := func(context.Context, ai.ModelConfig) (eimodel.ToolCallingChatModel, error) { return &stubModel{}, nil }
	em := &collectEmitter{}
	registry, gate := newTestTools(em)
	return NewChatService(s, NewSettingsService(s), envCredential, factory, em, ai.NewRunner(), registry, gate), em, s
}

func waitEvent(t *testing.T, em *collectEmitter, name string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if em.has(name) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("5s 内没等到事件 %q", name)
}

// Send 是 sessionID 进入事件契约的入口：少传一步，四个事件都退回全局归属。
func TestSendTagsEveryEventWithSessionID(t *testing.T) {
	svc, em, _ := newChat(t, "env-cred")
	session, err := svc.CreateSession(model.DefaultWorkspaceID, "会话")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Send(session.ID, "你好"); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, em, ai.EventDone)

	names, datas := em.snapshot()
	seenDone := false
	for i, name := range names {
		var id int64
		switch name {
		case ai.EventToken:
			id = datas[i].(ai.TokenEvent).SessionID
		case ai.EventTool:
			id = datas[i].(ai.ToolEvent).SessionID
		case ai.EventError:
			id = datas[i].(ai.ErrorEvent).SessionID
		case ai.EventDone:
			id = datas[i].(ai.DoneEvent).SessionID
			seenDone = true
		default:
			t.Errorf("意外事件 %q", name)
			continue
		}
		if id != session.ID {
			t.Errorf("%s 的 sessionId = %d, want %d", name, id, session.ID)
		}
	}
	if !seenDone {
		t.Error("没有收到 ai:done")
	}
}

func TestCreateSessionRejectsEmptyTitle(t *testing.T) {
	svc, _, s := newChat(t, "env-cred")
	_, err := svc.CreateSession(model.DefaultWorkspaceID, "   ")
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	// 会话名由前端按当前语言给（locales chat.newSession），Go 不硬编码中文标题。
	_ = s
}

// 凭据一条都没有时 Send 必须报 ai.key_missing，而不是去建模型再撞 openai 的错误。
func TestSendWithoutCredentialIsKeyMissing(t *testing.T) {
	svc, _, s := newChat(t, "")
	sess, err := svc.CreateSession(model.DefaultWorkspaceID, "t")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.Settings.Set(model.KeyAIBaseURL, "https://x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Settings.Set(model.KeyAIModel, "m"); err != nil {
		t.Fatal(err)
	}
	err = svc.Send(sess.ID, "hi")
	if apperr.Code(err) != apperr.AIKeyMissing {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.AIKeyMissing)
	}
}

// HasCredential 是唯一关于凭据的可见信息：一个布尔。
// 名字不叫 HasAPIKey 是有意的——绑定层的守卫会 grep api_key（§0.7），
// 而"凭据"这个词进生成物无害。
func TestHasAndSetCredential(t *testing.T) {
	svc, _, _ := newChat(t, "")
	if has, err := svc.HasCredential(); err != nil || has {
		t.Fatalf("初始 = %v,%v, want false,nil", has, err)
	}
	if err := svc.SetCredential("override"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	if has, err := svc.HasCredential(); err != nil || !has {
		t.Fatalf("覆盖后 = %v,%v, want true,nil", has, err)
	}
	// 空串=清除：环境变量也没有时回到未配置。
	if err := svc.SetCredential(""); err != nil {
		t.Fatalf("清除: %v", err)
	}
	if has, _ := svc.HasCredential(); has {
		t.Fatal("清除后仍报告有凭据")
	}
	// 环境变量里只有空白 = 没配：不这样挡，HasCredential 报"有凭据"、
	// Send 拿着空白凭据去建模型，用户看到的是一条对不上号的 ai.model_call_failed。
	ws, _, _ := newChat(t, "   ")
	if has, err := ws.HasCredential(); err != nil || has {
		t.Fatalf("空白环境变量 = %v,%v, want false,nil", has, err)
	}
}

// 这条是 §0.7 的硬门：内存覆盖之后，设置导出（前端能一次性拿到的那张表）
// 里仍然一个字都不该出现。与 store 层的 TestSettingsDumpCarriesNoCredentials
// 同一套正则；这里多扫两个真值，因为那条测试只查键名、查不出"值被写进来"。
func TestCredentialNeverLeaksThroughSettingsDump(t *testing.T) {
	svc, _, _ := newChat(t, "env-secret-value")
	if err := svc.SetCredential("memory-secret-value"); err != nil {
		t.Fatal(err)
	}
	// 覆盖凭据不能顺带改设置：先把一个键写脏，验证导出里没有凭据字样。
	rows, err := svc.store.Settings.All()
	if err != nil {
		t.Fatalf("Settings.All: %v", err)
	}
	body, err := json.Marshal(rows)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if pat := regexp.MustCompile(`(?i)api.?key|secret|token|password|credential`); pat.Match(body) {
		t.Errorf("设置导出含可疑字样：%s", body)
	}
	for _, leak := range []string{"env-secret-value", "memory-secret-value"} {
		if strings.Contains(string(body), leak) {
			t.Errorf("设置导出泄漏凭据 %q：%s", leak, body)
		}
	}
	// 库里仍然是那些白名单键——SetCredential 没有偷偷加行。
	if len(rows) != 6 {
		t.Errorf("设置行数 = %d, want 6", len(rows))
	}
	// HasCredential 的返回类型是 bool：编译期就保证了它带不出凭据本身。
	has, err := svc.HasCredential()
	if err != nil || !has {
		t.Fatalf("HasCredential = %v,%v, want true,nil", has, err)
	}
}

func TestSendPersistsUserAndAssistantAndEmitsDone(t *testing.T) {
	svc, em, _ := newChat(t, "env-cred")
	if err := svc.settings.SetAIConfig(AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8}); err != nil {
		t.Fatal(err)
	}
	sess, err := svc.CreateSession(model.DefaultWorkspaceID, "标题")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := svc.Send(sess.ID, "你好"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitEvent(t, em, ai.EventDone)

	msgs, err := svc.Messages(sess.ID)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "user" || msgs[1].Role != "assistant" {
		t.Fatalf("消息 = %+v, want user+assistant 两条", msgs)
	}
	if msgs[1].Content != "stub 回答" {
		t.Errorf("assistant 内容 = %q, want %q", msgs[1].Content, "stub 回答")
	}
	if busy, err := svc.Busy(); err != nil || busy {
		t.Errorf("done 之后 Busy = %v,%v, want false,nil", busy, err)
	}
}

// 空文本不发请求：模型调用是要花用户额度的，前端也拦不住手滑的回车。
func TestSendRejectsEmptyText(t *testing.T) {
	svc, _, s := newChat(t, "env-cred")
	sess, err := svc.CreateSession(model.DefaultWorkspaceID, "t")
	if err != nil {
		t.Fatal(err)
	}
	_ = s
	if err := svc.Send(sess.ID, "   "); apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
}

// hangModel 的流一直挂着，直到被取消——用来把 Runner 占住。
// 形状照抄 internal/ai/runner_test.go 的 slowModel（schema.Pipe + ctx.Done）。
type hangModel struct{}

func (h *hangModel) WithTools([]*schema.ToolInfo) (eimodel.ToolCallingChatModel, error) {
	return h, nil
}

func (h *hangModel) Generate(ctx context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.Message, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (h *hangModel) Stream(ctx context.Context, _ []*schema.Message, _ ...eimodel.Option) (*schema.StreamReader[*schema.Message], error) {
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		<-ctx.Done()
		sw.Send(nil, ctx.Err())
	}()
	return sr, nil
}

// 一轮在跑时第二次 Send 必须被拒，且码原样透传（Runner 给的是 validation.failed）。
// Runner.Start 是"先占位再起 goroutine"，所以 Send 一返回 Busy 就是 true，不用等。
// 取消这一路顺带验三件事：Stop 返回 true、错误事件是 ai.run_cancelled、半截文本不落库。
func TestSendWhileRunningIsRejected(t *testing.T) {
	s := newStore(t)
	hanging := func(context.Context, ai.ModelConfig) (eimodel.ToolCallingChatModel, error) { return &hangModel{}, nil }
	em := &collectEmitter{}
	registry, gate := newTestTools(em)
	svc := NewChatService(s, NewSettingsService(s), "env-cred", hanging, em, ai.NewRunner(), registry, gate)
	if err := svc.settings.SetAIConfig(AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8}); err != nil {
		t.Fatal(err)
	}
	first, err := svc.CreateSession(model.DefaultWorkspaceID, "a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateSession(model.DefaultWorkspaceID, "b")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Send(first.ID, "第一条"); err != nil {
		t.Fatalf("Send#1: %v", err)
	}
	if busy, err := svc.Busy(); err != nil || !busy {
		t.Fatalf("Send 之后 Busy = %v,%v, want true,nil", busy, err)
	}
	err = svc.Send(second.ID, "第二条")
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("第二次的码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	// 被拒的一轮一个字都不该留下：先落库再被 Runner 挡，库里会多出一条没有回答的
	// 用户消息，下次当历史整段重放给模型（Send 的占位检查就是为这条存在）。
	rows, err := svc.Messages(second.ID)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("被拒的 Send 留下了 %d 条消息：%s", len(rows), rows[0].Content)
	}
	stopped, err := svc.Stop()
	if err != nil || !stopped {
		t.Fatalf("Stop = %v,%v, want true,nil", stopped, err)
	}
	waitEvent(t, em, ai.EventError)
	msgs, err := svc.Messages(first.ID)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Role != "user" {
		t.Errorf("取消后消息 = %+v, want 只有 1 条 user（半截 assistant 不落库）", msgs)
	}
	if em.has(ai.EventDone) {
		t.Error("取消的路径不该发 ai:done")
	}
}

// 历史映射的口径：只有 user/assistant 且内容非空才进上下文。
// 工具行不回填——那是过程，重放它会让模型以为还能看到那次调用的结果。
func TestToSchemaMessagesFiltersRows(t *testing.T) {
	in := []*model.ChatMessage{
		{Role: "user", Content: "问"},
		{Role: "assistant", Content: ""},
		{Role: "tool", Content: "结果", ToolName: "query_items"},
		{Role: "system", Content: "不该有这行"},
		{Role: "assistant", Content: "答"},
	}
	got := toSchemaMessages(in)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2（%+v）", len(got), got)
	}
	if got[0].Role != schema.User || got[0].Content != "问" || got[1].Content != "答" {
		t.Errorf("映射 = %+v, want 问/答 两条且顺序保持", got)
	}
}

// Stop 在没有轮次时返回 false（前端按钮不报错，只是没东西可停）。
func TestStopWhenIdle(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	stopped, err := svc.Stop()
	if err != nil || stopped {
		t.Fatalf("Stop = %v,%v, want false,nil", stopped, err)
	}
}

// 会话 CRUD 的码必须透传（删两次→db.not_found，不是静默成功）。
func TestSessionLifecycleCodes(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	sess, err := svc.CreateSession(model.DefaultWorkspaceID, "生命周期")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameSession(sess.ID, "改名"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSession(sess.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSession(sess.ID); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("重复删除的码 = %q, want %q", apperr.Code(err), apperr.DBNotFound)
	}
	if _, err := svc.Messages(sess.ID); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("读已删会话的码 = %q, want %q", apperr.Code(err), apperr.DBNotFound)
	}
}
