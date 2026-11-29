package base

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID        idgen.ID  `json:"id"`
	Name      string    `json:"name"`
	Zone      string    `json:"zone"`
	GrainType string    `json:"grainType"`
	Capacity  float64   `json:"capacity"`
	Status    string    `json:"status"`
	Kqdm      string    `json:"kqdm"`
	Cfdm      string    `json:"cfdm"`
	Ajdh      string    `json:"ajdh"`
	Hwdm      string    `json:"hwdm"`
	Xzqh      string    `json:"xzqh"`
	Jd        *float64  `json:"jd"`
	Wd        *float64  `json:"wd"`
	Cflx      string    `json:"cflx"`
	Cfzt      string    `json:"cfzt"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Name      string  `json:"name" binding:"required,max=255"`
	Zone      string  `json:"zone" binding:"max=255"`
	GrainType string  `json:"grainType" binding:"max=255"`
	Capacity  float64 `json:"capacity"`
	Status    string  `json:"status" binding:"max=255"`
	// 监管上报编码与地理字段：可空，只做去空白，不做枚举校验（长度/口径以省级平台现行文档为准）。
	Kqdm string   `json:"kqdm" binding:"max=21"`
	Cfdm string   `json:"cfdm" binding:"max=25"`
	Ajdh string   `json:"ajdh" binding:"max=28"`
	Hwdm string   `json:"hwdm" binding:"max=30"`
	Xzqh string   `json:"xzqh" binding:"max=6"`
	Jd   *float64 `json:"jd"`
	Wd   *float64 `json:"wd"`
	Cflx string   `json:"cflx" binding:"max=255"`
	Cfzt string   `json:"cfzt" binding:"max=255"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
