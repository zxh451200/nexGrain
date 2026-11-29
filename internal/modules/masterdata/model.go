// Package masterdata 由 nexadmin add module 生成：Masterdata 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package masterdata

import (
	"time"

	"nextgrain--git/core/database"
)

// Masterdata 对应表 masterdata。
type Masterdata struct {
	database.TenantModel
	Kind        string     `gorm:"column:kind"`
	Code        string     `gorm:"column:code"`
	Name        string     `gorm:"column:name"`
	OldValue    string     `gorm:"column:old_value"`
	NewValue    string     `gorm:"column:new_value"`
	Reason      string     `gorm:"column:reason"`
	Status      string     `gorm:"column:status"`
	EffectiveAt *time.Time `gorm:"column:effective_at"`
	Operator    string     `gorm:"column:operator"`
}

func (Masterdata) TableName() string { return "masterdata" }
