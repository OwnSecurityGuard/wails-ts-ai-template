package ai

import (
	"context"
	"sync"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

// ToolProvider 是一个工具来源。组合根只管注册实现，service 与 Runner 都不认识具体提供者。
// Tools(ctx) 的 ctx 携带本轮 ToolScope（见下）：内置工具需要 workspace 的数据源，
// 外部提供者（例如未来的 MCP client）可以忽略它。
type ToolProvider interface {
	Name() string
	Tools(ctx context.Context) ([]tool.BaseTool, error)
}

// ToolScope 是一轮对话里工具需要的全部运行期上下文。通过 ctx 而不是构造参数传递，
// 是为了让 provider 能在启动时注册成单例，又能在每轮拿到不同的 workspace/数据源。
type ToolScope struct {
	SessionID   int64
	WorkspaceID int64
	Items       ItemSource
	Files       FileSource
	Writes      FileWriter
}

type toolScopeKey struct{}

func WithToolScope(ctx context.Context, scope ToolScope) context.Context {
	return context.WithValue(ctx, toolScopeKey{}, scope)
}

func ScopeFrom(ctx context.Context) (ToolScope, bool) {
	scope, ok := ctx.Value(toolScopeKey{}).(ToolScope)
	return scope, ok
}

// DefaultToolTimeout 是单个工具调用的硬上限。确认等待也共用它：
// 用户不点确认，这一轮最多挂这么久，然后按拒绝处理。
const DefaultToolTimeout = 60 * time.Second

// ToolConfirmer 是副作用工具执行前的确认门。拒绝返回 (false, nil)，
// 超时/取消由 ctx 负责，返回 ctx.Err() 让 Runner 分类。
type ToolConfirmer interface {
	Confirm(ctx context.Context, toolName, arguments string) (bool, error)
}

// ToolRegistry 是 provider 的注册表。注册发生在组合根，解析发生在每轮 Send。
type ToolRegistry struct {
	mu        sync.RWMutex
	providers []ToolProvider
	names     map[string]bool
	timeout   time.Duration
	confirmer ToolConfirmer
}

func NewToolRegistry(timeout time.Duration, confirmer ToolConfirmer) *ToolRegistry {
	if timeout <= 0 {
		timeout = DefaultToolTimeout
	}
	return &ToolRegistry{
		names:     map[string]bool{},
		timeout:   timeout,
		confirmer: confirmer,
	}
}

// Register 按 provider 名去重。名字是配置/诊断用的稳定标识，不是工具名——
// 一个 provider 可以提供多个工具，工具名从 Info() 取。
func (r *ToolRegistry) Register(p ToolProvider) error {
	if p == nil {
		return apperr.New(apperr.ValidationFailed, "tool provider is nil")
	}
	name := p.Name()
	if name == "" {
		return apperr.New(apperr.ValidationFailed, "tool provider name is empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.names[name] {
		return apperr.New(apperr.ValidationFailed, "tool provider already registered: "+name)
	}
	r.names[name] = true
	r.providers = append(r.providers, p)
	return nil
}

// ProviderNames 返回注册顺序，给诊断与测试用。
func (r *ToolRegistry) ProviderNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p.Name())
	}
	return out
}

// Resolve 拉取所有 provider 的工具，按工作区开关过滤，再统一包上超时/确认。
// enabled 为 nil 时全挂（测试口径）；非 nil 时只有 enabled[工具名] 为真的才挂——
// 与旧 ToolsFor 的语义一致，workspace_skill 仍是开关的唯一事实源。
func (r *ToolRegistry) Resolve(ctx context.Context, enabled map[string]bool) ([]tool.BaseTool, error) {
	r.mu.RLock()
	providers := append([]ToolProvider(nil), r.providers...)
	r.mu.RUnlock()

	var out []tool.BaseTool
	seen := map[string]bool{}
	for _, p := range providers {
		tools, err := p.Tools(ctx)
		if err != nil {
			return nil, apperr.New(apperr.AIToolFailed, p.Name()+": "+err.Error())
		}
		for _, tl := range tools {
			if tl == nil {
				continue
			}
			info, err := tl.Info(ctx)
			if err != nil {
				return nil, apperr.New(apperr.AIToolFailed, p.Name()+": tool info: "+err.Error())
			}
			if info == nil || info.Name == "" {
				return nil, apperr.New(apperr.AIToolFailed, p.Name()+": tool has no name")
			}
			if seen[info.Name] {
				return nil, apperr.New(apperr.AIToolFailed, "duplicate tool name: "+info.Name)
			}
			seen[info.Name] = true
			if enabled != nil && !enabled[info.Name] {
				continue
			}
			out = append(out, r.guard(info.Name, tl))
		}
	}
	return out, nil
}

