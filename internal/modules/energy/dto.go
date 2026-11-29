package energy

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID          idgen.ID   `json:"id"`
	Warehouse   string     `json:"warehouse"`
	Meter       string     `json:"meter"`
	Kind        string     `json:"kind"`
	Value       float64    `json:"value"`
	Unit        string     `json:"unit"`
	PeriodStart *time.Time `json:"periodStart"`
	PeriodEnd   *time.Time `json:"periodEnd"`
	Cost        *float64   `json:"cost"`
	Remark      string     `json:"remark"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Warehouse   string   `json:"warehouse" binding:"required,max=255"`
	Meter       string   `json:"meter" binding:"max=128"`
	Kind        string   `json:"kind" binding:"required,max=32"`
	Value       float64  `json:"value" binding:"gte=0"`
	Unit        string   `json:"unit" binding:"max=32"`
	PeriodStart *string  `json:"periodStart"`
	PeriodEnd   *string  `json:"periodEnd"`
	Cost        *float64 `json:"cost" binding:"omitempty,gte=0"`
	Remark      string   `json:"remark" binding:"max=500"`
}

// ListQuery 是列表查询条件：关键字 + 类型 / 仓房 / 日期范围（闭区间日期，按月趋势用开始日期）。
type ListQuery struct {
	Keyword   string
	Kind      string
	Warehouse string
	From      *time.Time
	To        *time.Time
	Page      int
	PageSize  int
}
