// Package grainqa 由 nexadmin add module 生成：Grainqa 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package grainqa

import (
	"nextgrain--git/core/database"
)

// Grainqa 对应表 grainqa。
type Grainqa struct {
	database.TenantModel
	Title    string `gorm:"column:title"`
	Question string `gorm:"column:question"`
	Answer   string `gorm:"column:answer"`
	Source   string `gorm:"column:source"`
	Status   string `gorm:"column:status"`
}

func (Grainqa) TableName() string { return "grainqa" }
