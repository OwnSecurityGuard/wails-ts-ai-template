package ai

// 事件名常量。main.go 用它们在 init() 里注册（Task 20）：注册调用必须直接写在 init()
// 且参数是常量，间接调用 bindgen 扫不到（wails 的 events.go:317-326 注释）。
// 名字里的冒号会翻成 PascalCase 常量：ai:token → 前端 AiToken（§0.8 E 实测）。
const (
	EventToken = "ai:token"
	EventTool  = "ai:tool"
	EventError = "ai:error"
	EventDone  = "ai:done"
	// EventConfirm 是副作用工具执行前的确认请求。独立于 ai:tool：
	// 那枚三态芯片归模型调用，确认请求有自己的 id 和"允许/拒绝"动作。
	EventConfirm = "ai:confirm"
	// EventTrace 是每轮结束后的本地观测快照（trace.go 采）。排在 done/error 之后发，
	// 前端拿到时这一轮的收尾已经做完，不会和流式正文抢渲染。
	EventTrace = "ai:trace"
)

// 三态而不是两态：模型"发起调用"与"拿到结果"是两个 ADK 事件，中间有耗时
// （§0.8 D 的形状表：事件 1 是 assistant 的 tool_calls 帧，事件 2 才是 role=tool 的结果）。
// spec 原文只有"已调用"，勘误见 §0.9 E9。
const (
	ToolStatusCalling = "calling"
	ToolStatusCalled  = "called"
	ToolStatusFailed  = "failed"
)

// TokenEvent 是 ai:token 的 payload。原先发裸 string，没有会话归属：
// 多窗口/后台会话时无法判断这枚 token 属于哪一轮（P3 的契约前置）。
type TokenEvent struct {
	SessionID int64  `json:"sessionId"`
	Delta     string `json:"delta"`
}

// DoneEvent 是 ai:done 的 payload。原先注册 application.Void 发 nil，
// 同样不带归属；改成有字段的事件，且发送点不能再用 nil。
type DoneEvent struct {
	SessionID int64 `json:"sessionId"`
}

// ToolEvent 是 ai:tool 的 payload。字段名即 JSON 键名，也是生成的 TS 类字段名。
//
// 注意：工具真的失败时 ADK 不发 role=tool 事件，而是中断整轮并给出 ev.Err
// （§0.8 D：那条错误里 errors.As 能取回 *apperr.Error，而错误文本不含码）。
// Runner 会把还挂在 pending 上的 calling 补成 failed 再发 ai:error，
// 所以前端只管按 status 渲染三种 chip，不需要自己推断。
type ToolEvent struct {
	SessionID int64  `json:"sessionId"`
	CallId    string `json:"callId"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Detail    string `json:"detail"`
}

// ConfirmEvent 是 ai:confirm 的 payload。ID 由 ConfirmGate 生成，
// 前端按它调用 ChatService.ConfirmTool(id, approved) 回传决定。
// Args 已截断：确认框只要能看出"要写什么"，不是完整审计日志。
type ConfirmEvent struct {
	SessionID int64  `json:"sessionId"`
	ID        string `json:"id"`
	Tool      string `json:"tool"`
	Args      string `json:"args"`
}

// ErrorEvent 是 ai:error 的 payload。Code 一定是 apperr 码表里的一个，
// 前端按 t('errors:'+code) 取文案（§0.3 的约定在事件上同样成立）。
type ErrorEvent struct {
	SessionID int64  `json:"sessionId"`
	Code      string `json:"code"`
	Msg       string `json:"msg"`
}

// TraceEvent 是 ai:trace 的 payload：一轮运行跑过哪些模型/工具调用、各花多久、烧了多少 token。
//
// 这是诊断视图，不是聊天气泡——前端只在一个抽屉里展示，不进历史消息。
// 字段名即 JSON 键名，改这里会同时改生成的 TS（bindings 要重生成）。
//
// 它同时是落库的形状：服务层把这份载荷拆成 ai_trace（一轮一行）+ ai_trace_step（一步一行），
// 读回时再拼成同一个结构——所以事件与历史记录在前端共用一个渲染器。
// 顺序也有约束：RunParams.OnTrace 先写库，再发这个事件（见 runner.go 的 emitTrace）。
type TraceEvent struct {
	SessionID  int64       `json:"sessionId"`
	Model      string      `json:"model"`
	DurationMS int64       `json:"durationMs"`
	Steps      []TraceStep `json:"steps"`
	// 汇总只累加模型调用的 token：工具不消耗 token，算进来会让总数失真。
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
	// Failure 是整轮失败的原因（取消也算失败），成功时为空。
	// 一轮里单个工具失败但整轮继续时，Failure 仍为空——那一条失败在 Steps 里。
	Failure string `json:"failure"`
}

// TraceStep 是一次组件调用的记录。Kind 只有 model / tool 两种（trace.go 的常量），
// Status 三态与 ToolEvent 对齐（running 只在一轮被中途掐断时短暂出现，snapshot 会补成 failed）。
type TraceStep struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Detail 是输入侧：工具是入参 JSON，模型留空（完整 messages 太长，不该进事件）。
	Detail string `json:"detail"`
	// Result 是输出侧摘要：模型是回复开头，工具是结果开头。
	// 两者都截断到 toolDetailLimit，要全文请去聊天气泡/工具芯片。
	Result           string `json:"result"`
	Status           string `json:"status"`
	DurationMS       int64  `json:"durationMs"`
	PromptTokens     int    `json:"promptTokens"`
	CompletionTokens int    `json:"completionTokens"`
	Error            string `json:"error"`
}
