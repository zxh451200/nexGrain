package control

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// taskCols 是 control_task 表的列（与 ControlTask 模型一致）。
var taskCols = []string{"id", "created_at", "updated_at", "tenant_id", "control_id", "warehouse", "action", "payload", "status", "attempts", "last_code", "last_message", "next_retry_at", "sent_at"}

// taskRow 造一行 control_task 查询结果；nextRetryAt / sentAt 为 nil 表示空。
func taskRow(id, controlID int64, status string, attempts, lastCode int, lastMsg string, nextRetryAt, sentAt *time.Time) *sqlmock.Rows {
	var nra, sa any
	if nextRetryAt != nil {
		nra = *nextRetryAt
	}
	if sentAt != nil {
		sa = *sentAt
	}
	return sqlmock.NewRows(taskCols).
		AddRow(id, testTime, testTime, int64(1), controlID, "1号平房仓", "ventilate", `{"action":"ventilate"}`, status, attempts, lastCode, lastMsg, nra, sa)
}

// TestTaskTableName 业务表名合规。
func TestTaskTableName(t *testing.T) {
	if (ControlTask{}).TableName() != "control_task" {
		t.Fatal("下发任务应落在 control_task")
	}
}

// TestNextBackoff 断点续传退避：1 分钟起，逐级放大，封顶 60 分钟。
func TestNextBackoff(t *testing.T) {
	cases := map[int]time.Duration{0: time.Minute, 1: time.Minute, 2: 5 * time.Minute, 3: 15 * time.Minute, 9: time.Hour, 100: time.Hour}
	for attempts, want := range cases {
		if got := nextBackoff(attempts); got != want {
			t.Fatalf("nextBackoff(%d) = %v，期望 %v", attempts, got, want)
		}
	}
}

// TestDispatchers 注册表：P0 只有 mock；未知名回落 mock（不因名字写错而拒绝请求）。
func TestDispatchers(t *testing.T) {
	if names := Names(); len(names) != 1 || names[0] != "mock" {
		t.Fatalf("P0 应只有 mock 下发器，实际 %v", names)
	}
	if _, ok := NewDispatcher("nope"); ok {
		t.Fatal("未知名不应命中注册表")
	}
	if got := dispatcherOrDefault("nope").Name(); got != "mock" {
		t.Fatalf("未知名应回落 mock，实际 %q", got)
	}
	if got := dispatcherOrDefault("").Name(); got != defaultDispatcherName {
		t.Fatalf("空名应回落 %q，实际 %q", defaultDispatcherName, got)
	}
}

// TestMockDispatcher 默认成功；注入 Fail 钩子后按钩子返回（供单测模拟下发失败）。
func TestMockDispatcher(t *testing.T) {
	d := MockDispatcher{}
	res, err := d.Dispatch(context.Background(), ControlTask{Action: "ventilate"})
	if err != nil || res.Code != 0 {
		t.Fatalf("默认应成功: %+v %v", res, err)
	}
	wantErr := errors.New("网关离线")
	bad := MockDispatcher{Fail: func(context.Context, ControlTask) (TaskResult, error) {
		return TaskResult{Code: 500, Message: "gateway down"}, wantErr
	}}
	res, err = bad.Dispatch(context.Background(), ControlTask{})
	if !errors.Is(err, wantErr) || res.Code != 500 {
		t.Fatalf("注入钩子后应按钩子返回: %+v %v", res, err)
	}
}

