package ai

import (
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

// Emitter 是本包对"往外发事件"的全部要求。
// 生产实现是 main 里的惰性 emitter（Task 20）；测试实现是 append 到切片的假 emitter。
type Emitter interface {
	Emit(name string, data any)
}

// RunParams 是一次运行的全部输入。历史、模型、工具都由调用方备好——
// ai 层不认识 store，也不认识设置页（§1.1 的边界）。
type RunParams struct {
	Model model.ToolCallingChatModel
	Tools []tool.BaseTool
	// Instruction 是完整系统提示词；空串时 ai.NewAgent 用固定模板提示词。
	// 工作区记忆与启用的技能说明由 service 层拼好后传进来。
	Instruction string
	History     []*schema.Message
	UserText    string
	Emitter     Emitter
	// SessionID 只是事件的归属标识，不提供并发能力：Runner 仍是单轮单例。
	SessionID int64
	// ModelName 是设置页里的模型名，只用于 trace 的标题。
	// 不能指望 callback 给：compose 层注入的 CallbackInput 里 Config 是 nil
	// （实测 openai adapter v0.1.13 只调 EnsureRunInfo，不填 Config.Model），
	// 所以 RunInfo.Type 只会是 "OpenAI" 这种实现名。调用方知道真名，就传进来。
	ModelName string
	// Finish 只在整轮成功且有文本时被调一次；返回 error 就转成 ai:error。
	// 取消与出错都不调它：半截的 assistant 文本不落库（模板口径，README 会写）。
	Finish func(assistantText string) error
	// OnTrace 在快照定稿之后、ai:trace 发出之前被调一次，用来落库（可选）。
	//
	// 顺序是刻意的：前端收到 ai:trace 就去读历史，那一刻行必须已经在库里，
	// 否则抽屉会少掉刚刚这一轮。它不返回 error——诊断数据是尽力而为，
	// 写失败不该把一条已经成功的回答变成红色错误条（调用方自己记日志）。
	OnTrace func(TraceEvent)
}

// toolDetailLimit 给 ai:tool 的 detail 封顶：工具结果整段进事件太占，
// 前端 chip 只需要能看出来"调了什么、大概拿到什么"。
const toolDetailLimit = 200

// Runner 保证同时只有一轮在跑，并持有取消句柄。
// 取消用普通 context（不用 adk.WithCancel()）：实测那条路上 errors.Is(ev.Err, context.Canceled)
// 为 true、分类简单，且迭代器会自己收尾（§0.8 D 的 A/B/C/D 四用例）。
type Runner struct {
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	// wg 只等 drive 收尾：关窗时若正在流式生成，必须先取消再等它跑完 defer end()/Finish，
	// 否则 OnShutdown 里的 db.Close() 会抢在 AppendMessage 之前（实测偶发的写已关闭库）。
	wg sync.WaitGroup
}

func NewRunner() *Runner { return &Runner{} }

// Busy 报告是否有轮次在跑。
func (r *Runner) Busy() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Cancel 取消当前轮次；没有在跑的轮次时返回 false（前端的停止按钮可能点后移一下）。
// 不在这里把 running 置 false：drive 的 defer end() 才是唯一清状态的地方，
// 否则事件还没发完 Busy 就假绿了，第二次 Start 会插进来。
func (r *Runner) Cancel() bool {
	r.mu.Lock()
	cancel := r.cancel
	running := r.running
	r.mu.Unlock()
	if !running || cancel == nil {
		return false
	}
	cancel()
	return true
}

// Start 起一轮运行并立刻返回；结果全部经 Emitter 异步送出。
// 模型/工具/历史是参数，所以"起不来"能在调用方当场报错，不用等事件。
func (r *Runner) Start(p RunParams) error {
	// 先挡空 Emitter：drive 在 goroutine 里调 p.Emitter.Emit，nil 会 panic，
	// 而 panic 在别的 goroutine 里是当场终止整个进程——组合根传错参数不该把应用打死。
	if p.Emitter == nil {
		return apperr.New(apperr.ValidationFailed, "emitter is required")
	}
	// trace 挂在本轮 runCtx 上：全局 handler（组合根 init 里注册一次）从 ctx 取到它，
	// 不用全局 map 按 sessionId 找——多窗口并发时会串。见 trace.go。
	trace := newTrace(p.ModelName)
	runCtx, cancel := context.WithCancel(withTrace(context.Background(), trace))

	agent, err := NewAgent(runCtx, p.Model, p.Tools, p.Instruction)
	if err != nil {
		cancel()
		// 必须给码：裸错误过 Wails 边界会序列化成 `{}`（apperr.go 的注释那条实测），
		// 前端只能拿到 t('errors:') 查不到的空串。NewAgent 的失败是配置级
		// （实测 nil 模型 → adk 的 `agent 'Model' is required`），归 validation.failed。
		return apperr.New(apperr.ValidationFailed, "build agent: "+err.Error())
	}
	runner := adk.NewRunner(runCtx, adk.RunnerConfig{Agent: agent, EnableStreaming: true})
	// 复制一份 history 再追加：append 到调用方的切片上会踩它的底层数组。
	msgs := append(append([]*schema.Message{}, p.History...), schema.UserMessage(p.UserText))

	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		cancel()
		return apperr.New(apperr.ValidationFailed, "a run is already in progress")
	}
	r.running, r.cancel = true, cancel
	r.wg.Add(1)
	r.mu.Unlock()

	go func() {
		defer r.wg.Done()
		r.drive(runCtx, cancel, trace, runner, msgs, p)
	}()
	return nil
}

