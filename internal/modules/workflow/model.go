// Package workflow 由 nexadmin add module 生成：Workflow 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package workflow

import (
	"nextgrain--git/core/database"
)

// Workflow 对应表 workflow。
type Workflow struct {
	database.TenantModel
	Title     string `gorm:"column:title"`
	BizType   string `gorm:"column:biz_type"`
	Status    string `gorm:"column:status"`
	Submitter string `gorm:"column:submitter"`
}

func (Workflow) TableName() string { return "workflow" }
