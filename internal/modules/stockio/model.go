// Package stockio 由 nexadmin add module 生成：Stockio 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package stockio

import (
	"time"

	"nextgrain--git/core/database"
)

// Stockio 对应表 stockio。
type Stockio struct {
	database.TenantModel
	Warehouse    string     `gorm:"column:warehouse"`
	Variety      string     `gorm:"column:variety"`
	Kind         string     `gorm:"column:kind"`
	Qty          float64    `gorm:"column:qty"`
	Unit         string     `gorm:"column:unit"`
	DocNo        string     `gorm:"column:doc_no"`
	Counterparty string     `gorm:"column:counterparty"`
	PlanAt       *time.Time `gorm:"column:plan_at"`
	OccurredAt   *time.Time `gorm:"column:occurred_at"`
	Status       string     `gorm:"column:status"`
	Operator     string     `gorm:"column:operator"`
	Remark       string     `gorm:"column:remark"`
}

func (Stockio) TableName() string { return "stockio" }