// SideEffectTool 由有副作用的工具实现；Registry 会在执行前等用户确认。
// 只读工具不要实现它——无谓的确认弹窗比没有确认更糟。
type SideEffectTool interface {
	RequiresConfirmation() bool
}

// ConfirmWrap 把 InferTool 的产物标成有副作用。InferTool 生成的类型没法追加方法，
// 所以用嵌入具体接口的小包装（不嵌入 tool.BaseTool，否则 InvokableRun 会丢）。
func ConfirmWrap(tl tool.BaseTool) tool.BaseTool {
	if inv, ok := tl.(tool.InvokableTool); ok {
		return &confirmingInvokable{InvokableTool: inv}
	}
	if str, ok := tl.(tool.StreamableTool); ok {
		return &confirmingStreamable{StreamableTool: str}
	}
	return tl
}

type confirmingInvokable struct{ tool.InvokableTool }

func (*confirmingInvokable) RequiresConfirmation() bool { return true }

type confirmingStreamable struct{ tool.StreamableTool }

func (*confirmingStreamable) RequiresConfirmation() bool { return true }

// guard 给单个工具套上超时与确认。只包装 eino 的两种常规执行接口：
// Enhanced*（多模态）在本模板里没有实现，遇到时原样返回，不假装加了保护。
func (r *ToolRegistry) guard(name string, inner tool.BaseTool) tool.BaseTool {
	g := &guardedTool{inner: inner, name: name, timeout: r.timeout, confirmer: r.confirmer}
	if inv, ok := inner.(tool.InvokableTool); ok {
		g.invoker = inv
	}
	if str, ok := inner.(tool.StreamableTool); ok {
		g.streamer = str
	}
	if g.invoker == nil && g.streamer == nil {
		return inner
	}
	return g
}

type guardedTool struct {
	inner     tool.BaseTool
	invoker   tool.InvokableTool
	streamer  tool.StreamableTool
	name      string
	timeout   time.Duration
	confirmer ToolConfirmer
}

func (g *guardedTool) Info(ctx context.Context) (*schema.ToolInfo, error) { return g.inner.Info(ctx) }

func (g *guardedTool) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
	if g.invoker == nil {
		return "", apperr.New(apperr.AIToolFailed, "tool is not invokable: "+g.name)
	}
	ctx, cancel, err := g.before(ctx, args)
	if err != nil {
		return "", err
	}
	defer cancel()
	return g.invoker.InvokableRun(ctx, args, opts...)
}

func (g *guardedTool) StreamableRun(ctx context.Context, args string, opts ...tool.Option) (*schema.StreamReader[string], error) {
	if g.streamer == nil {
		return nil, apperr.New(apperr.AIToolFailed, "tool is not streamable: "+g.name)
	}
	ctx, cancel, err := g.before(ctx, args)
	if err != nil {
		return nil, err
	}
	// 流还在被消费时不能 cancel，否则会把结果截断；eino 的 StreamReader 是
	// 具体类型，也没法在 Close 上挂回调。留着 timer 到点自动释放——
	// 代价是一个最多 DefaultToolTimeout 的 timer，换来超时语义不错位。
	_ = cancel
	return g.streamer.StreamableRun(ctx, args, opts...)
}

func (g *guardedTool) before(ctx context.Context, args string) (context.Context, context.CancelFunc, error) {
	// 超时必须包住确认等待：否则前端一直不点，这一轮会永久挂在这里。
	// 确认与实际执行共用一个 deadline，用户慢吞吞点完也没剩多少时间跑工具——
	// 这是刻意的，总比把整轮卡死好。
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	if g.confirmer != nil {
		if se, ok := g.inner.(SideEffectTool); ok && se.RequiresConfirmation() {
			approved, err := g.confirmer.Confirm(ctx, g.name, args)
			if err != nil {
				cancel()
				return nil, nil, err
			}
			if !approved {
				cancel()
				return nil, nil, apperr.New(apperr.AIToolFailed, "tool call rejected: "+g.name)
			}
		}
	}
	return ctx, cancel, nil
}
