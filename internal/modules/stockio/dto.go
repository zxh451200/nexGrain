package stockio

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID           idgen.ID   `json:"id"`
	Warehouse    string     `json:"warehouse"`
	Variety      string     `json:"variety"`
	Kind         string     `json:"kind"`
	Qty          float64    `json:"qty"`
	Unit         string     `json:"unit"`
	DocNo        string     `json:"docNo"`
	Counterparty string     `json:"counterparty"`
	PlanAt       *time.Time `json:"planAt"`
	OccurredAt   *time.Time `json:"occurredAt"`
	Status       string     `json:"status"`
	Operator     string     `json:"operator"`
	Remark       string     `json:"remark"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Warehouse    string  `json:"warehouse" binding:"required,max=255"`
	Variety      string  `json:"variety" binding:"max=255"`
	Kind         string  `json:"kind" binding:"max=255"`
	Qty          float64 `json:"qty"`
	Unit         string  `json:"unit" binding:"max=255"`
	DocNo        string  `json:"docNo" binding:"max=255"`
	Counterparty string  `json:"counterparty" binding:"max=255"`
	PlanAt       *string `json:"planAt"`
	OccurredAt   *string `json:"occurredAt"`
	Status       string  `json:"status" binding:"max=255"`
	Operator     string  `json:"operator" binding:"max=255"`
	Remark       string  `json:"remark"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
