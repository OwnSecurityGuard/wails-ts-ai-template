package ai

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

// recEmitter 记录发出的事件。Emit 必须是并发安全的：drive 在别的 goroutine 里。
type recEmitter struct {
	mu    sync.Mutex
	names []string
	datas []any
}

func (e *recEmitter) Emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.names = append(e.names, name)
	e.datas = append(e.datas, data)
}

func (e *recEmitter) snapshot() ([]string, []any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.names...), append([]any(nil), e.datas...)
}

// tokens 拼出所有 ai:token 的文本；空串 chunk 会在这里现形。
func (e *recEmitter) tokens() string {
	_, datas := e.snapshot()
	var b strings.Builder
	for _, d := range datas {
		if te, ok := d.(TokenEvent); ok {
			b.WriteString(te.Delta)
		}
	}
	return b.String()
}

// wait 轮询到终态事件（ai:done 或 ai:error）为止。
// 不用 channel：drive 里 done 与 error 都可能一条都不发（早退），超时比死等好诊断。
func wait(t *testing.T, e *recEmitter) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		names, _ := e.snapshot()
		for _, n := range names {
			if n == EventDone || n == EventError {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("5s 内没等到 ai:done 或 ai:error")
}

// fakeToolModel 完全离线：第一轮要工具（工具名由字段决定），第二轮把工具结果复述出来。
// 三个方法的形状是探针里跑通的（probe-eino/fake_test.go），WithTools 返回自己即可。
type fakeToolModel struct {
	toolName string
	reply    string
}

func (f *fakeToolModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return f, nil
}

func (f *fakeToolModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if hasToolResult(in) {
		return schema.AssistantMessage(f.reply, nil), nil
	}
	return schema.AssistantMessage("", f.calls()), nil
}

func (f *fakeToolModel) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if hasToolResult(in) {
		// 中间那条空 chunk 是真实存在的（§0.8 D）：collector 必须跳过它。
		// 切片按 rune 走：reply 是中文，按字节切会劈开一个汉字的中间字节。
		r := []rune(f.reply)
		return schema.StreamReaderFromArray([]*schema.Message{
			schema.AssistantMessage(string(r[:2]), nil),
			schema.AssistantMessage("", nil),
			schema.AssistantMessage(string(r[2:]), nil),
		}), nil
	}
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("", f.calls())}), nil
}

func (f *fakeToolModel) calls() []schema.ToolCall {
	return []schema.ToolCall{{.Opn}}ID: "call-1", Function: schema.FunctionCall{Name: f.toolName, Arguments: `{}`{{.Cls}}}
}

func hasToolResult(msgs []*schema.Message) bool {
	for _, m := range msgs {
		if m != nil && m.Role == schema.Tool {
			return true
		}
	}
	return false
}

// toolThenFailModel 第一轮要工具，拿到工具结果的第二轮报错。
// 存在的意义：让"工具已经成功返回、随后整轮因别的原因失败"这个顺序可测——
// 只有这个顺序能看出 pending 有没有在 role=tool 事件后被清空。
type toolThenFailModel struct {
	toolName string
	cause    error
}

func (f *toolThenFailModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return f, nil
}

func (f *toolThenFailModel) call() []schema.ToolCall {
	return []schema.ToolCall{{.Opn}}ID: "call-1", Function: schema.FunctionCall{Name: f.toolName, Arguments: `{}`{{.Cls}}}
}

func (f *toolThenFailModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if hasToolResult(in) {
		return nil, f.cause
	}
	return schema.AssistantMessage("", f.call()), nil
}

func (f *toolThenFailModel) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if hasToolResult(in) {
		return nil, f.cause
	}
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("", f.call())}), nil
}

// slowModel 每 200ms 发一条 chunk、一共 20 条，且听 ctx：
// 用来测取消，也用来测"一轮还在跑时第二次 Start 被拒"。
// schema.Pipe + sw.Send(nil, ctx.Err()) 的形状来自探针 cancelprobe/main.go:49-66。
type slowModel struct{}

