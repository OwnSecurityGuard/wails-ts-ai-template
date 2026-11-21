package ai

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// shutdownModel 的 Stream 卡在 ctx 取消才退出——正是"关窗时正在生成"的形状。
type shutdownModel struct{}

func (*shutdownModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return &shutdownModel{}, nil
}

func (*shutdownModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage("done", nil), nil
}

func (*shutdownModel) Stream(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	r, w := schema.Pipe[*schema.Message](1)
	go func() {
		defer w.Close()
		<-ctx.Done()
	}()
	return r, nil
}

func TestShutdownCancelsAndWaitsForRunningTurn(t *testing.T) {
	r := NewRunner()
	em := &recEmitter{}
	if err := r.Start(RunParams{
		Model: &shutdownModel{}, Tools: []tool.BaseTool{}, Emitter: em,
		History: nil, UserText: "hi",
	}); err != nil {
		t.Fatal(err)
	}
	if !r.Busy() {
		t.Fatal("Start 后应 Busy")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	if err := r.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Shutdown 没等 drive 退出就返回了（%v）", elapsed)
	}
	if r.Busy() {
		t.Fatal("Shutdown 后仍 Busy——drive 的 defer end() 没跑完")
	}
}

func TestShutdownWithoutRunningTurnIsImmediate(t *testing.T) {
	r := NewRunner()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := r.Shutdown(ctx); err != nil {
		t.Fatalf("空 Runner 的 Shutdown 不该报错：%v", err)
	}
}

// 只用来确保 adk 包在测试里被引用（编译期守卫 Runner.drive 依赖的形状没换）。
var _ = adk.Runner{}
