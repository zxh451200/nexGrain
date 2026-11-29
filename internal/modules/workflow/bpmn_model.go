package workflow

import (
	"nextgrain--git/core/database"
	"nextgrain--git/pkg/idgen"
)

// WfDef 是流程定义（表 biz_wf_def）。definition 以 JSON 文本存储，
// 结构取 internal/x/bpmn.Definition，便于随 BPMN 子集演进而不改表结构。
type WfDef struct {
	database.TenantModel
	DefKey     string `gorm:"column:def_key" json:"defKey"`
	Name       string `gorm:"column:name" json:"name"`
	Status     string `gorm:"column:status" json:"status"`
	Version    int    `gorm:"column:version" json:"version"`
	Definition string `gorm:"column:definition;type:text" json:"definition"`
}

// TableName 业务表名（非 sys_ / plg_ 前缀，符合二开约定）。
func (WfDef) TableName() string { return "biz_wf_def" }

// WfInst 是流程实例（表 biz_wf_inst）。state_json 存 internal/x/bpmn.Instance 的完整快照，
// 表上的 status / def_key / title 等列只用于列表检索与展示。
type WfInst struct {
	database.TenantModel
	DefID       idgen.ID `gorm:"column:def_id;index" json:"defId"`
	DefKey      string   `gorm:"column:def_key;index" json:"defKey"`
	Title       string   `gorm:"column:title" json:"title"`
	BizType     string   `gorm:"column:biz_type" json:"bizType"`
	BusinessKey string   `gorm:"column:business_key" json:"businessKey"`
	Status      string   `gorm:"column:status;index" json:"status"`
	StateJSON   string   `gorm:"column:state_json;type:text" json:"stateJson"`
}

// TableName 业务表名。
func (WfInst) TableName() string { return "biz_wf_inst" }
