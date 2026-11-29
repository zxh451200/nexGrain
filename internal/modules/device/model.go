// Package device 由 nexadmin add module 生成：Device 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package device

import (
	"nextgrain--git/core/database"
)

// Device 对应表 device。
type Device struct {
	database.TenantModel
	Name     string `gorm:"column:name"`
	Kind     string `gorm:"column:kind"`
	Model    string `gorm:"column:model"`
	Protocol string `gorm:"column:protocol"`
	Location string `gorm:"column:location"`
	Status   string `gorm:"column:status"`
}

func (Device) TableName() string { return "device" }
