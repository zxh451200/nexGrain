package report

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID          idgen.ID   `json:"id"`
	Title       string     `json:"title"`
	Kind        string     `json:"kind"`
	Period      string     `json:"period"`
	Status      string     `json:"status"`
	GeneratedAt *time.Time `json:"generatedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Title       string  `json:"title" binding:"required,max=255"`
	Kind        string  `json:"kind" binding:"max=255"`
	Period      string  `json:"period" binding:"max=255"`
	Status      string  `json:"status" binding:"max=255"`
	GeneratedAt *string `json:"generatedAt"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
