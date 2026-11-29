// Package report 由 nexadmin add module 生成：Report 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package report

import (
	"time"

	"nextgrain--git/core/database"
)

// Report 对应表 report。
type Report struct {
	database.TenantModel
	Title       string     `gorm:"column:title"`
	Kind        string     `gorm:"column:kind"`
	Period      string     `gorm:"column:period"`
	Status      string     `gorm:"column:status"`
	GeneratedAt *time.Time `gorm:"column:generated_at"`
}

func (Report) TableName() string { return "report" }
