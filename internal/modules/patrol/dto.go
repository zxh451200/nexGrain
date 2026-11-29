package patrol

import (
	"encoding/json"
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是巡仓任务接口返回的表示（ID 一律是字符串）。
type View struct {
	ID          idgen.ID   `json:"id"`
	Warehouse   string     `json:"warehouse"`
	Route       string     `json:"route"`
	Assignee    string     `json:"assignee"`
	Status      string     `json:"status"`
	ScheduledAt *time.Time `json:"scheduledAt"`
	StartedAt   *time.Time `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
	Findings    string     `json:"findings"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改巡仓任务的请求体。
// 只接受任务本身可编辑的字段：状态流转（start / finish）与结论（findings）走各自的接口，不在这里改。
type Form struct {
	Warehouse   string  `json:"warehouse" binding:"required,max=255"`
	Route       string  `json:"route" binding:"max=255"`
	Assignee    string  `json:"assignee" binding:"max=128"`
	ScheduledAt *string `json:"scheduledAt"`
}

// ItemView 是检查项明细 / 异常上报的返回表示（ID 一律是字符串，images 是 JSON 数组）。
type ItemView struct {
	ID        idgen.ID        `json:"id"`
	PatrolID  idgen.ID        `json:"patrolId"`
	Point     string          `json:"point"`
	Item      string          `json:"item"`
	Result    string          `json:"result"`
	Remark    string          `json:"remark"`
	Images    json.RawMessage `json:"images"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// ItemForm 是一条检查项明细 / 异常上报的请求体。
type ItemForm struct {
	Point  string          `json:"point" binding:"required,max=128"`
	Item   string          `json:"item" binding:"max=255"`
	Result string          `json:"result" binding:"max=32"`
	Remark string          `json:"remark" binding:"max=500"`
	Images json.RawMessage `json:"images"`
}

// FinishForm 是完成巡仓（finish）的请求体：填结论文案，并可选把本次检查项一并落库。
type FinishForm struct {
	Findings string     `json:"findings"`
	Items    []ItemForm `json:"items"`
}

// Template 是一个内置巡仓检查项模板：一个检查点 + 若干检查项文案（纯函数返回，不落库）。
type Template struct {
	Point string   `json:"point"`
	Items []string `json:"items"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Status   string
	Filters  map[string]any
	Page     int
	PageSize int
}
