package stock

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID        idgen.ID   `json:"id"`
	Warehouse string     `json:"warehouse"`
	GrainType string     `json:"grainType"`
	Quantity  float64    `json:"quantity"`
	Unit      string     `json:"unit"`
	BatchNo   string     `json:"batchNo"`
	InDate    *time.Time `json:"inDate"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Warehouse string  `json:"warehouse" binding:"required,max=255"`
	GrainType string  `json:"grainType" binding:"max=255"`
	Quantity  float64 `json:"quantity"`
	Unit      string  `json:"unit" binding:"max=255"`
	BatchNo   string  `json:"batchNo" binding:"max=255"`
	InDate    *string `json:"inDate"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
