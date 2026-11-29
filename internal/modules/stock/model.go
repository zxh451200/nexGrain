// Package stock 由 nexadmin add module 生成：Stock 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package stock

import (
	"time"

	"nextgrain--git/core/database"
)

// Stock 对应表 stock。
type Stock struct {
	database.TenantModel
	Warehouse string     `gorm:"column:warehouse"`
	GrainType string     `gorm:"column:grain_type"`
	Quantity  float64    `gorm:"column:quantity"`
	Unit      string     `gorm:"column:unit"`
	BatchNo   string     `gorm:"column:batch_no"`
	InDate    *time.Time `gorm:"column:in_date"`
}

func (Stock) TableName() string { return "stock" }
