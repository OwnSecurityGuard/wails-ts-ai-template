package model

import "time"

type DemoItem struct {
	ID          int64     `xorm:"pk autoincr 'id'" json:"id"`
	WorkspaceID int64     `xorm:"index 'workspace_id'" json:"workspaceId"`
	Name        string    `xorm:"'name'" json:"name"`
	Price       float64   `xorm:"'price'" json:"price"`
	Quantity    int       `xorm:"'quantity'" json:"quantity"`
	CreatedAt   time.Time `xorm:"created 'created_at'" json:"createdAt"`
	UpdatedAt   time.Time `xorm:"updated 'updated_at'" json:"updatedAt"`
}
