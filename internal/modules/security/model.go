// Package security 由 nexadmin add module 生成：Security 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package security

import (
	"nextgrain--git/core/database"
)

// Security 对应表 security。
type Security struct {
	database.TenantModel
	Name     string `gorm:"column:name"`
	Kind     string `gorm:"column:kind"`
	Location string `gorm:"column:location"`
	Status   string `gorm:"column:status"`
}

func (Security) TableName() string { return "security" }
