package kb

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID        idgen.ID  `json:"id"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	Content   string    `json:"content"`
	Tags      string    `json:"tags"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Title    string `json:"title" binding:"required,max=255"`
	Category string `json:"category" binding:"max=255"`
	Content  string `json:"content"`
	Tags     string `json:"tags" binding:"max=255"`
	Status   string `json:"status" binding:"max=255"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}

// Answer 是智能问答的返回体：AI 是否启用、答案文本与命中片段。
// AI 未启用时 enabled=false 且 answer 为空，仍返回 hits 供前端展示检索结果。
type Answer struct {
	Answer  string `json:"answer"`
	Enabled bool   `json:"enabled"`
	Hits    []Hit  `json:"hits"`
}

// Status 是知识库的 AI 与索引状态（GET /kb/status）。
type Status struct {
	Enabled bool   `json:"enabled"`
	Model   string `json:"model"`
	Docs    int64  `json:"docs"`
	Chunks  int64  `json:"chunks"`
}
