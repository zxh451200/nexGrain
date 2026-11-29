// Package duty 由 nexadmin add module 生成：Duty 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package duty

import (
	"time"

	"nextgrain--git/core/database"
)

// Duty 对应表 duty。
type Duty struct {
	database.TenantModel
	Shift      string     `gorm:"column:shift"`
	Keeper     string     `gorm:"column:keeper"`
	HandoverAt *time.Time `gorm:"column:handover_at"`
	Note       string     `gorm:"column:note"`
}

func (Duty) TableName() string { return "duty" }
