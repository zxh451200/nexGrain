package alarm

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID        idgen.ID  `json:"id"`
	RuleName  string    `json:"ruleName"`
	Level     string    `json:"level"`
	Metric    string    `json:"metric"`
	Threshold float64   `json:"threshold"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	RuleName  string  `json:"ruleName" binding:"required,max=255"`
	Level     string  `json:"level" binding:"max=255"`
	Metric    string  `json:"metric" binding:"max=255"`
	Threshold float64 `json:"threshold"`
	Status    string  `json:"status" binding:"max=255"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
