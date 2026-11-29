package masterdata

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID          idgen.ID   `json:"id"`
	Kind        string     `json:"kind"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	OldValue    string     `json:"oldValue"`
	NewValue    string     `json:"newValue"`
	Reason      string     `json:"reason"`
	Status      string     `json:"status"`
	EffectiveAt *time.Time `json:"effectiveAt"`
	Operator    string     `json:"operator"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Kind        string  `json:"kind" binding:"required,max=255"`
	Code        string  `json:"code" binding:"max=255"`
	Name        string  `json:"name" binding:"max=255"`
	OldValue    string  `json:"oldValue"`
	NewValue    string  `json:"newValue"`
	Reason      string  `json:"reason"`
	Status      string  `json:"status" binding:"max=255"`
	EffectiveAt *string `json:"effectiveAt"`
	Operator    string  `json:"operator" binding:"max=255"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
