// Package safety 由 nexadmin add module 生成：Safety 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package safety

import (
	"nextgrain--git/core/database"
)

// Safety 对应表 safety。
type Safety struct {
	database.TenantModel
	Title    string `gorm:"column:title"`
	Category string `gorm:"column:category"`
	Level    string `gorm:"column:level"`
	Status   string `gorm:"column:status"`
}

func (Safety) TableName() string { return "safety" }
