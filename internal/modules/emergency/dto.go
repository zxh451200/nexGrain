package emergency

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID           idgen.ID   `json:"id"`
	Type         string     `json:"type"`
	Title        string     `json:"title"`
	PlanAt       *time.Time `json:"planAt"`
	ActualAt     *time.Time `json:"actualAt"`
	Host         string     `json:"host"`
	Participants int        `json:"participants"`
	Location     string     `json:"location"`
	Result       string     `json:"result"`
	Note         string     `json:"note"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Type         string  `json:"type" binding:"required,max=255"`
	Title        string  `json:"title" binding:"max=255"`
	PlanAt       *string `json:"planAt"`
	ActualAt     *string `json:"actualAt"`
	Host         string  `json:"host" binding:"max=255"`
	Participants int     `json:"participants"`
	Location     string  `json:"location" binding:"max=255"`
	Result       string  `json:"result"`
	Note         string  `json:"note"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
