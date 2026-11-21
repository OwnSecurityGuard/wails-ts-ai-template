package service

import (
	"log"
	"time"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

// 运行记录的读写都在这个文件里：写是 ai 层的 OnTrace 钩子，读是抽屉的历史查询。
// 放在 chat_service.go 之外，是为了让"聊天主流程"和"诊断数据"各自的边界清楚。

const (
	// defaultTraceLimit 是抽屉默认取多少轮：一屏能翻完，又不会一次拉两百条 step。
	defaultTraceLimit = 20
	// maxWorkspaceTraces 是独立观察窗一次最多拉多少轮。跨会话没有"每会话 50 条"的天然上限，
	// 这里给个硬顶，免得长期使用后开窗口就是一次大查询。
	maxWorkspaceTraces = 200
)

// TraceRun 是落库后的一条运行记录。ID 与时间来自库，Trace 的内容与 ai:trace 的载荷
// 完全同形——前端两条路径（刚跑完收到的事件、历史回看读到的行）共用一个渲染器。
//
// 刻意不从 store 的 model.AITrace 直接绑定出去：那样前端会看到两张表的结构，
// 而它只该看到"一轮运行"这一个概念。
type TraceRun struct {
	ID        int64         `json:"id"`
	CreatedAt time.Time     `json:"createdAt"`
	Trace     ai.TraceEvent `json:"trace"`
}

// Traces 返回某个会话的运行记录，新的在前，给抽屉做历史回看。
// limit 只做收窄不做兜底：<=0 取默认值，超过每会话保留上限按上限算（库里也没有更多）。
func (svc *ChatService) Traces(sessionID int64, limit int) ([]TraceRun, error) {
	if limit <= 0 {
		limit = defaultTraceLimit
	}
	if limit > store.TraceKeepPerSession {
		limit = store.TraceKeepPerSession
	}
	details, err := svc.store.Trace.ListBySession(sessionID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]TraceRun, 0, len(details))
	for _, d := range details {
		if d == nil || d.Run == nil {
			continue
		}
		out = append(out, TraceRun{
			ID:        d.Run.ID,
			CreatedAt: d.Run.CreatedAt,
			Trace:     toTraceEvent(d.Run, d.Steps),
		})
	}
	return out, nil
}

// WorkspaceTraces 返回整个工作区最近的运行记录，新的在前，给独立 trace 窗口用。
// 会话标题不在这里拼：Trace.Trace.SessionID 已经能定位会话，窗口自己拿会话列表做映射，
// 服务层就不必为"显示用字段"再查一遍库。
func (svc *ChatService) WorkspaceTraces(workspaceID int64, limit int) ([]TraceRun, error) {
	if limit <= 0 {
		limit = defaultTraceLimit
	}
	if limit > maxWorkspaceTraces {
		limit = maxWorkspaceTraces
	}
	details, err := svc.store.Trace.ListByWorkspace(workspaceID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]TraceRun, 0, len(details))
	for _, d := range details {
		if d == nil || d.Run == nil {
			continue
		}
		out = append(out, TraceRun{
			ID:        d.Run.ID,
			CreatedAt: d.Run.CreatedAt,
			Trace:     toTraceEvent(d.Run, d.Steps),
		})
	}
	return out, nil
}

// saveTrace 是 ai.RunParams.OnTrace 的实现：一轮收尾时把快照落库。
//
// 写失败只记日志，不改这一轮的结果——用户消息与回答已经落库，诊断数据是附加物。
// 也不借 ai:error 上报：那会让一次成功的对话在界面上多出一条红色错误条，
// 代价远大于丢掉一份 trace。GUI 构建里 stderr 没人看，但这里没有别的通道，
// 和 main.go 的关窗分支同口径。
func (svc *ChatService) saveTrace(ev ai.TraceEvent) {
	steps := make([]*model.AITraceStep, 0, len(ev.Steps))
	for i, s := range ev.Steps {
		steps = append(steps, &model.AITraceStep{
			// Seq 用切片下标而不是另一个计时器：ADK 会并行执行同帧的 tool_calls，
			// 采集侧只有"追加顺序"是确定的。
			Seq:              i,
			Kind:             s.Kind,
			Name:             s.Name,
			Detail:           s.Detail,
			Result:           s.Result,
			Status:           s.Status,
			DurationMS:       s.DurationMS,
			PromptTokens:     s.PromptTokens,
			CompletionTokens: s.CompletionTokens,
			Error:            s.Error,
		})
	}
	run := &model.AITrace{
		SessionID:        ev.SessionID,
		Model:            ev.Model,
		DurationMS:       ev.DurationMS,
		PromptTokens:     ev.PromptTokens,
		CompletionTokens: ev.CompletionTokens,
		TotalTokens:      ev.TotalTokens,
		Failure:          ev.Failure,
	}
	if err := svc.store.Trace.Save(run, steps); err != nil {
		log.Printf("save ai trace (session %d): %v", ev.SessionID, err)
	}
}

// toTraceEvent 把两行表拼回事件形状。Steps 保证非 nil：前端拿到 null 会在 .map 上炸。
func toTraceEvent(run *model.AITrace, steps []*model.AITraceStep) ai.TraceEvent {
	ev := ai.TraceEvent{
		SessionID:        run.SessionID,
		Model:            run.Model,
		DurationMS:       run.DurationMS,
		PromptTokens:     run.PromptTokens,
		CompletionTokens: run.CompletionTokens,
		TotalTokens:      run.TotalTokens,
		Failure:          run.Failure,
		Steps:            make([]ai.TraceStep, 0, len(steps)),
	}
	if ev.TotalTokens == 0 {
		// 老行的兜底：P0 时期只存过 prompt/completion，别让抽屉显示"合计 0"。
		ev.TotalTokens = ev.PromptTokens + ev.CompletionTokens
	}
	for _, s := range steps {
		if s == nil {
			continue
		}
		ev.Steps = append(ev.Steps, ai.TraceStep{
			Kind:             s.Kind,
			Name:             s.Name,
			Detail:           s.Detail,
			Result:           s.Result,
			Status:           s.Status,
			DurationMS:       s.DurationMS,
			PromptTokens:     s.PromptTokens,
			CompletionTokens: s.CompletionTokens,
			Error:            s.Error,
		})
	}
	return ev
}
