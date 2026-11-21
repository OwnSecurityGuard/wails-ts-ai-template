package ai

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// 本文件是本地观测层：用 Eino 的 callbacks.Handler 采一轮运行的骨架，
// 由调用方的 OnTrace 落库（service 层写 SQLite），再随 ai:trace 事件送前端。
// 不依赖任何外部平台。
//
// 为什么不用 eino-ext 的现成实现：langfuse / langsmith / cozeloop / apmplus 全走
// "上报到外部服务"，桌面应用里等于把用户对话发给第三方，还得让用户自己注册账号。
// eino-ext/devops 是开发期工具（额外监听 52538、只认编译后的 Graph），进不了产品。
// 所以这里只借 callbacks 这一层，采集与渲染都自己做。

const (
	TraceKindModel = "model"
	TraceKindTool  = "tool"

	TraceStatusRunning = "running"
	TraceStatusOK      = "ok"
	TraceStatusFailed  = "failed"
)

// traceWait 是发事件前等流式副本排空的上限。副本与主路共享同一个 pipe，
// 主路 EOF 后它通常几毫秒内就 EOF；200ms 只防"某个流卡住"，不能让 ai:done 被拖住。
const traceWait = 200 * time.Millisecond

// Trace 是一轮运行的本地记录。并发安全：ADK 默认并行执行同帧的多个 tool_calls
// （compose/tool_node.go 的 ExecuteSequentially 缺省 false），handler 会被并发调用。
type Trace struct {
	mu      sync.Mutex
	started time.Time
	// modelName 由调用方给（设置页里配的模型名）。trace 的标题用它——
	// 回调只能给到实现名（"OpenAI"），同一个 provider 换模型时它不变。
	modelName string
	model     string
	steps     []TraceStep
	starts    map[int]time.Time
	failure   string
	// closed 之后 snapshot 已发出，异步排空的 goroutine 再写就丢弃——
	// 事件一旦序列化送出，后面的更新没有消费方，留着只会制造数据竞争。
	closed bool
	// wg 只等流式副本排空，不等主路。
	wg sync.WaitGroup
}

func newTrace(modelName string) *Trace {
	return &Trace{started: time.Now(), starts: make(map[int]time.Time), modelName: modelName, model: modelName}
}

func (t *Trace) begin(kind, name, detail string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	idx := len(t.steps)
	t.steps = append(t.steps, TraceStep{
		Kind:   kind,
		Name:   name,
		Status: TraceStatusRunning,
		Detail: clip(detail),
	})
	t.starts[idx] = time.Now()
	if kind == TraceKindModel && name != "" && t.model == "" {
		t.model = name
	}
	return idx
}

// elapsed 必须由调用方持锁。
func (t *Trace) elapsed(idx int) int64 {
	start, ok := t.starts[idx]
	if !ok {
		return 0
	}
	return time.Since(start).Milliseconds()
}

// finish 落一条非流式调用的结果。idx 由调用方确认有效（-1 / 越界一律丢弃）——
// 不在这里把"没有配对 OnStart"的情况当 0 处理，那会覆盖掉第一条 step。
func (t *Trace) finish(idx int, apply func(*TraceStep)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || idx < 0 || idx >= len(t.steps) {
		return
	}
	st := &t.steps[idx]
	st.DurationMS = t.elapsed(idx)
	st.Status = TraceStatusOK
	apply(st)
	delete(t.starts, idx)
}

func (t *Trace) fail(idx int, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || idx < 0 || idx >= len(t.steps) {
		return
	}
	st := &t.steps[idx]
	st.DurationMS = t.elapsed(idx)
	st.Status = TraceStatusFailed
	if err != nil {
		st.Error = clip(err.Error())
	}
	delete(t.starts, idx)
}

