package videoai

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID         idgen.ID   `json:"id"`
	Channel    string     `json:"channel"`
	Behavior   string     `json:"behavior"`
	Level      string     `json:"level"`
	OccurredAt *time.Time `json:"occurredAt"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Channel    string  `json:"channel" binding:"required,max=255"`
	Behavior   string  `json:"behavior" binding:"max=255"`
	Level      string  `json:"level" binding:"max=255"`
	OccurredAt *string `json:"occurredAt"`
	Status     string  `json:"status" binding:"max=255"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