func (s *slowModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) { return s, nil }

func (s *slowModel) Generate(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	select {
	case <-time.After(200 * time.Millisecond):
		return schema.AssistantMessage("generated-done", nil), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *slowModel) Stream(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		for i := 0; i < 20; i++ {
			timer := time.NewTimer(200 * time.Millisecond)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				sw.Send(nil, ctx.Err())
				return
			}
			timer.Stop()
			if sw.Send(schema.AssistantMessage("c", nil), nil) {
				return
			}
		}
	}()
	return sr, nil
}

func fakeTools(t *testing.T, src ItemSource) []tool.BaseTool {
	t.Helper()
	tools, err := Tools(src)
	if err != nil {
		t.Fatalf("Tools: %v", err)
	}
	return tools
}

type noItems struct{}

func (noItems) QueryItems(string, int) ([]ItemRow, error) {
	return []ItemRow{{.Opn}}Name: "item-01", Price: 2.5, Quantity: 42{{.Cls}}, nil
}

func TestRunTranslatesToolsAndTokens(t *testing.T) {
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	err := r.Start(RunParams{
		Model:     &fakeToolModel{toolName: "current_time", reply: "库存 42 件"},
		Tools:     fakeTools(t, noItems{}),
		UserText:  "库存多少",
		Emitter:   e,
		SessionID: 42,
		Finish:    func(text string) error { finished = append(finished, text); return nil },
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	var toolStatus []string
	var tokenCount int
	for i, n := range names {
		switch n {
		case EventTool:
			te := datas[i].(ToolEvent)
			toolStatus = append(toolStatus, te.Status+":"+te.Name)
			if te.SessionID != 42 {
				t.Errorf("工具事件 sessionId = %d, want 42", te.SessionID)
			}
		case EventToken:
			tokenCount++
			te := datas[i].(TokenEvent)
			if te.Delta == "" {
				t.Errorf("发出了空 token chunk")
			}
			if te.SessionID != 42 {
				t.Errorf("token 事件 sessionId = %d, want 42", te.SessionID)
			}
		case EventDone:
			if de, ok := datas[i].(DoneEvent); !ok || de.SessionID != 42 {
				t.Errorf("done 事件 = %#v, want DoneEvent{SessionID:42}", datas[i])
			}
		}
	}
	if tokenCount == 0 {
		t.Fatal("一轮有文本的回答应至少发一枚 token")
	}
	// 实测的形状：calling 与 called 是两个事件（§0.8 D 的形状表，勘误 E9）。
	want := []string{"calling:current_time", "called:current_time"}
	if strings.Join(toolStatus, ",") != strings.Join(want, ",") {
		t.Errorf("工具事件序列 = %v, want %v", toolStatus, want)
	}
	if got := e.tokens(); got != "库存 42 件" {
		t.Errorf("token 拼接 = %q, want %q", got, "库存 42 件")
	}
	if names[len(names)-1] != EventDone {
		t.Errorf("最后一个事件 = %q, want %q", names[len(names)-1], EventDone)
	}
	if len(finished) != 1 || finished[0] != "库存 42 件" {
		t.Errorf("Finish 收到 %v, want [库存 42 件]", finished)
	}
	if r.Busy() {
		t.Error("结束后 Busy 应为 false")
	}
	// 终态事件发完必须能再起一轮：end() 只在 drive 的 defer 里跑，
	// 光看 Busy 断言不出"下一轮真被接受"，第二次 Start 才是那门炮。
	e2 := &recEmitter{}
	if err := r.Start(RunParams{
		Model: &fakeToolModel{toolName: "current_time", reply: "第二轮"}, Tools: fakeTools(t, noItems{}), UserText: "再来", Emitter: e2,
	}); err != nil {
		t.Errorf("结束后第二次 Start 应被接受，得到 %v", err)
	}
	wait(t, e2)
}

// splitToolModel 是 fakeToolModel 的拆帧版：真实端点把一次 tool_call 拆成两帧发——
// 第一帧带 id+name（arguments 空），续帧只带 arguments 增量，id 与 name 都是空串
// （§0.8 D 的形状，Task 29 的 mock-openai-server 就照这个形状写）。
// fakeToolModel 一帧发完，所以拆帧这条路一直没被测到：collector 对每一帧都发 calling，
// 续帧那条空 name 的 calling 会在前端多出一枚永远停在「正在调用」的幽灵芯片，
// 还会把 pending 顶成空壳——工具真失败时该补成 failed 的那枚芯片反而补不到。
type splitToolModel struct {
	toolName string
	reply    string
}

func (s *splitToolModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return s, nil
}

func (s *splitToolModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if hasToolResult(in) {
		return schema.AssistantMessage(s.reply, nil), nil
	}
	return schema.AssistantMessage("", s.firstFrame()), nil
}

func (s *splitToolModel) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if hasToolResult(in) {
		r := []rune(s.reply)
		return schema.StreamReaderFromArray([]*schema.Message{
			schema.AssistantMessage(string(r[:2]), nil),
			schema.AssistantMessage("", nil),
			schema.AssistantMessage(string(r[2:]), nil),
		}), nil
	}
	idx := 0
	return schema.StreamReaderFromArray([]*schema.Message{
		{Role: schema.Assistant, ToolCalls: s.firstFrame()},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{
			{Index: &idx, Function: schema.FunctionCall{Name: "", Arguments: "{}"}},
		}},
	}), nil
}

