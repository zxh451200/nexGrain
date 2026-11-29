package graincond

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID          idgen.ID   `json:"id"`
	Name        string     `json:"name"`
	Warehouse   string     `json:"warehouse"`
	Metric      string     `json:"metric"`
	Value       float64    `json:"value"`
	Unit        string     `json:"unit"`
	CollectedAt *time.Time `json:"collectedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Name        string  `json:"name" binding:"required,max=255"`
	Warehouse   string  `json:"warehouse" binding:"max=255"`
	Metric      string  `json:"metric" binding:"max=255"`
	Value       float64 `json:"value"`
	Unit        string  `json:"unit" binding:"max=255"`
	CollectedAt *string `json:"collectedAt"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
