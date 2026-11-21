package ai

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// withTraceHandler 装一次全局 handler，用例结束清干净。
// 全局 handler 是进程级的：不清的话用例之间会互相累加，第二个用例收到两遍事件。
func withTraceHandler(t *testing.T) {
	t.Helper()
	// InitCallbackHandlers 标了 Deprecated，但测试里重置全局状态的语义正是"覆盖"，
	// 用 AppendGlobalHandlers 做不到清空。这里只用它做前置，不参与生产路径。
	callbacks.InitCallbackHandlers(nil)
	RegisterTraceHandler()
	t.Cleanup(func() { callbacks.InitCallbackHandlers(nil) })
}

// waitTrace 等 ai:trace。它排在 done/error 之后，所以不能复用 wait()——
// 那个函数一看到 done 就返回，会漏掉随后到的 trace。
// 收 emitter 的接口而不是 *recEmitter：本文件里还有只需要一个快照的定制 emitter。
func waitTrace(t *testing.T, e interface{ snapshot() ([]string, []any) }) TraceEvent {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		names, datas := e.snapshot()
		for i := len(names) - 1; i >= 0; i-- {
			if names[i] == EventTrace {
				if ev, ok := datas[i].(TraceEvent); ok {
					return ev
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("5s 内没等到 ai:trace")
	return TraceEvent{}
}

// 一轮完整的"模型要工具 → 工具执行 → 模型复述"必须留下三条 step，
// 且 handler 只被调用一次（compose 层注入与组件自身注入如果都生效会翻倍）。
func TestTraceCapturesModelAndToolSteps(t *testing.T) {
	withTraceHandler(t)

	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model:     &fakeToolModel{toolName: "query_items", reply: "有的，三件"},
		Tools:     fakeTools(t, noItems{}),
		UserText:  "有货吗",
		Emitter:   e,
		SessionID: 42,
		ModelName: "gpt-4o-mini",
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	ev := waitTrace(t, e)
	if ev.SessionID != 42 {
		t.Errorf("SessionID = %d, want 42", ev.SessionID)
	}
	if ev.Model != "gpt-4o-mini" {
		t.Errorf("Model = %q, want 调用方传进来的 gpt-4o-mini", ev.Model)
	}
	if ev.Failure != "" {
		t.Errorf("成功轮次的 Failure 应当为空，得到 %q", ev.Failure)
	}

	var models, tools int
	for _, s := range ev.Steps {
		t.Logf("step kind=%s name=%q status=%s dur=%dms pt=%d ct=%d detail=%q result=%q",
			s.Kind, s.Name, s.Status, s.DurationMS, s.PromptTokens, s.CompletionTokens, s.Detail, s.Result)
		switch s.Kind {
		case TraceKindModel:
			models++
			// 回调只能报实现名（"OpenAI" / "ChatModel"），设置页里的真名必须由调用方带进来。
			if s.Name != "gpt-4o-mini" {
				t.Errorf("model step 名 = %q, want gpt-4o-mini", s.Name)
			}
		case TraceKindTool:
			tools++
			if s.Name != "query_items" {
				t.Errorf("tool step 名 = %q, want query_items", s.Name)
			}
			// 工具入参必须留在 Detail 上：排查"模型传错参数"靠的就是它。
			if s.Detail == "" {
				t.Error("tool step 的入参为空，Detail 应当带上 ArgumentsInJSON")
			}
		}
		if s.Status != TraceStatusOK {
			t.Errorf("%s/%s 状态 = %s, want ok", s.Kind, s.Name, s.Status)
		}
		if s.DurationMS < 0 {
			t.Errorf("%s/%s 耗时 = %d，不该为负", s.Kind, s.Name, s.DurationMS)
		}
	}
	// 第一轮要工具、第二轮复述：两次模型调用夹一次工具调用。
	if models != 2 || tools != 1 {
		t.Fatalf("采到 %d 次模型调用 / %d 次工具调用，want 2 / 1（翻倍说明 handler 被重复注入）", models, tools)
	}
	// 引出工具调用的那一轮正文是空的，Result 得列出它要了哪些工具——
	// 否则抽屉里那一行是空白，看不出这一轮到底干了什么。
	var planned bool
	for _, s := range ev.Steps {
		if s.Kind == TraceKindModel && strings.Contains(s.Result, "query_items") {
			planned = true
		}
	}
	if !planned {
		t.Errorf("没有任何模型 step 标出它要了 query_items：%+v", ev.Steps)
	}
}

// trace 必须排在 done 之后：前端 onDone 会重读历史并 reset 流式气泡，
// trace 先到的话抽屉会在正文还没落定时就定稿。
func TestTraceIsEmittedAfterDone(t *testing.T) {
	withTraceHandler(t)

	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model:     &fakeToolModel{toolName: "query_items", reply: "好的"},
		Tools:     fakeTools(t, noItems{}),
		UserText:  "hi",
		Emitter:   e,
		SessionID: 7,
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitTrace(t, e)

	names, _ := e.snapshot()
	var traceAt, doneAt = -1, -1
	for i, n := range names {
		switch n {
		case EventTrace:
			traceAt = i
		case EventDone:
			doneAt = i
		}
	}
	if traceAt < 0 || doneAt < 0 {
		t.Fatalf("缺事件：trace=%d done=%d 序列=%v", traceAt, doneAt, names)
	}
	if traceAt < doneAt {
		t.Fatalf("trace 应在 done 之后，序列=%v", names)
	}
}

// 一轮失败时 trace 仍要发，且整轮失败原因落在 Failure 上。
func TestTraceMarksFailure(t *testing.T) {
	withTraceHandler(t)

	e := &recEmitter{}
	r := NewRunner()
	cause := errors.New("upstream boom")
	if err := r.Start(RunParams{
		Model:     &toolThenFailModel{toolName: "query_items", cause: cause},
		Tools:     fakeTools(t, noItems{}),
		UserText:  "hi",
		Emitter:   e,
		SessionID: 8,
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	ev := waitTrace(t, e)
	if ev.Failure == "" {
		t.Fatal("失败轮次的 Failure 不该为空")
	}
	var failed int
	for _, s := range ev.Steps {
		if s.Status == TraceStatusFailed {
			failed++
		}
	}
	if failed == 0 {
		t.Fatalf("失败轮次里至少该有一条 failed step，得到 %+v", ev.Steps)
	}
}

// 落库钩子的两个契约：拿到的是同一份快照，且必须赶在 ai:trace 之前被调。
// 顺序反了，前端收到事件回头读库会看不到刚刚这一轮（服务层的读路径靠的正是这个先后）。
func TestOnTraceRunsBeforeEvent(t *testing.T) {
	withTraceHandler(t)

	e := &orderEmitter{}
	var saved []TraceEvent
	r := NewRunner()
	if err := r.Start(RunParams{
		Model:     &fakeToolModel{toolName: "query_items", reply: "好的"},
		Tools:     fakeTools(t, noItems{}),
		UserText:  "hi",
		Emitter:   e,
		SessionID: 21,
		OnTrace: func(ev TraceEvent) {
			e.mark("persist")
			saved = append(saved, ev)
		},
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitTrace(t, e)

	if len(saved) != 1 {
		t.Fatalf("OnTrace 调了 %d 次, want 1", len(saved))
	}
	if got := e.orderSnapshot(); len(got) != 2 || got[0] != "persist" || got[1] != "emit" {
		t.Fatalf("调用顺序 = %v, want [persist emit]", got)
	}
	// 两份内容必须一致：不是"另采一份"，而是同一份快照。
	if saved[0].SessionID != 21 || len(saved[0].Steps) == 0 {
		t.Fatalf("OnTrace 拿到的快照不完整：%+v", saved[0])
	}
}

// orderEmitter 只记"什么时候发生了什么"，用来断言落库与发事件的先后。
type orderEmitter struct {
	mu    sync.Mutex
	order []string
	trace []TraceEvent
}

func (e *orderEmitter) mark(what string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.order = append(e.order, what)
}

func (e *orderEmitter) Emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ev, ok := data.(TraceEvent); ok && name == EventTrace {
		e.order = append(e.order, "emit")
		e.trace = append(e.trace, ev)
	}
}

func (e *orderEmitter) orderSnapshot() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.order...)
}

// snapshot 只为满足 waitTrace 的取数形状：order 里混着 "persist"/"emit"，
// 真正的载荷在 trace 里，按同样顺序拼出来即可。
func (e *orderEmitter) snapshot() ([]string, []any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	names := make([]string, 0, len(e.order))
	datas := make([]any, 0, len(e.trace))
	for _, step := range e.order {
		if step == "emit" {
			names = append(names, EventTrace)
		}
	}
	for i := range e.trace {
		datas = append(datas, e.trace[i])
	}
	return names, datas
}

// usageModel 每帧都带服务端回的 usage（模拟开了 include_usage 的端点）。
// 存在的意义：钉住"TokenUsage 走 ResponseMeta 兜底"这条路——openai adapter
// 不填 model.CallbackOutput.TokenUsage，只把 usage 塞在 Message.ResponseMeta 里。
type usageModel struct{}

func (u *usageModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return u, nil
}

func (u *usageModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return u.message("hi"), nil
}

func (u *usageModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{u.message("hi")}), nil
}

func (u *usageModel) message(content string) *schema.Message {
	m := schema.AssistantMessage(content, nil)
	m.ResponseMeta = &schema.ResponseMeta{
		Usage: &schema.TokenUsage{PromptTokens: 7, CompletionTokens: 3, TotalTokens: 10},
	}
	return m
}

func TestTraceReadsTokenUsageFromResponseMeta(t *testing.T) {
	withTraceHandler(t)

	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model:     &usageModel{},
		Tools:     fakeTools(t, noItems{}),
		UserText:  "hi",
		Emitter:   e,
		SessionID: 11,
		ModelName: "gpt-4o-mini",
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	ev := waitTrace(t, e)
	if ev.PromptTokens != 7 || ev.CompletionTokens != 3 || ev.TotalTokens != 10 {
		t.Fatalf("token 汇总 = %d/%d/%d，want 7/3/10（走 ResponseMeta 兜底）",
			ev.PromptTokens, ev.CompletionTokens, ev.TotalTokens)
	}
}