func (s *splitToolModel) firstFrame() []schema.ToolCall {
	idx := 0
	return []schema.ToolCall{{.Opn}}Index: &idx, ID: "call-1", Type: "function", Function: schema.FunctionCall{Name: s.toolName, Arguments: ""{{.Cls}}}
}

func TestSplitToolCallFrameEmitsOneCallingChip(t *testing.T) {
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	err := r.Start(RunParams{
		Model:    &splitToolModel{toolName: "current_time", reply: "库存 42 件"},
		Tools:    fakeTools(t, noItems{}),
		UserText: "库存多少",
		Emitter:  e,
		Finish:   func(text string) error { finished = append(finished, text); return nil },
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	var toolStatus []string
	for i, n := range names {
		if n == EventTool {
			te := datas[i].(ToolEvent)
			toolStatus = append(toolStatus, te.Status+":"+te.Name)
		}
	}
	want := []string{"calling:current_time", "called:current_time"}
	if strings.Join(toolStatus, ",") != strings.Join(want, ",") {
		t.Errorf("工具事件序列 = %v, want %v（续帧不该再发一条 calling）", toolStatus, want)
	}
	if len(finished) != 1 || finished[0] != "库存 42 件" {
		t.Errorf("Finish 收到 %v, want [库存 42 件]", finished)
	}
}

// 工具返回带码错误时 ADK 不发 role=tool 事件，而是中断整轮：
// 实测 errors.As 能取回 *apperr.Error，而错误文本里不含码（§0.8 D），
// 所以必须按码分类，并把还挂在 pending 上的 calling chip 补成 failed。
func TestRunEmitsFailedToolEventAndCodedError(t *testing.T) {
	// 长消息：既要钉住"芯片的 detail 也过 clip"，也要证明芯片截断不影响 ai:error 的原文。
	long := strings.Repeat("响", toolDetailLimit+50)
	failing, err := utils.InferTool("boom", "always fails",
		func(_ context.Context, _ *currentTimeInput) (*currentTimeOutput, error) {
			return nil, apperr.New(apperr.AIToolFailed, long)
		})
	if err != nil {
		t.Fatalf("InferTool: %v", err)
	}
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	if err := r.Start(RunParams{
		// 模型要调 "boom"，而 "boom" 这个工具一定失败——工具名对上才会真的执行它。
		Model:    &fakeToolModel{toolName: "boom", reply: "不该走到这里"},
		Tools:    []tool.BaseTool{failing},
		UserText: "跑一下",
		Emitter:  e,
		Finish:   func(text string) error { finished = append(finished, text); return nil },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	if names[len(names)-1] != EventError {
		t.Fatalf("最后事件 = %q, want %q（全量事件 %v）", names[len(names)-1], EventError, names)
	}
	ee := datas[len(datas)-1].(ErrorEvent)
	// 实测 errors.As 能从 ADK 的 [NodeRunError] 包装里取回 *apperr.Error，
	// 而错误文本不含码——所以这里期望的是工具自己的码，不是兜底的 ai.model_call_failed。
	if ee.Code != apperr.AIToolFailed {
		t.Errorf("码 = %q, want %q", ee.Code, apperr.AIToolFailed)
	}
	if ee.Msg != long {
		t.Errorf("ai:error 的 Msg 应原样透传 %d rune，得到 %d rune", len([]rune(long)), len([]rune(ee.Msg)))
	}
	// 还挂在 pending 上的 calling chip 必须被补成 failed，前端才不用自己推断。
	var sawFailed bool
	for i, n := range names[:len(names)-1] {
		te := datas[i].(ToolEvent)
		if n == EventTool && te.Status == ToolStatusFailed {
			sawFailed = true
			// events.go 把 detail 的上限写成载荷契约，failed 分支也得上这道闸。
			if want := toolDetailLimit + 1; len([]rune(te.Detail)) != want {
				t.Errorf("failed 芯片的 detail = %d rune, want %d（含省略号）", len([]rune(te.Detail)), want)
			}
		}
	}
	if !sawFailed {
		t.Errorf("没有发出 status=failed 的工具事件：%v", names)
	}
	if len(finished) != 0 {
		t.Errorf("出错时不该落库，Finish 收到 %v", finished)
	}
}

// 取消口径（§0.8 D）：普通 context.WithCancel 这条路 errors.Is(err, context.Canceled) 为 true，
// 不引 adk.WithCancel()（那条给 *adk.CancelError，还要解释 Mode）。
// 取消不半截落库：Finish 一次都不该被调。
func TestCancelEmitsRunCancelledAndDoesNotPersist(t *testing.T) {
	e := &recEmitter{}
	var finished []string
	r := NewRunner()
	if err := r.Start(RunParams{
		Model:    &slowModel{},
		Tools:    fakeTools(t, noItems{}),
		UserText: "说长一点",
		Emitter:  e,
		Finish:   func(text string) error { finished = append(finished, text); return nil },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// 等到至少一条 token 再取消：证明"流跑起来了才掐"。
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(e.tokens()) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if len(e.tokens()) == 0 {
		t.Fatal("没收到任何 token，取消测试没测到东西")
	}
	if !r.Cancel() {
		t.Fatal("Cancel() 想要 true")
	}
	wait(t, e)

	names, datas := e.snapshot()
	if names[len(names)-1] != EventError {
		t.Fatalf("最后事件 = %q, want %q", names[len(names)-1], EventError)
	}
	ee := datas[len(datas)-1].(ErrorEvent)
	if ee.Code != apperr.AICancelled {
		t.Errorf("码 = %q, want %q", ee.Code, apperr.AICancelled)
	}
	if len(finished) != 0 {
		t.Errorf("取消不该落库，Finish 收到 %v", finished)
	}
	// 迭代器会自己收尾（实测），drive 退出时 end() 已经把 running 清掉。
	deadline2 := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline2) && r.Busy() {
		time.Sleep(10 * time.Millisecond)
	}
	if r.Busy() {
		t.Error("取消后 Busy 应归 false")
	}
}

// 同时只允许一轮：第二次的错误码是 validation.failed，不是"静默忽略"。
// 前端要据此禁用发送按钮，模板也得有个说得过去的行为。
func TestSecondStartWhileRunningIsRejected(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{Model: &slowModel{}, Tools: fakeTools(t, noItems{}), UserText: "第一轮", Emitter: e}); err != nil {
		t.Fatalf("Start#1: %v", err)
	}
	// Start 返回时 running 已经置上（锁内赋值，go 语句在其之后），所以这里不用等。
	if !r.Busy() {
		t.Fatal("Start 返回后 Busy 应立即为 true")
	}
	err := r.Start(RunParams{Model: &slowModel{}, Tools: fakeTools(t, noItems{}), UserText: "第二轮", Emitter: e})
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Errorf("第二次 Start 的码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	if !r.Cancel() {
		t.Error("Cancel 想要 true")
	}
}

// 没有 Finish 也能跑（Finish 是可选回调，nil 时不落库但不能 panic）。
func TestRunWithoutFinish(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{Model: &fakeToolModel{toolName: "current_time", reply: "无回调"}, Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: e}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)
}

// Finish 出错（比如库里那行被删了）要变成 ai:error，不能悄悄吞掉、也不能发 ai:done。
func TestFinishErrorBecomesErrorEvent(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model: &fakeToolModel{toolName: "current_time", reply: "要落库的文本"}, Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: e,
		Finish: func(string) error { return apperr.New(apperr.DBNotFound, "session gone") },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)
	names, datas := e.snapshot()
	last := datas[len(datas)-1].(ErrorEvent)
	if names[len(names)-1] != EventError || last.Code != apperr.DBNotFound {
		t.Fatalf("想要 db.not_found 的错误事件，得到 %v / %+v", names, last)
	}
}

// classify 的取消判定必须在 apperr 判定之前：工具被掐时返回的正是 ctx.Err()，
// 顺序反了会被归成 ai.model_call_failed。
func TestClassifyOrderPrefersCancel(t *testing.T) {
	wrapped := errors.Join(apperr.New(apperr.AIToolFailed, "x"), context.Canceled)
	ee, _ := classify(wrapped, ToolEvent{CallId: "c1", Name: "boom", Status: ToolStatusCalling})
	if ee.Code != apperr.AICancelled {
		t.Fatalf("码 = %q, want %q", ee.Code, apperr.AICancelled)
	}
}

// 兜底分支（既不是取消也没有码）此前零覆盖：实测把 classify 最后一行的
// AIModelCall 改成 AIKeyMissing，整个套件照绿。供应商返回 4xx/5xx 时走的正是这条，
// 所以 Msg 要原样透传——那是用户唯一能看到的诊断信息。
// failed 必须是 nil：一句普通错误不是工具引起的，乱补芯片会把已完成的 chip 涂红。
func TestClassifyPlainErrorFallsBackToModelCall(t *testing.T) {
	ee, failed := classify(errors.New("HTTP 500 boom"), ToolEvent{CallId: "c1", Name: "current_time", Status: ToolStatusCalling})
	if ee.Code != apperr.AIModelCall {
		t.Errorf("码 = %q, want %q", ee.Code, apperr.AIModelCall)
	}
	if ee.Msg != "HTTP 500 boom" {
		t.Errorf("Msg = %q, want 原样透传 %q", ee.Msg, "HTTP 500 boom")
	}
	if failed != nil {
		t.Errorf("普通错误不该补工具事件，得到 %+v", *failed)
	}
}

// 工具已经 called 之后，pending 必须清空：classify 的 apperr 分支只在还挂着
// calling 时补 failed。这条端到端同时钉住 consume 里的 c.pending = ToolEvent{}
// 和 classify 里的 Status != calling 判断——实测删掉任意一处，本条转红。
func TestNoFailedChipAfterCompletedTool(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model: &toolThenFailModel{toolName: "current_time",
			// 码随便挑一个既不是兜底也不是工具的：本条要区分"apperr 分支取到的码"
			// 和"兜底的 ai.model_call_failed"，用 AIModelCall 就分辨不出来了。
			cause: apperr.New(apperr.DBNotFound, "第二轮炸了")},
		Tools:    fakeTools(t, noItems{}),
		UserText: "先查再报错",
		Emitter:  e,
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)

	names, datas := e.snapshot()
	last := datas[len(datas)-1].(ErrorEvent)
	if names[len(names)-1] != EventError || last.Code != apperr.DBNotFound {
		t.Fatalf("想要 db.not_found 的错误事件，得到 %v / %+v", names, last)
	}
	for i := range names[:len(names)-1] {
		if te, ok := datas[i].(ToolEvent); ok && te.Status == ToolStatusFailed {
			t.Errorf("工具已 called，仍补出 failed 芯片：%+v（全量事件 %v）", te, names)
		}
	}
}

// NewAgent 失败（实测 nil 模型 → adk 的 `agent 'Model' is required`）必须带着码回来：
// 裸错误过 Wails 边界会序列化成 `{}`，前端只拿到一个查不到文案的空码。
func TestStartCodesAgentConstructionFailure(t *testing.T) {
	r := NewRunner()
	err := r.Start(RunParams{Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: &recEmitter{}})
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q（原文 %v）", apperr.Code(err), apperr.ValidationFailed, err)
	}
	if r.Busy() {
		t.Error("构造失败的一轮不该把 Runner 置成 running")
	}
}

