// Package alarm 由 nexadmin add module 生成：Alarm 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package alarm

import (
	"nextgrain--git/core/database"
)

// Alarm 对应表 alarm。
type Alarm struct {
	database.TenantModel
	RuleName  string  `gorm:"column:rule_name"`
	Level     string  `gorm:"column:level"`
	Metric    string  `gorm:"column:metric"`
	Threshold float64 `gorm:"column:threshold"`
	Status    string  `gorm:"column:status"`
}

func (Alarm) TableName() string { return "alarm" }
