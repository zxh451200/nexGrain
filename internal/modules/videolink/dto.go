package videolink

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID         idgen.ID `json:"id"`
	Platform   string   `json:"platform"`
	ChannelNo  string   `json:"channelNo"`
	OnlineRate float64  `json:"onlineRate"`
	Status     string   `json:"status"`
	// 信令接入配置（不回传设备密码）与最近一次探测结果。
	PlatformIP       string     `json:"platformIp"`
	PlatformPort     int        `json:"platformPort"`
	PlatformID       string     `json:"platformId"`
	DeviceID         string     `json:"deviceId"`
	DeviceUser       string     `json:"deviceUser"`
	ChannelTotal     int        `json:"channelTotal"`
	ChannelOnline    int        `json:"channelOnline"`
	LastProbeAt      *time.Time `json:"lastProbeAt"`
	LastProbeMessage string     `json:"lastProbeMessage"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Platform       string  `json:"platform" binding:"required,max=255"`
	ChannelNo      string  `json:"channelNo" binding:"max=255"`
	OnlineRate     float64 `json:"onlineRate"`
	Status         string  `json:"status" binding:"max=255"`
	PlatformIP     string  `json:"platformIp" binding:"max=64"`
	PlatformPort   int     `json:"platformPort"`
	PlatformID     string  `json:"platformId" binding:"max=64"`
	DeviceID       string  `json:"deviceId" binding:"max=64"`
	DeviceUser     string  `json:"deviceUser" binding:"max=64"`
	DevicePassword string  `json:"devicePassword" binding:"max=128"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
