// Package videoai 由 nexadmin add module 生成：Videoai 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package videoai

import (
	"time"

	"nextgrain--git/core/database"
)

// Videoai 对应表 videoai。
type Videoai struct {
	database.TenantModel
	Channel    string     `gorm:"column:channel"`
	Behavior   string     `gorm:"column:behavior"`
	Level      string     `gorm:"column:level"`
	OccurredAt *time.Time `gorm:"column:occurred_at"`
	Status     string     `gorm:"column:status"`
}

func (Videoai) TableName() string { return "videoai" }
