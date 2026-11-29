// Package door 由 nexadmin add module 生成：Door 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package door

import (
	"time"

	"nextgrain--git/core/database"
)

// Door 对应表 door。
type Door struct {
	database.TenantModel
	Warehouse  string     `gorm:"column:warehouse"`
	DoorNo     string     `gorm:"column:door_no"`
	EventType  string     `gorm:"column:event_type"`
	OccurredAt *time.Time `gorm:"column:occurred_at"`
	Status     string     `gorm:"column:status"`
}

func (Door) TableName() string { return "door" }
