// Package quality 由 nexadmin add module 生成：Quality 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package quality

import (
	"time"

	"nextgrain--git/core/database"
)

// Quality 对应表 quality。
type Quality struct {
	database.TenantModel
	SampleNo  string     `gorm:"column:sample_no"`
	GrainType string     `gorm:"column:grain_type"`
	Moisture  float64    `gorm:"column:moisture"`
	Grade     string     `gorm:"column:grade"`
	Result    string     `gorm:"column:result"`
	SampledAt *time.Time `gorm:"column:sampled_at"`
}

func (Quality) TableName() string { return "quality" }