// waitAsync 等流式副本读完，最多 d。超时就直接返回：宁可少两个 token 的统计，
// 也不能让一轮结束事件被一个卡住的流拖死。
func (t *Trace) waitAsync(d time.Duration) {
	done := make(chan struct{})
	go func() {
		t.wg.Wait()
		close(done)
	}()
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

// snapshot 造出事件载荷并关闭记录。runErr 是整轮的失败原因（成功传 nil）。
func (t *Trace) snapshot(sessionID int64, runErr error) TraceEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true

	steps := make([]TraceStep, len(t.steps))
	copy(steps, t.steps)
	for i := range steps {
		// 还挂在 running 上的（取消 / 组件没走 OnEnd 就退了）补成 failed：
		// 前端只认三态，留一个永远不会变的 running 会让人以为还在跑。
		if steps[i].Status == TraceStatusRunning {
			steps[i].Status = TraceStatusFailed
			if steps[i].Error == "" {
				steps[i].Error = "not completed"
			}
		}
		// 内部字段不进载荷：Detail 已经在 begin 时截断过，这里只做汇总。
	}

	ev := TraceEvent{
		SessionID:  sessionID,
		Model:      t.model,
		DurationMS: time.Since(t.started).Milliseconds(),
		Steps:      steps,
		Failure:    t.failure,
	}
	for _, s := range steps {
		ev.PromptTokens += s.PromptTokens
		ev.CompletionTokens += s.CompletionTokens
	}
	ev.TotalTokens = ev.PromptTokens + ev.CompletionTokens
	if runErr != nil && ev.Failure == "" {
		ev.Failure = clip(runErr.Error())
	}
	return ev
}

// --- context 传递 ---
//
// sessionId 不走全局注册（AppendGlobalHandlers 是进程级的，一轮注册一次会并发写），
// 而是把 Trace 挂进本轮 runCtx，handler 从 ctx 取。见 runner.go 的 Start。

type traceCtxKey struct{}

func withTrace(ctx context.Context, t *Trace) context.Context {
	return context.WithValue(ctx, traceCtxKey{}, t)
}

func traceFromCtx(ctx context.Context) *Trace {
	t, _ := ctx.Value(traceCtxKey{}).(*Trace)
	return t
}

// stepKey 把"当前这一步在 steps 里的下标"沿 ctx 传给同一次调用的 OnEnd/OnError。
// 用 map 而不是单个 int：agent → graph → model 是层层嵌套的 OnStart，
// 内层会覆盖外层；按组件分槽，内层的 model 覆盖不到外层的 model（model 不会嵌套自己）。
type stepKey struct{}

type stepIndexes map[string]int

func withStepIndex(ctx context.Context, kind string, idx int) context.Context {
	next := make(stepIndexes, 2)
	if prev, ok := ctx.Value(stepKey{}).(stepIndexes); ok {
		for k, v := range prev {
			next[k] = v
		}
	}
	next[kind] = idx
	return context.WithValue(ctx, stepKey{}, next)
}

func stepIndexFromCtx(ctx context.Context, kind string) (int, bool) {
	idx, ok := ctx.Value(stepKey{}).(stepIndexes)[kind]
	return idx, ok
}

func kindOf(info *callbacks.RunInfo) string {
	switch info.Component {
	case components.ComponentOfChatModel:
		return TraceKindModel
	case components.ComponentOfTool:
		return TraceKindTool
	default:
		return ""
	}
}

// --- handler ---

// NewTraceHandler 建一个只采模型与工具两类调用的 Handler。
// 不订 OnStartWithStreamInput：模型输入永远是完整 messages，ADK 不会给它流式输入，
// 订了只会让 Eino 多复制一次流（HandlerBuilder 的 Needed 会按注册的时机跳过其余）。
func NewTraceHandler() callbacks.Handler {
	return callbacks.NewHandlerBuilder().
		OnStartFn(traceOnStart).
		OnEndFn(traceOnEnd).
		OnErrorFn(traceOnError).
		OnEndWithStreamOutputFn(traceOnEndWithStreamOutput).
		Build()
}

