package ai

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"{{.ModulePath}}/internal/apperr"
)

type rtInput struct {
	Text string `json:"text"`
}

type rtOutput struct {
	OK bool `json:"ok"`
}

func newProbeTool(t *testing.T, name string, run func(context.Context) error) tool.BaseTool {
	t.Helper()
	tl, err := utils.InferTool(name, "probe", func(ctx context.Context, _ *rtInput) (*rtOutput, error) {
		if run != nil {
			if err := run(ctx); err != nil {
				return nil, err
			}
		}
		return &rtOutput{OK: true}, nil
	})
	if err != nil {
		t.Fatalf("InferTool: %v", err)
	}
	return tl
}

type staticProvider struct {
	name  string
	tools []tool.BaseTool
}

func (p *staticProvider) Name() string {
	if p.name == "" {
		return "static"
	}
	return p.name
}

func (p *staticProvider) Tools(context.Context) ([]tool.BaseTool, error) { return p.tools, nil }

type fakeFiles struct{}

func (fakeFiles) ListFiles() ([]string, error)    { return nil, nil }
func (fakeFiles) ReadFile(string) (string, error) { return "", nil }

type fakeConfirmer struct {
	approve bool
	calls   atomic.Int32
	last    string
}

func (c *fakeConfirmer) Confirm(_ context.Context, name, _ string) (bool, error) {
	c.calls.Add(1)
	c.last = name
	return c.approve, nil
}

