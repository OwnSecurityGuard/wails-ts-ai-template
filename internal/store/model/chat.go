package model

import "time"

type ChatSession struct {
	ID          int64     `xorm:"pk autoincr 'id'" json:"id"`
	WorkspaceID int64     `xorm:"index 'workspace_id'" json:"workspaceId"`
	Title       string    `xorm:"'title'" json:"title"`
	Model       string    `xorm:"'model'" json:"model"`
	CreatedAt   time.Time `xorm:"created 'created_at'" json:"createdAt"`
	UpdatedAt   time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}

type ChatMessage struct {
	ID        int64     `xorm:"pk autoincr 'id'" json:"id"`
	SessionID int64     `xorm:"index 'session_id'" json:"sessionId"`
	Role      string    `xorm:"'role'" json:"role"`
	Content   string    `xorm:"TEXT 'content'" json:"content"`
	ToolName  string    `xorm:"'tool_name'" json:"toolName"`
	CreatedAt time.Time `xorm:"created 'created_at'" json:"createdAt"`
}
