// Package patrol 实现粮食仓储的智能巡仓：巡仓任务、路线、检查项与异常上报。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表使用非 sys_ / plg_ 前缀。
package patrol

import (
	"time"

	"nextgrain--git/core/database"
	"nextgrain--git/pkg/idgen"
)

// 巡仓任务状态（普通字符串，不引字典编码）：待执行 -> 进行中 -> 已完成；也允许待执行直接完成（补录）。
const (
	StatusPending    = "pending"     // 待执行
	StatusInProgress = "in_progress" // 进行中（start 后）
	StatusDone       = "done"        // 已完成（finish 后）
)

// IsValidStatus 判断状态取值是否合法（空串视为未设置，由调用方补默认值）。
func IsValidStatus(s string) bool {
	switch s {
	case StatusPending, StatusInProgress, StatusDone:
		return true
	default:
		return false
	}
}

// Patrol 对应表 patrol：一次巡仓任务。
type Patrol struct {
	database.TenantModel
	Warehouse   string     `gorm:"column:warehouse"`
	Route       string     `gorm:"column:route"`
	Assignee    string     `gorm:"column:assignee"`
	Status      string     `gorm:"column:status"`
	ScheduledAt *time.Time `gorm:"column:scheduled_at"`
	StartedAt   *time.Time `gorm:"column:started_at"`
	FinishedAt  *time.Time `gorm:"column:finished_at"`
	Findings    string     `gorm:"column:findings"`
}

func (Patrol) TableName() string { return "patrol" }

// PatrolItem 对应表 patrol_item：任务下的一条检查项明细 / 异常上报。
type PatrolItem struct {
	database.TenantModel
	PatrolID idgen.ID `gorm:"column:patrol_id;index"`
	Point    string   `gorm:"column:point"`
	Item     string   `gorm:"column:item"`
	Result   string   `gorm:"column:result"`
	Remark   string   `gorm:"column:remark"`
	Images   string   `gorm:"column:images"`
}

func (PatrolItem) TableName() string { return "patrol_item" }