// 空 Emitter 会在 drive 的 goroutine 里 panic，而别的 goroutine 里的 panic 直接打死进程。
// 所以 Start 必须在起 goroutine 之前把它挡成一个返回的错误——本条在缺守卫时是崩溃，不是普通失败。
func TestStartRejectsNilEmitter(t *testing.T) {
	r := NewRunner()
	err := r.Start(RunParams{Model: &fakeToolModel{toolName: "current_time", reply: "没人收事件"}, Tools: fakeTools(t, noItems{}), UserText: "hi"})
	if apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.ValidationFailed)
	}
	if r.Busy() {
		t.Error("被拒的一轮不该把 Runner 置成 running")
	}
}

// Finish 里返回普通错误是真实场景（xorm 写失败给的 sqlite 错误没有码）。
// 无码不能变成空码事件：前端按 t('errors:') 查文案，空串永远查不到。
func TestFinishUncodedErrorGetsDBCode(t *testing.T) {
	e := &recEmitter{}
	r := NewRunner()
	if err := r.Start(RunParams{
		Model: &fakeToolModel{toolName: "current_time", reply: "要落库的文本"}, Tools: fakeTools(t, noItems{}), UserText: "hi", Emitter: e,
		Finish: func(string) error { return errors.New("disk on fire") },
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait(t, e)
	names, datas := e.snapshot()
	last := datas[len(datas)-1].(ErrorEvent)
	if names[len(names)-1] != EventError || last.Code != apperr.DBInitFailed {
		t.Fatalf("想要 db.init_failed 的错误事件，得到 %v / %+v", names, last)
	}
	if last.Msg != "disk on fire" {
		t.Errorf("Msg = %q, want 原样透传 %q", last.Msg, "disk on fire")
	}
}

// detail 封顶是事件契约的一部分：工具结果整段进事件太占。
// 按 rune 截：按字节截会把中文劈成半个字，前端拿到乱码。
func TestClipCapsToolDetail(t *testing.T) {
	if got := clip("库存 42 件"); got != "库存 42 件" {
		t.Errorf("短文本不该被改，得到 %q", got)
	}
	exact := strings.Repeat("商", toolDetailLimit)
	if got := clip(exact); got != exact {
		t.Errorf("恰好到上限的文本不该被截，得到 %d rune", len([]rune(got)))
	}
	got := clip(strings.Repeat("商", toolDetailLimit+10))
	if len([]rune(got)) != toolDetailLimit+1 {
		t.Errorf("长度 = %d rune, want %d", len([]rune(got)), toolDetailLimit+1)
	}
	if !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, exact) {
		t.Errorf("截断结果 = %q, want 前 %d 个 rune + 省略号", got, toolDetailLimit)
	}
}