// RegisterTraceHandler 把本地 trace 挂成全局回调。
// AppendGlobalHandlers 非线程安全且要求只在初始化阶段调一次（eino callbacks/interface.go
// 的注释），所以只能由组合根在 init() 里调一次——绝不能放进 Runner.Start。
func RegisterTraceHandler() {
	callbacks.AppendGlobalHandlers(NewTraceHandler())
}

func traceOnStart(ctx context.Context, info *callbacks.RunInfo, input callbacks.CallbackInput) context.Context {
	t := traceFromCtx(ctx)
	if t == nil || info == nil {
		return ctx
	}
	switch info.Component {
	case components.ComponentOfChatModel:
		in := model.ConvCallbackInput(input)
		if in == nil {
			return ctx
		}
		// 模型名优先取组件自报的 Config.Model，其次用调用方给的设置值，
		// 最后退回实现类型名。实测 openai adapter 不会填 Config，所以中间那档才常用。
		name := runInfoName(info)
		if t.modelName != "" {
			name = t.modelName
		}
		if in.Config != nil && in.Config.Model != "" {
			name = in.Config.Model
		}
		return withStepIndex(ctx, TraceKindModel, t.begin(TraceKindModel, name, ""))
	case components.ComponentOfTool:
		in := tool.ConvCallbackInput(input)
		if in == nil {
			return ctx
		}
		return withStepIndex(ctx, TraceKindTool, t.begin(TraceKindTool, runInfoName(info), in.ArgumentsInJSON))
	}
	return ctx
}

// usageOf 从消息里取 token 用量，作为 CallbackOutput.TokenUsage 的补充。
//
// 为什么要两条路：真实 OpenAI 兼容端点由 eino-ext/libs/acl 那层把 usage 同时写进
// CallbackOutput.TokenUsage 与 Message.ResponseMeta.Usage（include_usage 是它自己开的），
// 但假模型、别的 provider 只填其中一处。哪条有值用哪条，都没有就留 0——
// 前端只在 >0 时展示 token 行，不显示假的 0。
func usageOf(m *schema.Message) (prompt, completion int, ok bool) {
	if m == nil || m.ResponseMeta == nil || m.ResponseMeta.Usage == nil {
		return 0, 0, false
	}
	u := m.ResponseMeta.Usage
	if u.PromptTokens == 0 && u.CompletionTokens == 0 {
		return 0, 0, false
	}
	return u.PromptTokens, u.CompletionTokens, true
}

func traceOnEnd(ctx context.Context, info *callbacks.RunInfo, output callbacks.CallbackOutput) context.Context {
	t := traceFromCtx(ctx)
	if t == nil || info == nil {
		return ctx
	}
	kind := kindOf(info)
	if kind == "" {
		return ctx
	}
	idx, ok := stepIndexFromCtx(ctx, kind)
	if !ok {
		// 没有配对的 OnStart（ctx 链断了）：什么都别写。idx 的零值是 0，
		// 照写会静默覆盖第一条 step——错得看不出痕迹，比不记更糟。
		return ctx
	}
	switch info.Component {
	case components.ComponentOfChatModel:
		out := model.ConvCallbackOutput(output)
		t.finish(idx, func(st *TraceStep) {
			if out == nil {
				return
			}
			if out.TokenUsage != nil {
				st.PromptTokens = out.TokenUsage.PromptTokens
				st.CompletionTokens = out.TokenUsage.CompletionTokens
			} else if p, c, ok := usageOf(out.Message); ok {
				st.PromptTokens, st.CompletionTokens = p, c
			}
			if out.Message != nil && st.Result == "" {
				st.Result = clip(out.Message.Content)
			}
		})
	case components.ComponentOfTool:
		out := tool.ConvCallbackOutput(output)
		t.finish(idx, func(st *TraceStep) {
			if out != nil && out.Response != "" {
				st.Result = clip(out.Response)
			}
			if st.Name == "" {
				st.Name = runInfoName(info)
			}
		})
	}
	return ctx
}

