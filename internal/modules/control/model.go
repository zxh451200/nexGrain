// Package control 由 nexadmin add module 生成：Control 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package control

import (
	"time"

	"nextgrain--git/core/database"
)

// Control 对应表 control。
type Control struct {
	database.TenantModel
	Name      string     `gorm:"column:name"`
	Kind      string     `gorm:"column:kind"`
	Warehouse string     `gorm:"column:warehouse"`
	Action    string     `gorm:"column:action"`
	Status    string     `gorm:"column:status"`
	Decision  string     `gorm:"column:decision"`
	DecidedAt *time.Time `gorm:"column:decided_at"`
}

func (Control) TableName() string { return "control" }
