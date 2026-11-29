package control

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/scheduler"
)

// DispatchTaskName 是调度器里「到期任务下发（dispatch-due）」任务的唯一名
// （同时是租约表主键与 sys_setting 覆盖配置的键）。
const DispatchTaskName = "control.dispatch-due"

// dispatchEvery 是「到期任务下发」的默认调度间隔（可被 sys_setting(section=scheduler) 覆盖）。
const dispatchEvery = 5 * time.Minute

// DispatchDue 是「到期任务下发（dispatch-due）」的可复用入口：用默认下发器补发一批到期任务，
// 返回本轮处理（成功 + 失败）的条数。HTTP 端点（POST /controls/tasks/dispatch-due）与调度器都走这里，
// 逻辑单一来源；批内单条失败只计入计数、不中断整批（与既有 Service.DispatchDue 语义一致）。
func DispatchDue(db *gorm.DB, ctx context.Context) (int, error) {
	svc := NewService(db)
	sent, failed, err := svc.DispatchDue(ctx, "", taskDispatchBatch)
	if err != nil {
		return sent + failed, err
	}
	return sent + failed, nil
}

// SchedulerTask 返回「到期任务下发」的调度任务定义，供用户区调度器注册。
//
// P0 为单租户（默认租户 tenant.DefaultID）：调度器无请求上下文，这里显式带上默认租户，
// 让租户隔离照常生效、新建记录也有正确 tenant_id；多租户逐租户调度列为后续（见 docs-biz/16）。
func SchedulerTask() scheduler.Task {
	return scheduler.Task{
		Name:  DispatchTaskName,
		Every: dispatchEvery,
		Run: func(ctx context.Context, db *gorm.DB) (string, error) {
			n, err := DispatchDue(db, tenant.With(ctx, tenant.DefaultID))
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("补发到期下发任务 %d 条", n), nil
		},
	}
}
