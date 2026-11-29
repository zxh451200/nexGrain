// Package pesticide 由 nexadmin add module 生成：Pesticide 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package pesticide

import (
	"time"

	"nextgrain--git/core/database"
)

// Pesticide 对应表 pesticide。
type Pesticide struct {
	database.TenantModel
	Name       string     `gorm:"column:name"`
	BatchNo    string     `gorm:"column:batch_no"`
	Quantity   float64    `gorm:"column:quantity"`
	Unit       string     `gorm:"column:unit"`
	Action     string     `gorm:"column:action"`
	OccurredAt *time.Time `gorm:"column:occurred_at"`
}

func (Pesticide) TableName() string { return "pesticide" }
