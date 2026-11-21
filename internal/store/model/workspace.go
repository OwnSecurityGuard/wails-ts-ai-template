package model

import "time"

// Workspace 是应用的顶层单位：会话、数据条目、记忆、技能与磁盘目录都归属它。
// 默认工作区固定 id=1（迁移把存量数据都归到它），不允许删除。
type Workspace struct {
	ID   int64  `xorm:"pk autoincr 'id'" json:"id"`
	Name string `xorm:"'name'" json:"name"`
	// Dir 是用户创建工作区时选的目录，作为 workspace_files 工具的只读根。
	// 迁移把存量工作区指向应用数据目录下的默认位置；新工作区由用户提供绝对路径。
	Dir       string    `xorm:"'dir'" json:"dir"`
	IsCurrent bool      `xorm:"'is_current'" json:"isCurrent"`
	CreatedAt time.Time `xorm:"created 'created_at'" json:"createdAt"`
	UpdatedAt time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}

func (Workspace) TableName() string { return "workspace" }

// WorkspaceMemory 是一工作区一份的白盒记忆：整段文本，前端可直接编辑，
// Send 时作为附加系统指令进模型上下文。不做自动抽取——那属于另一个产品。
type WorkspaceMemory struct {
	ID          int64     `xorm:"pk autoincr 'id'" json:"id"`
	WorkspaceID int64     `xorm:"unique index 'workspace_id'" json:"workspaceId"`
	Content     string    `xorm:"TEXT 'content'" json:"content"`
	UpdatedAt   time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}

func (WorkspaceMemory) TableName() string { return "workspace_memory" }

// WorkspaceSkill 有两种 kind：
//   - "tool"：内置工具的启用开关，Name 是工具名，Enabled 决定本轮是否挂载。
//   - "instruction"：Markdown 技能说明，Enabled 时内容附加到系统提示词。
//
// 两种都按工作区隔离；工作区目录里的同名 .md 只是给人看的镜像，事实源是这张表。
type WorkspaceSkill struct {
	ID          int64     `xorm:"pk autoincr 'id'" json:"id"`
	WorkspaceID int64     `xorm:"index unique(uk_ws_skill) 'workspace_id'" json:"workspaceId"`
	Kind        string    `xorm:"unique(uk_ws_skill) 'kind'" json:"kind"`
	Name        string    `xorm:"unique(uk_ws_skill) 'name'" json:"name"`
	Description string    `xorm:"'description'" json:"description"`
	Content     string    `xorm:"TEXT 'content'" json:"content"`
	Enabled     bool      `xorm:"'enabled'" json:"enabled"`
	CreatedAt   time.Time `xorm:"created 'created_at'" json:"createdAt"`
	UpdatedAt   time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}

func (WorkspaceSkill) TableName() string { return "workspace_skill" }

const (
	SkillKindTool        = "tool"
	SkillKindInstruction = "instruction"
)

// DefaultWorkspaceID 是迁移时承接所有存量数据的工作区。
const DefaultWorkspaceID int64 = 1
