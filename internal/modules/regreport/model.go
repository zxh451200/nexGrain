// Package regreport 由 nexadmin add module 生成：Regreport 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package regreport

import (
	"time"

	"nextgrain--git/core/database"
)

// Regreport 对应表 regreport。
type Regreport struct {
	database.TenantModel
	ReportType  string     `gorm:"column:report_type"`
	Period      string     `gorm:"column:period"`
	Status      string     `gorm:"column:status"`
	SentAt      *time.Time `gorm:"column:sent_at"`
	Attempts    int        `gorm:"column:attempts"`
	LastCode    int        `gorm:"column:last_code"`
	LastMessage string     `gorm:"column:last_message"`
	NextRetryAt *time.Time `gorm:"column:next_retry_at"`
}

func (Regreport) TableName() string { return "regreport" }
