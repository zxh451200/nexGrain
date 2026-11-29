package duty

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID         idgen.ID   `json:"id"`
	Shift      string     `json:"shift"`
	Keeper     string     `json:"keeper"`
	HandoverAt *time.Time `json:"handoverAt"`
	Note       string     `json:"note"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Shift      string  `json:"shift" binding:"required,max=255"`
	Keeper     string  `json:"keeper" binding:"max=255"`
	HandoverAt *string `json:"handoverAt"`
	Note       string  `json:"note"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
