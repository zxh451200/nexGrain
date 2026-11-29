package quality

import (
	"time"

	"nextgrain--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID        idgen.ID   `json:"id"`
	SampleNo  string     `json:"sampleNo"`
	GrainType string     `json:"grainType"`
	Moisture  float64    `json:"moisture"`
	Grade     string     `json:"grade"`
	Result    string     `json:"result"`
	SampledAt *time.Time `json:"sampledAt"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	SampleNo  string  `json:"sampleNo" binding:"required,max=255"`
	GrainType string  `json:"grainType" binding:"max=255"`
	Moisture  float64 `json:"moisture"`
	Grade     string  `json:"grade" binding:"max=255"`
	Result    string  `json:"result" binding:"max=255"`
	SampledAt *string `json:"sampledAt"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
