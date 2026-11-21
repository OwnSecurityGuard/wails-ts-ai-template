package model

import "time"

// Setting 键名常量。Go 与前端引用同一份字符串（计划二前端有 parity 测试）。
const (
	KeyLanguage    = "ui.language"
	KeyAIBaseURL   = "ai.base_url"
	KeyAIModel     = "ai.model"
	KeyAITemp      = "ai.temperature"
	KeyAIContextN  = "ai.context_window"
	KeyAITimeout   = "ai.timeout_seconds"
	DefaultLang    = "zh-CN"
	DefaultBaseURL = "https://api.openai.com/v1"
	DefaultModel   = "gpt-4o-mini"
	DefaultTemp    = "0.7"
	DefaultContext = "20"
	DefaultTimeout = "60"
)

// 默认值的数字形态。为什么要两份：
//   - 字符串形态（上面那两个）是落库值——setting.value 在 SQLite 里是 TEXT，
//     而 SeedDefaults 与计划二前端的 parity 测试都引用这份字符串。
//   - 数字形态给 Go 读回落用。若每个消费方各自 ParseFloat/Atoi，就得各自决定
//     "解析失败怎么办"，本项目已经因此长出两种策略（service 在包加载时 panic、
//     RecentMessages 返回 apperr.DBInitFailed），同一个默认值常量两套失败行为。
//
// 两份形态的一致性由 setting_test.go 守住，取代运行期 panic。
const (
	DefaultTempValue    = 0.7
	DefaultContextValue = 20
	DefaultTimeoutValue = 60
)

type Setting struct {
	Key       string    `xorm:"pk 'key'" json:"key"`
	Value     string    `xorm:"'value'" json:"value"`
	UpdatedAt time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}