func traceOnError(ctx context.Context, info *callbacks.RunInfo, err error) context.Context {
	t := traceFromCtx(ctx)
	if t == nil || info == nil {
		return ctx
	}
	kind := kindOf(info)
	if kind == "" {
		return ctx
	}
	idx, ok := stepIndexFromCtx(ctx, kind)
	if !ok {
		return ctx
	}
	t.fail(idx, err)
	return ctx
}

// traceOnEndWithStreamOutput 只做两件事：把流副本交给后台排空，然后立刻返回。
//
// 不能在这里读流：handler 由主路 goroutine 同步调用（eino internal/callbacks/inject.go
// 的 OnWithStreamHandle 是个普通 for 循环），在这里排空等于把整个流式返回攒完再发，
// 用户会看到"卡很久然后一次吐出全部"。
//
// 副本必须 Close，否则整条 pipeline 的 goroutine 泄漏——这是 Eino 文档明确要求的。
func traceOnEndWithStreamOutput(ctx context.Context, info *callbacks.RunInfo, output *schema.StreamReader[callbacks.CallbackOutput]) context.Context {
	t := traceFromCtx(ctx)
	if t == nil || info == nil || output == nil {
		if output != nil {
			output.Close()
		}
		return ctx
	}
	// 只有模型流值得排空（token usage 在流尾）。工具流式输出 ADK 不用，
	// 但仍然必须 Close，否则泄漏。
	if info.Component != components.ComponentOfChatModel {
		output.Close()
		return ctx
	}
	idx, ok := stepIndexFromCtx(ctx, TraceKindModel)
	if !ok {
		// 没有配对的 OnStart：没什么可写的，但副本照样得关，不然泄漏的是整条 pipeline。
		output.Close()
		return ctx
	}

	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		defer output.Close()

		var usage *model.TokenUsage
		var promptTokens, completionTokens int
		var chars int
		// 要工具的那一轮正文是空的（内容全在 tool_calls 里），只记字数会留下一行空白 step。
		var toolNames []string
		for {
			item, err := output.Recv()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.fail(idx, err)
				return
			}
			out := model.ConvCallbackOutput(item)
			if out == nil {
				continue
			}
			if out.TokenUsage != nil {
				usage = out.TokenUsage
			}
			if out.Message != nil {
				chars += len([]rune(out.Message.Content))
				// tool_calls 按帧拆发：只有第一帧带 name，续帧只有 arguments 增量。
				for _, tc := range out.Message.ToolCalls {
					if tc.Function.Name != "" {
						toolNames = append(toolNames, tc.Function.Name)
					}
				}
				// 流式的 usage 挂在这一串 chunk 的最后一帧上（服务端开了 include_usage 才有），
				// 所以每帧都试一次，后面覆盖前面。
				if p, c, ok := usageOf(out.Message); ok {
					promptTokens, completionTokens = p, c
				}
			}
		}
		t.finish(idx, func(st *TraceStep) {
			if usage != nil {
				st.PromptTokens = usage.PromptTokens
				st.CompletionTokens = usage.CompletionTokens
			} else {
				st.PromptTokens, st.CompletionTokens = promptTokens, completionTokens
			}
			// 流式没有最终 Message，用累计字数当摘要：至少要能看出"这次吐了多少"。
			// 纯工具调用轮字数为 0，改成列出它要了哪些工具。
			if chars > 0 {
				st.Result = clip("…" + strconv.Itoa(chars) + " chars")
			} else if len(toolNames) > 0 {
				st.Result = clip("→ " + strings.Join(toolNames, ", "))
			}
		})
	}()
	return ctx
}

// runInfoName 取工具名。工具节点的 RunInfo.Name 是注册时的工具名；
// 万一为空退回 Type，别让前端出现一枚无名芯片。
func runInfoName(info *callbacks.RunInfo) string {
	if info == nil {
		return ""
	}
	if info.Name != "" {
		return info.Name
	}
	return info.Type
}
