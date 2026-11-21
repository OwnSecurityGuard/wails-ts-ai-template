package ai

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

const (
	// 三次尝试 = 原始请求 + 两次重试。再多只会把一次故障拖成分钟级。
	retryAttempts = 3
	retryBaseWait = 200 * time.Millisecond
	retryMaxWait  = time.Second
)

// WithRetry 给任何 ModelFactory 套一层有界重试，组合根一行接上即可。
// 只重试"调用发起前"的错误：拿到 StreamReader 之后不再碰——它只能读一次，
// 而 token 已经发给前端并计入 Finish，重放会得到重复气泡和重复落库。
func WithRetry(factory ModelFactory) ModelFactory {
	return func(ctx context.Context, cfg ModelConfig) (einomodel.ToolCallingChatModel, error) {
		// 构造模型本身不发请求（NewOpenAIModel 实测过：端口不通也能建出来），
		// 所以这里不重试工厂；网络错误发生在 Generate/Stream 里。
		m, err := factory(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return &retryModel{inner: m}, nil
	}
}

type retryModel struct {
	inner einomodel.ToolCallingChatModel
}

// WithTools 返回的是新实例（eino-ext openai/chatmodel.go 的语义），
// 所以必须再包一层：否则工具循环的那一轮没有重试。
func (m *retryModel) WithTools(tools []*schema.ToolInfo) (einomodel.ToolCallingChatModel, error) {
	next, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &retryModel{inner: next}, nil
}

func (m *retryModel) Generate(ctx context.Context, input []*schema.Message, opts ...einomodel.Option) (*schema.Message, error) {
	for attempt := 0; ; attempt++ {
		msg, err := m.inner.Generate(ctx, input, opts...)
		if err == nil || !retryable(err) || attempt+1 >= retryAttempts {
			return msg, err
		}
		if err := waitBeforeRetry(ctx, attempt); err != nil {
			return nil, err
		}
	}
}

func (m *retryModel) Stream(ctx context.Context, input []*schema.Message, opts ...einomodel.Option) (*schema.StreamReader[*schema.Message], error) {
	for attempt := 0; ; attempt++ {
		reader, err := m.inner.Stream(ctx, input, opts...)
		if err == nil || !retryable(err) || attempt+1 >= retryAttempts {
			return reader, err
		}
		if err := waitBeforeRetry(ctx, attempt); err != nil {
			return nil, err
		}
	}
}

func waitBeforeRetry(ctx context.Context, attempt int) error {
	wait := retryBaseWait << attempt
	if wait > retryMaxWait {
		wait = retryMaxWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	// 退避也必须能取消：用户点了停止或正在关窗时，不能因为 sleep 卡到下次重试。
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// retryable 只认三类 transient：429、5xx、网络层临时错误。
// 明确不重试的：用户取消、超时（设置里的 timeout 就是上限，重试只会翻倍）、
// apperr 的配置/凭据错误、其它 4xx——这些重试多少次都一样。
func retryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return false
	}
	var apiErr *openai.APIError
	if errors.As(err, &apiErr) {
		return apiErr.HTTPStatusCode == 429 || apiErr.HTTPStatusCode >= 500
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout() || netErr.Temporary()
	}
	return false
}
