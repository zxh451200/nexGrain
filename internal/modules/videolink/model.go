// Package videolink 由 nexadmin add module 生成：Videolink 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package videolink

import (
	"time"

	"nextgrain--git/core/database"
)

// Videolink 对应表 videolink。
type Videolink struct {
	database.TenantModel
	Platform   string  `gorm:"column:platform"`
	ChannelNo  string  `gorm:"column:channel_no"`
	OnlineRate float64 `gorm:"column:online_rate"`
	Status     string  `gorm:"column:status"`
	// GB/T 28181 信令接入配置（用户区自研探测用）。
	PlatformIP     string `gorm:"column:platform_ip"`
	PlatformPort   int    `gorm:"column:platform_port"`
	PlatformID     string `gorm:"column:platform_id"`
	DeviceID       string `gorm:"column:device_id"`
	DeviceUser     string `gorm:"column:device_user"`
	DevicePassword string `gorm:"column:device_password"`
	// 最近一次信令探测的结果。
	ChannelTotal     int        `gorm:"column:channel_total"`
	ChannelOnline    int        `gorm:"column:channel_online"`
	LastProbeAt      *time.Time `gorm:"column:last_probe_at"`
	LastProbeMessage string     `gorm:"column:last_probe_message"`
}

func (Videolink) TableName() string { return "videolink" }
