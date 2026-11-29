// Package graincond 由 nexadmin add module 生成：Graincond 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package graincond

import (
	"time"

	"nextgrain--git/core/database"
)

// Graincond 对应表 graincond。
type Graincond struct {
	database.TenantModel
	Name        string     `gorm:"column:name"`
	Warehouse   string     `gorm:"column:warehouse"`
	Metric      string     `gorm:"column:metric"`
	Value       float64    `gorm:"column:value"`
	Unit        string     `gorm:"column:unit"`
	CollectedAt *time.Time `gorm:"column:collected_at"`
}

func (Graincond) TableName() string { return "graincond" }
