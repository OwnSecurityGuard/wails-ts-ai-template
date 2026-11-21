// Package ai 是 Eino ADK 的封装层：模型工厂、工具、事件转译、取消。
//
// 边界（计划二 §1.1）：本包不 import internal/service，也不 import internal/config。
// 凭据与模型配置一律作参数进来——外部输入只在组合根进一次。
// 凭据（API Key）永远只以参数穿过本包，不导出、不落库、不进任何绑定类型（§0.7）。
package ai

import (
	"context"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"

	"{{.ModulePath}}/internal/apperr"
)

// ModelConfig 是建一个模型需要的全部输入。没有 Key 字段名以外的秘密：
// APIKey 就叫 APIKey，它是入参、不是任何服务方法的返回值或导出字段。
type ModelConfig struct {
	BaseURL     string
	Model       string
	APIKey      string
	Temperature float64
	Timeout     time.Duration
}

// ModelFactory 是可注入的建模型口子。生产用 NewOpenAIModel；
// 测试与离线验收（Task 29 的 mock 端点）换实现——没有这个口子，ADK 那条链就只能联网测。
type ModelFactory func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error)

// DefaultTimeout 是给 ChatService 兜底用的：设置里没有 timeout 键，
// 超时不该变成一个需要用户配的东西，但也不该没有。
const DefaultTimeout = 60 * time.Second

// NewOpenAIModel 是默认的 ModelFactory。
// 实测过的坑：openai.ChatModelConfig.Temperature 是 *float32，不是 float64，
// 直接塞 cfg.Temperature 编译不过；Timeout 是 time.Duration。
func NewOpenAIModel(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
	if cfg.BaseURL == "" || cfg.Model == "" {
		return nil, apperr.New(apperr.ValidationFailed, "ai baseUrl and model must be configured")
	}
	if cfg.APIKey == "" {
		return nil, apperr.New(apperr.AIKeyMissing, "credential is not set")
	}
	temp := float32(cfg.Temperature)
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:      cfg.APIKey,
		BaseURL:     cfg.BaseURL,
		Model:       cfg.Model,
		Temperature: &temp,
		Timeout:     timeout,
	})
	if err != nil {
		// 不包 fmt.Errorf("%w")：码必须在 Wails 边界上存活（§0.3）。
		return nil, apperr.New(apperr.AIModelCall, err.Error())
	}
	return cm, nil
}
