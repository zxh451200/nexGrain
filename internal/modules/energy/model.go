// Package energy 实现粮食仓储的能耗登记与碳排放估算（P2，只做「储」这一段：台账 + 估算，不含设备控制）。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表使用 biz_ 前缀。
package energy

import (
	"time"

	"nextgrain--git/core/database"
)

// Energy 对应表 biz_energy：某仓房/计量点在一个统计期内的能耗用量。
type Energy struct {
	database.TenantModel
	Warehouse   string     `gorm:"column:warehouse"`
	Meter       string     `gorm:"column:meter"`
	Kind        string     `gorm:"column:kind"`
	Value       float64    `gorm:"column:value"`
	Unit        string     `gorm:"column:unit"`
	PeriodStart *time.Time `gorm:"column:period_start"`
	PeriodEnd   *time.Time `gorm:"column:period_end"`
	Cost        *float64   `gorm:"column:cost"`
	Remark      string     `gorm:"column:remark"`
}

func (Energy) TableName() string { return "biz_energy" }
