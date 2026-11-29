package pesticide

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID         idgen.ID   `json:"id"`
	Name       string     `json:"name"`
	BatchNo    string     `json:"batchNo"`
	Quantity   float64    `json:"quantity"`
	Unit       string     `json:"unit"`
	Action     string     `json:"action"`
	OccurredAt *time.Time `json:"occurredAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Name       string  `json:"name" binding:"required,max=255"`
	BatchNo    string  `json:"batchNo" binding:"max=255"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit" binding:"max=255"`
	Action     string  `json:"action" binding:"max=255"`
	OccurredAt *string `json:"occurredAt"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