// Shutdown 取消当前轮次并等 drive 彻底退出。OnShutdown 必须在关 SQLite 之前调它。
// ctx 到期表示模型不响应取消（例如卡在不理 ctx 的第三方库）——返回错误让上层记日志，
// 但不能无限等：关窗不能被一个坏模型拖死。
func (r *Runner) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) end() {
	r.mu.Lock()
	r.running, r.cancel = false, nil
	r.mu.Unlock()
}

// drive 是唯一消费事件循环的地方。
// 注意 runCtx 与 cancel 都传进来：cancel 在早退分支（NewAgent 之后的构造失败）里
// 也必须被调用，否则每轮都泄一个 context（govet 不报，本机又跑不了 -race，见 §0.8 G）。
func (r *Runner) drive(runCtx context.Context, cancel context.CancelFunc, trace *Trace, runner *adk.Runner, msgs []*schema.Message, p RunParams) {
	defer cancel()
	defer r.end()

	c := &collector{emitter: p.Emitter, sessionID: p.SessionID, pendingByID: map[string]ToolEvent{}}
	iter := runner.Run(runCtx, msgs)
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if err := c.consume(ev); err != nil {
			c.fail(err)
			emitTrace(trace, p, err)
			return
		}
	}

	text := c.text.String()
	if text != "" && p.Finish != nil {
		if err := p.Finish(text); err != nil {
			code := apperr.Code(err)
			if code == "" {
				code = apperr.DBInitFailed
			}
			c.emitter.Emit(EventError, ErrorEvent{SessionID: c.sessionID, Code: code, Msg: err.Error()})
			emitTrace(trace, p, err)
			return
		}
	}
	c.emitter.Emit(EventDone, DoneEvent{SessionID: c.sessionID})
	emitTrace(trace, p, nil)
}

// emitTrace 在一轮收尾之后发快照。顺序是刻意的：done/error 先到，前端的
// 重读历史与 reset 先跑完，抽屉再更新，不会看到"正文还在流、trace 已经定稿"。
//
// 一个 step 都没采到就不发：handler 没注册成功时发个空壳，前端会多一个永远空白的入口。
// 落库（OnTrace）也一起跳过——空记录没有任何诊断价值，只会占着保留上限的名额。
func emitTrace(t *Trace, p RunParams, runErr error) {
	// 流式副本的排空 goroutine 通常在主路 EOF 后几毫秒内结束，等一小下能把最后
	// 一次模型调用的 token/耗时补上；有上限，绝不拿 ai:done 去赌一个卡住的流。
	t.waitAsync(traceWait)
	ev := t.snapshot(p.SessionID, runErr)
	if len(ev.Steps) == 0 {
		return
	}
	// 先落库再发事件：前端收到 ai:trace 会立刻回头读库，倒过来会读到"还没有这一轮"。
	if p.OnTrace != nil {
		p.OnTrace(ev)
	}
	p.Emitter.Emit(EventTrace, ev)
}

