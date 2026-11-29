// Package quantity 由 nexadmin add module 生成：Quantity 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package quantity

import (
	"nextgrain--git/core/database"
)

// Quantity 对应表 quantity。
type Quantity struct {
	database.TenantModel
	Warehouse   string  `gorm:"column:warehouse"`
	BookQty     float64 `gorm:"column:book_qty"`
	MeasuredQty float64 `gorm:"column:measured_qty"`
	Deviation   float64 `gorm:"column:deviation"`
	Status      string  `gorm:"column:status"`
}

func (Quantity) TableName() string { return "quantity" }
