// Package calib 由 nexadmin add module 生成：Calib 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package calib

import (
	"time"

	"nextgrain--git/core/database"
)

// Calib 对应表 calib。
type Calib struct {
	database.TenantModel
	Name       string     `gorm:"column:name"`
	Kind       string     `gorm:"column:kind"`
	DeviceCode string     `gorm:"column:device_code"`
	CheckDate  *time.Time `gorm:"column:check_date"`
	NextDue    *time.Time `gorm:"column:next_due"`
	Result     string     `gorm:"column:result"`
	Remark     string     `gorm:"column:remark"`
}

func (Calib) TableName() string { return "calib" }