func (c *collector) fail(err error) {
	// 按 callID 逐枚补：同帧并行工具失败时每一枚还挂在 calling 的都要变 failed。
	// 顺序固定（按 ID 排序）便于事件回放与测试断言。
	ids := make([]string, 0, len(c.pendingByID))
	for id := range c.pendingByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		_, failed := classify(err, c.pendingByID[id])
		if failed != nil {
			c.emitter.Emit(EventTool, *failed)
		}
		delete(c.pendingByID, id)
	}
	// 没有挂起的 calling（例如普通模型错误）仍要发原码的 ai:error。
	ee, _ := classify(err, ToolEvent{})
	ee.SessionID = c.sessionID
	c.emitter.Emit(EventError, ee)
}

// collector 把 ADK 事件流转成 Wails 事件并攒最终文本。
// 不是并发安全的：只被 drive 那一个 goroutine 用。
type collector struct {
	emitter   Emitter
	sessionID int64
	text      strings.Builder
	// 按 callID 记所有仍为 calling 的芯片。eino 默认并行执行同帧的多个 tool_calls
	// （compose/tool_node.go:212 的 ExecuteSequentially 缺省 false），
	// 只用单字段会让后一个结果清掉前一个，整轮失败时漏补 failed。
	pendingByID map[string]ToolEvent
}

// consume 处理一个事件。返回的 error 一律交给 classify。
//
// 形状是实测的（§0.8 D 的形状表）：assistant 的 tool_calls 帧 Content 为空、
// role=tool 的事件非流式、最终回答才是逐 token 的流。
// 前两个 nil 判断不押"实测形状永远成立"：事件结构是 ADK 对外的类型，
// 逐 token 之外还可能有只带 Action 的帧，这里留空就是一条都不发（§0.8 D 只量了成功路径）。
func (c *collector) consume(ev *adk.AgentEvent) error {
	if ev == nil {
		return nil
	}
	if ev.Err != nil {
		return ev.Err
	}
	if ev.Output == nil || ev.Output.MessageOutput == nil {
		return nil
	}
	mv := ev.Output.MessageOutput

	if mv.Role == schema.Tool {
		detail, err := variantText(mv)
		if err != nil {
			return err
		}
		callId := ""
		if mv.Message != nil {
			callId = mv.Message.ToolCallID
		}
		delete(c.pendingByID, callId)
		c.emitter.Emit(EventTool, ToolEvent{
			SessionID: c.sessionID,
			CallId:    callId, Name: mv.ToolName, Status: ToolStatusCalled, Detail: clip(detail),
		})
		return nil
	}

	if mv.IsStreaming {
		defer mv.MessageStream.Close()
		for {
			chunk, err := mv.MessageStream.Recv()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			c.handle(chunk)
		}
	}
	msg, err := mv.GetMessage()
	if err != nil {
		return err
	}
	c.handle(msg)
	return nil
}

func (c *collector) handle(m *schema.Message) {
	if m == nil {
		return
	}
	for _, tc := range m.ToolCalls {
		// 只有"引入一次新调用"的帧才发 calling：真实端点把 tool_calls 拆帧发（§0.8 D），
		// 续帧的 ID 与 Name 都是空串、只带 arguments 增量。照每帧发会在前端多出一枚没有名字、
		// 永远停在「正在调用」的幽灵芯片（Task 29 用本地 mock 实测到），而且它把 pending 顶成空壳，
		// 工具真失败时 classify 要补的那枚 failed 也补错地方（runner_test.go 的拆帧用例钉这条）。
		if tc.ID == "" && tc.Function.Name == "" {
			continue
		}
		pending := ToolEvent{SessionID: c.sessionID, CallId: tc.ID, Name: tc.Function.Name, Status: ToolStatusCalling}
		c.pendingByID[tc.ID] = pending
		c.emitter.Emit(EventTool, pending)
	}
	// 空 Content 的 chunk 是真实存在的（工具调用那一帧）。不跳过会在前端气泡里
	// 多出空串，还会把"正在调用"的占位挤掉。
	if m.Role == schema.Assistant && m.Content != "" {
		c.text.WriteString(m.Content)
		c.emitter.Emit(EventToken, TokenEvent{SessionID: c.sessionID, Delta: m.Content})
	}
}

