// Package base 由 nexadmin add module 生成：Base 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package base

import (
	"nextgrain--git/core/database"
)

// Base 对应表 base。
type Base struct {
	database.TenantModel
	Name      string  `gorm:"column:name"`
	Zone      string  `gorm:"column:zone"`
	GrainType string  `gorm:"column:grain_type"`
	Capacity  float64 `gorm:"column:capacity"`
	Status    string  `gorm:"column:status"`

	// 监管上报编码与地理字段（全部可空，为对接省级/国家平台预留，留空位、不臆造取值/枚举）。
	// kqdm/cfdm 引用 LS/T 1714-2018；xzqh 引用 GB/T 2260；jd/wd 引用数据规范 2020（Decimal(20,6)）；
	// cflx 引用 LS/T 1705；cfzt 引用 LS/T 1715-2023。长度/口径以省级平台现行文档为准。
	Kqdm string   `gorm:"column:kqdm"`
	Cfdm string   `gorm:"column:cfdm"`
	Ajdh string   `gorm:"column:ajdh"`
	Hwdm string   `gorm:"column:hwdm"`
	Xzqh string   `gorm:"column:xzqh"`
	Jd   *float64 `gorm:"column:jd"`
	Wd   *float64 `gorm:"column:wd"`
	Cflx string   `gorm:"column:cflx"`
	Cfzt string   `gorm:"column:cfzt"`
}

func (Base) TableName() string { return "base" }
