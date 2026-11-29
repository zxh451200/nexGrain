package regreport

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/scheduler"
)

// RetryTaskName 是调度器里「失败报文重试」任务的唯一名
// （同时是租约表主键与 sys_setting 覆盖配置的键）。
const RetryTaskName = "regreport.retry-failed"

// retryEvery 是「失败报文重试」的默认调度间隔（可被 sys_setting(section=scheduler) 覆盖）。
const retryEvery = 10 * time.Minute

// RetryFailed 是「失败报文重试」的可复用入口：扫描 status='failed' 且到期的上报（单次最多 limit 条），
// 逐条重试，返回（成功, 仍失败）计数。供用户区调度器调用；用默认上传器（P0 为 mock），
// 逻辑与任务中心 retryDue 单一来源。
func RetryFailed(db *gorm.DB, ctx context.Context, limit int) (sent int, failed int, err error) {
	svc := NewService(db)
	_, sent, failed, err = svc.retryDue(ctx, limit)
	return sent, failed, err
}

// SchedulerTask 返回「失败报文重试」的调度任务定义，供用户区调度器注册。
//
// P0 为单租户（默认租户 tenant.DefaultID）：调度器无请求上下文，这里显式带上默认租户，
// 让租户隔离照常生效、新建防篡改摘要也有正确 tenant_id；多租户逐租户调度列为后续（见 docs-biz/16）。
func SchedulerTask() scheduler.Task {
	return scheduler.Task{
		Name:  RetryTaskName,
		Every: retryEvery,
		Run: func(ctx context.Context, db *gorm.DB) (string, error) {
			sent, failed, err := RetryFailed(db, tenant.With(ctx, tenant.DefaultID), retryJobBatch)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("重试失败上报：成功 %d 条、仍失败 %d 条", sent, failed), nil
		},
	}
}
