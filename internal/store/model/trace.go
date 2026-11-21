package model

import "time"

// AITrace 是一轮 AI 运行的记录（一轮一行）。字段与 ai.TraceEvent 一一对应，
// 但刻意不复用那个类型：store 不认识 ai 包（§1.1 边界），映射放在 service 层。
//
// 这两个结构不直接过 Wails 边界（服务层用 TraceRun 包一层 ai.TraceEvent），
// 所以没有 json tag——给它们加 tag 会让"哪份是契约"变模糊。
type AITrace struct {
	ID        int64  `xorm:"pk autoincr 'id'"`
	SessionID int64  `xorm:"index 'session_id'"`
	Model     string `xorm:"'model'"`
	// 一轮从第一次模型调用到收尾的总耗时，不是各 step 之和（并行工具会重叠）。
	DurationMS       int64     `xorm:"'duration_ms'"`
	PromptTokens     int       `xorm:"'prompt_tokens'"`
	CompletionTokens int       `xorm:"'completion_tokens'"`
	TotalTokens      int       `xorm:"'total_tokens'"`
	Failure          string    `xorm:"TEXT 'failure'"`
	CreatedAt        time.Time `xorm:"created 'created_at'"`
}

// AITraceStep 是一次组件调用。Seq 是它在那一轮里的下标：ADK 会并行执行同帧的
// 多个 tool_calls，started_at 排序在这种场景下不可靠（同一毫秒），只有采集时的
// 追加顺序是确定的。
type AITraceStep struct {
	ID      int64 `xorm:"pk autoincr 'id'"`
	TraceID int64 `xorm:"index 'trace_id'"`
	// Seq 从 0 开始，同一轮内唯一；加 trace_id 才是查询用的排序键。
	Seq              int    `xorm:"'seq'"`
	Kind             string `xorm:"'kind'"`
	Name             string `xorm:"'name'"`
	Detail           string `xorm:"TEXT 'detail'"`
	Result           string `xorm:"TEXT 'result'"`
	Status           string `xorm:"'status'"`
	DurationMS       int64  `xorm:"'duration_ms'"`
	PromptTokens     int    `xorm:"'prompt_tokens'"`
	CompletionTokens int    `xorm:"'completion_tokens'"`
	Error            string `xorm:"TEXT 'error'"`
}

// 表名必须点名：xorm 默认的蛇形映射对连续大写（AI）没有约定，
// 与其赌它翻成 ai_trace，不如写死——运维和 SQL 里看到的必须是同一个名字。
func (AITrace) TableName() string     { return "ai_trace" }
func (AITraceStep) TableName() string { return "ai_trace_step" }
