package ai

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/cloudwego/eino-ext/components/model/openai"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

// attemptModel 按 errs 序列失败，之后返回 content。
// WithTools 返回 derived 而不是自己：照 eino-ext 的"派生新实例"语义来钉回归。
type attemptModel struct {
	calls   int
	errs    []error
	content string
	derived *attemptModel
	onCall  func(int)
}

func (m *attemptModel) next() error {
	i := m.calls
	m.calls++
	if m.onCall != nil {
		m.onCall(i)
	}
	if i < len(m.errs) {
		return m.errs[i]
	}
	return nil
}

func (m *attemptModel) Generate(context.Context, []*schema.Message, ...einomodel.Option) (*schema.Message, error) {
	if err := m.next(); err != nil {
		return nil, err
	}
	return schema.AssistantMessage(m.content, nil), nil
}

func (m *attemptModel) Stream(context.Context, []*schema.Message, ...einomodel.Option) (*schema.StreamReader[*schema.Message], error) {
	if err := m.next(); err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage(m.content, nil)}), nil
}

func (m *attemptModel) WithTools([]*schema.ToolInfo) (einomodel.ToolCallingChatModel, error) {
	if m.derived != nil {
		return m.derived, nil
	}
	return m, nil
}

func wrappedModel(base *attemptModel) einomodel.ToolCallingChatModel {
	factory := WithRetry(func(context.Context, ModelConfig) (einomodel.ToolCallingChatModel, error) {
		return base, nil
	})
	m, err := factory(context.Background(), ModelConfig{})
	if err != nil {
		panic(err)
	}
	return m
}

func httpError(status int) error {
	return &openai.APIError{HTTPStatusCode: status, Message: "upstream"}
}

func TestWithRetryRetriesTransientThenSucceeds(t *testing.T) {
	base := &attemptModel{errs: []error{httpError(429), httpError(503)}, content: "好了"}
	msg, err := wrappedModel(base).Generate(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Content != "好了" || base.calls != 3 {
		t.Fatalf("生成结果 = %q, 调用 %d 次, want 好了/3 次", msg.Content, base.calls)
	}
}

func TestWithRetryDoesNotRetryPermanentErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"4xx 非 429", httpError(400)},
		{"配置错误", apperr.New(apperr.ValidationFailed, "bad config")},
		{"用户取消", context.Canceled},
		{"超时由设置控制", context.DeadlineExceeded},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := &attemptModel{errs: []error{tc.err}, content: "不该到这里"}
			_, err := wrappedModel(base).Generate(context.Background(), nil)
			if err == nil {
				t.Fatal("永久错误不应变成成功")
			}
			if base.calls != 1 {
				t.Fatalf("调用 %d 次, want 1", base.calls)
			}
		})
	}
}

func TestWithRetryCapsAttempts(t *testing.T) {
	base := &attemptModel{errs: []error{httpError(500), httpError(500), httpError(500), httpError(500)}}
	_, err := wrappedModel(base).Generate(context.Background(), nil)
	if err == nil {
		t.Fatal("一直 500 应返回错误")
	}
	if base.calls != retryAttempts {
		t.Fatalf("调用 %d 次, want %d", base.calls, retryAttempts)
	}
}

func TestWithRetryStopsWaitingOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	base := &attemptModel{errs: []error{httpError(503), nil}, content: "不该到这里"}
	base.onCall = func(int) { cancel() }
	_, err := wrappedModel(base).Generate(ctx, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if base.calls != 1 {
		t.Fatalf("取消后不应再发请求，实际调用 %d 次", base.calls)
	}
}

func TestWithRetryWrapsDerivedModelAndStreamCall(t *testing.T) {
	derived := &attemptModel{errs: []error{httpError(502)}, content: "派生模型好了"}
	base := &attemptModel{derived: derived}
	withTools, err := wrappedModel(base).WithTools(nil)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := withTools.Generate(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Content != "派生模型好了" || derived.calls != 2 {
		t.Fatalf("派生模型结果 = %q, 调用 %d 次, want 好了/2 次", msg.Content, derived.calls)
	}

	streamBase := &attemptModel{errs: []error{httpError(429)}, content: "流式好了"}
	reader, err := wrappedModel(streamBase).Stream(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	chunk, err := reader.Recv()
	if err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if chunk == nil || chunk.Content != "流式好了" || streamBase.calls != 2 {
		t.Fatalf("流式 chunk = %#v, 调用 %d 次, want 流式好了/2 次", chunk, streamBase.calls)
	}
}