// TestIssueEnqueuesTask 下发指令与入队在同一事务；随后列表能看到一条 pending 任务。
func TestIssueEnqueuesTask(t *testing.T) {
	db, mock := mockDB(t)
	id := idgen.ID(7201)
	mock.ExpectQuery(quote("SELECT * FROM `control` WHERE id = ?")).
		WillReturnRows(controlRow(int64(id), "1号仓通风", "ventilation", "1号平房仓", "ventilate", "pending", "hold", nil))
	mock.ExpectBegin()
	mock.ExpectExec(quote("UPDATE `control` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(quote("INSERT INTO `control_task`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(quote("SELECT count(*) FROM `control_task`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` ORDER BY id DESC")).
		WillReturnRows(taskRow(9, int64(id), taskPending, 0, 0, "", nil, nil))

	svc := NewService(db)
	if _, err := svc.Issue(tenantCtx(), id, false); err != nil {
		t.Fatalf("Issue 出错: %v", err)
	}
	list, total, err := svc.ListTasks(tenantCtx(), TaskQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListTasks 出错: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("应有一条下发任务，实际 total=%d len=%d", total, len(list))
	}
	if list[0].Status != taskPending || list[0].ControlID != id {
		t.Fatalf("入队任务应 pending 且关联指令: %+v", list[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestListTasksFilters 状态 / 关联指令筛选。
func TestListTasksFilters(t *testing.T) {
	db, mock := mockDB(t)
	where := " WHERE status = ? AND control_id = ?"
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `control_task`"+where)).
		WithArgs(taskFailed, int64(7301)).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `control_task`" + where)).WillReturnRows(sqlmock.NewRows(taskCols))
	_, total, err := NewService(db).ListTasks(tenantCtx(), TaskQuery{Status: taskFailed, ControlID: 7301, Page: 1, PageSize: 5})
	if err != nil || total != 0 {
		t.Fatalf("ListTasks 出错: %v total=%d", err, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispatchSuccess 下发成功：attempts+1、置 sent 并写 sent_at、清空 next_retry_at。
func TestDispatchSuccess(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Dispatch(tenantCtx(), 9, "mock")
	if err != nil {
		t.Fatalf("Dispatch 出错: %v", err)
	}
	if v.Status != taskSent || v.Attempts != 1 || v.SentAt == nil || v.NextRetryAt != nil || v.LastCode != 0 {
		t.Fatalf("成功下发后状态不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispatchFailureSetsBackoff 下发失败：置 failed、写反馈与退避时间（断点续传的依据）。
func TestDispatchFailureSetsBackoff(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 2, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	svc := NewService(db)
	bad := MockDispatcher{Fail: func(context.Context, ControlTask) (TaskResult, error) {
		return TaskResult{}, errors.New("网关离线")
	}}
	v, err := svc.dispatchWith(tenantCtx(), 9, bad)
	if err != nil {
		t.Fatalf("dispatchWith 出错: %v", err)
	}
	if v.Status != taskFailed || v.Attempts != 3 || v.NextRetryAt == nil {
		t.Fatalf("失败后应置 failed 并写退避: %+v", v)
	}
	if !strings.Contains(v.LastMessage, "网关离线") {
		t.Fatalf("应记录失败原因: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispatchNonZeroCodeFails 设备返回非零 code：同样视为失败并退避。
func TestDispatchNonZeroCodeFails(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	svc := NewService(db)
	env := MockDispatcher{Fail: func(context.Context, ControlTask) (TaskResult, error) {
		return TaskResult{Code: 501, Message: "设备拒绝"}, nil
	}}
	v, err := svc.dispatchWith(tenantCtx(), 9, env)
	if err != nil {
		t.Fatalf("dispatchWith 出错: %v", err)
	}
	if v.Status != taskFailed || v.LastCode != 501 || v.NextRetryAt == nil {
		t.Fatalf("非零 code 应置 failed 并留反馈: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRetryRejectsSent 已下发 / 已回执的任务不允许重试（400）。
func TestRetryRejectsSent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskSent, 1, 0, "ok", nil, &testTime))
	_, err := NewService(db).Retry(tenantCtx(), 9, "")
	assertStatus(t, err, 400)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRetryFailedTaskReissues 失败任务重试：读任务 → 再次下发 → 置 sent。
func TestRetryFailedTaskReissues(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskFailed, 1, 500, "boom", timePtr(testTime), nil))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskFailed, 1, 500, "boom", timePtr(testTime), nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	v, err := NewService(db).Retry(tenantCtx(), 9, "mock")
	if err != nil {
		t.Fatalf("Retry 出错: %v", err)
	}
	if v.Status != taskSent || v.Attempts != 2 {
		t.Fatalf("重试成功后应置 sent 且 attempts=2: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispatchDuePicksDueTasks 断点续传：取到期任务逐条补发，统计成功 / 失败。
func TestDispatchDuePicksDueTasks(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `control_task` WHERE status IN (?,?) AND")).
		WillReturnRows(sqlmock.NewRows(taskCols).
			AddRow(int64(11), testTime, testTime, int64(1), int64(7201), "1号仓", "ventilate", "{}", taskFailed, 1, 500, "boom", testTime, nil).
			AddRow(int64(12), testTime, testTime, int64(1), int64(7202), "2号仓", "aerate", "{}", taskPending, 0, 0, "", nil, nil))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnRows(taskRow(11, 7201, taskFailed, 1, 500, "boom", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnRows(taskRow(12, 7202, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	sent, failed, err := NewService(db).DispatchDue(tenantCtx(), "mock", 0)
	if err != nil {
		t.Fatalf("DispatchDue 出错: %v", err)
	}
	if sent != 2 || failed != 0 {
		t.Fatalf("期望 2 成功 0 失败，实际 sent=%d failed=%d", sent, failed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispatchStrictFailureReturnsBadGateway 严格模式（WithStrictDispatch(true)）下下发失败：
// 任务置 failed 并写退避（落库），同时返回 502 业务错误，便于调用方 / 前端直接感知。
func TestDispatchStrictFailureReturnsBadGateway(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	bad := MockDispatcher{Fail: func(context.Context, ControlTask) (TaskResult, error) {
		return TaskResult{}, errors.New("网关离线")
	}}
	v, err := NewService(db).dispatch(tenantCtx(), 9, bad, true)
	if v != nil {
		t.Fatalf("严格模式失败不应返回视图: %+v", v)
	}
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadGateway {
		t.Fatalf("应为 502 业务错误，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err) // 失败仍必须落库（UPDATE 缺一即报未预期调用）
	}
}

// TestDispatchNonStrictFailureReturnsView 默认（非严格）模式下发失败仍返回 nil error + failed 视图（契约不变）。
func TestDispatchNonStrictFailureReturnsView(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	bad := MockDispatcher{Fail: func(context.Context, ControlTask) (TaskResult, error) {
		return TaskResult{Code: 501, Message: "设备拒绝"}, nil
	}}
	v, err := NewService(db).dispatch(tenantCtx(), 9, bad, false)
	if err != nil {
		t.Fatalf("默认模式不应返回错误: %v", err)
	}
	if v == nil || v.Status != taskFailed || v.LastCode != 501 {
		t.Fatalf("应返回 failed 视图并保留反馈: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDispatchDueUnaffectedByStrictMode 严格模式不影响批量断点续传：DispatchDue 直接走 dispatchWith，
// 单条失败只计入 failed 计数而不返回错误（失败分支本身由 TestDispatchFailureSetsBackoff 覆盖）。
func TestDispatchDueUnaffectedByStrictMode(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `control_task` WHERE status IN (?,?) AND")).
		WillReturnRows(sqlmock.NewRows(taskCols).
			AddRow(int64(11), testTime, testTime, int64(1), int64(7201), "1号仓", "ventilate", "{}", taskPending, 0, 0, "", nil, nil))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(11, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))

	sent, failed, err := NewService(db).WithStrictDispatch(true).DispatchDue(tenantCtx(), "mock", 0)
	if err != nil {
		t.Fatalf("批量补发不应受严格模式影响: %v", err)
	}
	if sent != 1 || failed != 0 {
		t.Fatalf("期望 1 成功 0 失败，实际 sent=%d failed=%d", sent, failed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
