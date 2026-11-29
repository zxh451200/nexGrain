package calib

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID         idgen.ID   `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	DeviceCode string     `json:"deviceCode"`
	CheckDate  *time.Time `json:"checkDate"`
	NextDue    *time.Time `json:"nextDue"`
	Result     string     `json:"result"`
	Remark     string     `json:"remark"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Name       string  `json:"name" binding:"required,max=255"`
	Kind       string  `json:"kind" binding:"max=255"`
	DeviceCode string  `json:"deviceCode" binding:"max=255"`
	CheckDate  *string `json:"checkDate"`
	NextDue    *string `json:"nextDue"`
	Result     string  `json:"result" binding:"max=255"`
	Remark     string  `json:"remark"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
