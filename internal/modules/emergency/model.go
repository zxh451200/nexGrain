// Package emergency 由 nexadmin add module 生成：Emergency 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package emergency

import (
	"time"

	"nextgrain--git/core/database"
)

// Emergency 对应表 emergency。
type Emergency struct {
	database.TenantModel
	Type         string     `gorm:"column:type"`
	Title        string     `gorm:"column:title"`
	PlanAt       *time.Time `gorm:"column:plan_at"`
	ActualAt     *time.Time `gorm:"column:actual_at"`
	Host         string     `gorm:"column:host"`
	Participants int        `gorm:"column:participants"`
	Location     string     `gorm:"column:location"`
	Result       string     `gorm:"column:result"`
	Note         string     `gorm:"column:note"`
}

func (Emergency) TableName() string { return "emergency" }