// variantText 取一个变体里的文本：非流式读 Message，流式排空。
// 实测工具事件是非流式的，但 EnableStreaming 只约束模型输出，
// 押"这里永远不会是流"等于把一次实测当永久保证。
func variantText(mv *adk.TypedMessageVariant[*schema.Message]) (string, error) {
	if !mv.IsStreaming {
		m, err := mv.GetMessage()
		if err != nil {
			return "", err
		}
		if m == nil {
			return "", nil
		}
		return m.Content, nil
	}
	defer mv.MessageStream.Close()
	var b strings.Builder
	for {
		chunk, err := mv.MessageStream.Recv()
		if errors.Is(err, io.EOF) {
			return b.String(), nil
		}
		if err != nil {
			return "", err
		}
		if chunk != nil {
			b.WriteString(chunk.Content)
		}
	}
}

// classify 把 ADK 的错误分三类，顺序是刻意的：
// 先判取消（实测取消路径上 ev.Err 满足 errors.Is(err, context.Canceled)，
// 而工具被掐时返回的正是 ctx.Err()，顺序反了会被误归成模型调用失败），
// 再按 apperr 码判（实测 errors.As 取得回 *apperr.Error，且错误文本里不含码——按文本分必错），
// 剩下的都算模型调用失败。
// pending 还挂着 calling 时才补一条 failed 的工具事件：ADK 在工具出错时不发 role=tool 事件。
// 已经收过 role=tool 的（pending 被清空）不补——那枚 chip 早就是 called 了，再发一条
// 空 CallId 的 failed 会让前端多出一个没有归属的红色芯片。
func classify(err error, pending ToolEvent) (ErrorEvent, *ToolEvent) {
	if errors.Is(err, context.Canceled) {
		return ErrorEvent{Code: apperr.AICancelled, Msg: "run cancelled"}, nil
	}
	// 工具超时与模型超时都是 DeadlineExceeded，靠 pending 区分：工具被掐时
	// 那枚 calling 芯片还挂着，模型超时发生在工具调用之前（pending 为空）。
	if errors.Is(err, context.DeadlineExceeded) {
		if pending.Status == ToolStatusCalling {
			failed := pending
			failed.Status = ToolStatusFailed
			failed.Detail = clip(err.Error())
			return ErrorEvent{Code: apperr.AIToolFailed, Msg: err.Error()}, &failed
		}
		return ErrorEvent{Code: apperr.AIModelCall, Msg: err.Error()}, nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		if pending.Status != ToolStatusCalling {
			return ErrorEvent{Code: ae.Code, Msg: ae.Msg}, nil
		}
		failed := pending
		failed.Status = ToolStatusFailed
		// clip 不是可选项：events.go 把 detail 的上限写成载荷契约，而这里塞的是
		// 工具/供应商的原文（实测可能整段包住响应体）。ai:error 的 msg 保持原文，
		// 那是给用户看的诊断信息；芯片只用来认"哪个工具、大概为什么"。
		failed.Detail = clip(ae.Msg)
		return ErrorEvent{Code: ae.Code, Msg: ae.Msg}, &failed
	}
	return ErrorEvent{Code: apperr.AIModelCall, Msg: err.Error()}, nil
}

func clip(s string) string {
	r := []rune(s)
	if len(r) <= toolDetailLimit {
		return s
	}
	return string(r[:toolDetailLimit]) + "…"
}