// 注册进来的 provider 决定工具来源；enabled 只决定挂不挂，不认识任何具体提供者。
func TestRegistryResolvesBuiltinToolsByWorkspaceSwitch(t *testing.T) {
	r := NewToolRegistry(time.Second, nil)
	if err := r.Register(BuiltinToolProvider{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(BuiltinToolProvider{}); apperr.Code(err) != apperr.ValidationFailed {
		t.Fatalf("重复 provider 码 = %q, want validation.failed", apperr.Code(err))
	}
	ctx := WithToolScope(context.Background(), ToolScope{
		Items: &fakeItems{}, Files: fakeFiles{}, Writes: nil,
	})
	tools, err := r.Resolve(ctx, map[string]bool{ToolCurrentTime: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 1 {
		t.Fatalf("工具数 = %d, want 1", len(tools))
	}
	info, err := tools[0].Info(ctx)
	if err != nil || info.Name != ToolCurrentTime {
		t.Fatalf("工具 = %+v, err %v, want current_time", info, err)
	}
}

// 写工具默认由 store 播种成关闭；不在 enabled 里就绝不会挂给模型。
func TestRegistryDoesNotMountSwitchedOffTool(t *testing.T) {
	r := NewToolRegistry(time.Second, nil)
	_ = r.Register(&staticProvider{tools: []tool.BaseTool{
		newProbeTool(t, "side", nil),
	}})
	tools, err := r.Resolve(context.Background(), map[string]bool{"side": false})
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 0 {
		t.Fatalf("关闭的工具仍挂上了：%d", len(tools))
	}
}

func TestRegistryEnforcesToolTimeout(t *testing.T) {
	probe := newProbeTool(t, "slow", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	r := NewToolRegistry(20*time.Millisecond, nil)
	_ = r.Register(&staticProvider{tools: []tool.BaseTool{probe}})
	tools, err := r.Resolve(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, tools[0], `{}`)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("超时错误 = %v, want DeadlineExceeded", err)
	}
}

func TestRegistryRunsCanceledToolThroughContext(t *testing.T) {
	probe := newProbeTool(t, "slow", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	r := NewToolRegistry(time.Second, nil)
	_ = r.Register(&staticProvider{tools: []tool.BaseTool{probe}})
	tools, err := r.Resolve(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = tools[0].(tool.InvokableTool).InvokableRun(ctx, `{}`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消错误 = %v, want Canceled", err)
	}
}

// 拒绝必须在工具函数被调用之前生效；批准才放行。否则确认门只是摆设。
func TestRegistryConfirmationGate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		approve  bool
		wantCode string
		wantCall int32
	}{
		{"rejected", false, apperr.AIToolFailed, 0},
		{"approved", true, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			probe := newProbeTool(t, "side", func(context.Context) error {
				calls.Add(1)
				return nil
			})
			confirmer := &fakeConfirmer{approve: tc.approve}
			r := NewToolRegistry(time.Second, confirmer)
			_ = r.Register(&staticProvider{tools: []tool.BaseTool{ConfirmWrap(probe)}})
			tools, err := r.Resolve(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = invoke(t, tools[0], `{}`)
			if apperr.Code(err) != tc.wantCode || calls.Load() != tc.wantCall {
				t.Fatalf("码 = %q, 调用 = %d, want %q/%d", apperr.Code(err), calls.Load(), tc.wantCode, tc.wantCall)
			}
			if confirmer.calls.Load() != 1 || confirmer.last != "side" {
				t.Fatalf("确认调用 = %d/%q, want 1/side", confirmer.calls.Load(), confirmer.last)
			}
		})
	}
}

// 只读工具不该弹确认——无谓的弹窗比没有确认更糟。
func TestRegistrySkipsConfirmationForReadOnlyTool(t *testing.T) {
	confirmer := &fakeConfirmer{}
	r := NewToolRegistry(time.Second, confirmer)
	_ = r.Register(&staticProvider{tools: []tool.BaseTool{newProbeTool(t, "read", nil)}})
	tools, _ := r.Resolve(context.Background(), nil)
	if _, err := invoke(t, tools[0], `{}`); err != nil {
		t.Fatal(err)
	}
	if confirmer.calls.Load() != 0 {
		t.Fatalf("只读工具触发了 %d 次确认", confirmer.calls.Load())
	}
}

type sliceEmitter struct {
	mu    sync.Mutex
	names []string
	datas []any
}

func (e *sliceEmitter) Emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.names = append(e.names, name)
	e.datas = append(e.datas, data)
}

func (e *sliceEmitter) last() (string, any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.names) == 0 {
		return "", nil
	}
	return e.names[len(e.names)-1], e.datas[len(e.datas)-1]
}

func TestConfirmGateResolvesExactlyOnce(t *testing.T) {
	em := &sliceEmitter{}
	gate := NewConfirmGate(em)
	ctx, cancel := context.WithCancel(WithToolScope(context.Background(), ToolScope{SessionID: 7}))
	defer cancel()
	type result struct {
		ok  bool
		err error
	}
	ch := make(chan result, 1)
	go func() {
		ok, err := gate.Confirm(ctx, ToolWorkspaceWrite, `{"path":"a.txt"}`)
		ch <- result{ok, err}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for gate.Pending() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	name, payload := em.last()
	if name != EventConfirm {
		t.Fatalf("事件 = %q, want ai:confirm", name)
	}
	ev, ok := payload.(ConfirmEvent)
	if !ok || ev.SessionID != 7 || ev.Tool != ToolWorkspaceWrite || ev.ID == "" {
		t.Fatalf("载荷 = %+v, want 带 id 的 ConfirmEvent", payload)
	}
	if !gate.Resolve(ev.ID, true) {
		t.Fatal("首次确认应生效")
	}
	if gate.Resolve(ev.ID, false) {
		t.Fatal("重复确认不该再生效")
	}
	select {
	case got := <-ch:
		if !got.ok || got.err != nil {
			t.Fatalf("Confirm = %+v, want true/nil", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Confirm 没有返回")
	}
	if gate.Pending() != 0 {
		t.Fatalf("待确认数 = %d, want 0", gate.Pending())
	}
}

func TestConfirmGateCancelReleasesPending(t *testing.T) {
	gate := NewConfirmGate(&sliceEmitter{})
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() {
		_, err := gate.Confirm(ctx, "side", `{}`)
		ch <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for gate.Pending() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-ch:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("错误 = %v, want Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("取消后 Confirm 没有返回")
	}
	if gate.Pending() != 0 {
		t.Fatalf("取消后待确认数 = %d, want 0", gate.Pending())
	}
}

func TestClassifyDistinguishesToolTimeoutFromModelTimeout(t *testing.T) {
	ee, failed := classify(context.DeadlineExceeded, ToolEvent{CallId: "c1", Status: ToolStatusCalling})
	if ee.Code != apperr.AIToolFailed || failed == nil || failed.Status != ToolStatusFailed {
		t.Fatalf("工具超时 = %+v / %+v, want tool_failed + failed 芯片", ee, failed)
	}
	ee, failed = classify(context.DeadlineExceeded, ToolEvent{})
	if ee.Code != apperr.AIModelCall || failed != nil {
		t.Fatalf("模型超时 = %+v / %+v, want model_call_failed，无芯片", ee, failed)
	}
}

type blockingConfirmer struct{}

func (blockingConfirmer) Confirm(ctx context.Context, _, _ string) (bool, error) {
	<-ctx.Done()
	return false, ctx.Err()
}

// 前端无人应答时不能把整轮永久挂住：确认等待本身也在工具的超时窗口内。
func TestRegistryConfirmationWaitIsBoundedByTimeout(t *testing.T) {
	var ran atomic.Int32
	probe := newProbeTool(t, "side", func(context.Context) error {
		ran.Add(1)
		return nil
	})
	r := NewToolRegistry(20*time.Millisecond, blockingConfirmer{})
	_ = r.Register(&staticProvider{tools: []tool.BaseTool{ConfirmWrap(probe)}})
	tools, err := r.Resolve(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, tools[0], `{}`)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("错误 = %v, want DeadlineExceeded", err)
	}
	if ran.Load() != 0 {
		t.Fatalf("未获批准却执行了 %d 次", ran.Load())
	}
}
