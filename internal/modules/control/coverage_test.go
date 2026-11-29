package control

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/job"
)

// duePrefix 是断点续传「取到期任务」查询的公共前缀（与既有测试一致）。
const duePrefix = "SELECT * FROM `control_task` WHERE status IN (?,?) AND"

// newTaskEngine 注册下发任务相关的只读 / 手动触发路由（不经权限 / 审计中间件），用 sqlmock 驱动。
func newTaskEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.Use(func(c *gin.Context) { c.Request = c.Request.WithContext(tenantCtx()); c.Next() })
	g.GET("/controls/tasks", h.ListTasks)
	g.POST("/controls/tasks/dispatch-due", h.CreateDispatchDue)
	g.POST("/controls/tasks/:id/dispatch", h.DispatchOne)
	g.POST("/controls/tasks/:id/retry", h.RetryOne)
	return e
}

// ---- schedule.go：包级 DispatchDue 与 SchedulerTask ----

func TestCoverScheduleDispatchDueOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnRows(sqlmock.NewRows(taskCols))
	n, err := DispatchDue(db, tenantCtx())
	if err != nil {
		t.Fatalf("DispatchDue 出错: %v", err)
	}
	if n != 0 {
		t.Fatalf("空批应返回 0，实际 %d", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverScheduleDispatchDueError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnError(errStub)
	if _, err := DispatchDue(db, tenantCtx()); err == nil {
		t.Fatal("查询失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSchedulerTaskRun(t *testing.T) {
	task := SchedulerTask()
	if task.Name != DispatchTaskName || task.Every != dispatchEvery || task.Run == nil {
		t.Fatalf("调度任务定义不符: %+v", task)
	}
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnRows(sqlmock.NewRows(taskCols))
	summary, err := task.Run(context.Background(), db)
	if err != nil {
		t.Fatalf("Run 出错: %v", err)
	}
	if !strings.Contains(summary, "0") {
		t.Fatalf("摘要应含补发条数: %q", summary)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnError(errStub)
	if _, err := task.Run(context.Background(), db2); err == nil {
		t.Fatal("查询失败应返回错误")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service.DispatchDue 的错误分支 ----

func TestCoverServiceDispatchDueQueryError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnError(errStub)
	if _, _, err := NewService(db).DispatchDue(tenantCtx(), "mock", 5); err == nil {
		t.Fatal("查询失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceDispatchDueRowError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).
		WillReturnRows(sqlmock.NewRows(taskCols).
			AddRow(int64(11), testTime, testTime, int64(1), int64(7201), "1号仓", "ventilate", "{}", taskPending, 0, 0, "", nil, nil))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnError(errStub)
	sent, failed, err := NewService(db).DispatchDue(tenantCtx(), "mock", 5)
	if err == nil {
		t.Fatal("单条读取失败应返回错误")
	}
	if sent != 0 || failed != 0 {
		t.Fatalf("出错前不应计数，实际 sent=%d failed=%d", sent, failed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service.DispatchDueJob（control.dispatch 任务处理器）----

func TestCoverDispatchDueJobBadParams(t *testing.T) {
	if _, err := NewService(nil).DispatchDueJob(context.Background(), &job.Job{Params: "not-json"}, func(int, string) {}); err == nil {
		t.Fatal("非法参数应报错")
	}
}

func TestCoverDispatchDueJobSuccess(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnRows(sqlmock.NewRows(taskCols))
	progress := -1
	if _, err := NewService(db).DispatchDueJob(tenantCtx(), &job.Job{Params: `{"dispatcher":"mock","limit":5}`}, func(p int, _ string) { progress = p }); err != nil {
		t.Fatalf("DispatchDueJob 出错: %v", err)
	}
	if progress != 100 {
		t.Fatalf("应汇报进度 100，实际 %d", progress)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDispatchDueJobError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnError(errStub)
	if _, err := NewService(db).DispatchDueJob(tenantCtx(), &job.Job{}, func(int, string) {}); err == nil {
		t.Fatal("查询失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler.ListTasks ----

func TestCoverHandlerListTasksOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control_task`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` ORDER BY id DESC")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	w := doJSON(newTaskEngine(db), http.MethodGet, "/api/v1/controls/tasks?page=1&pageSize=10", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerListTasksBadControlID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newTaskEngine(db), http.MethodGet, "/api/v1/controls/tasks?controlId=abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestCoverHandlerListTasksDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control_task`")).WillReturnError(errStub)
	w := doJSON(newTaskEngine(db), http.MethodGet, "/api/v1/controls/tasks", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler.RetryOne ----

func TestCoverHandlerRetryOneOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskFailed, 1, 500, "boom", timePtr(testTime), nil))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskFailed, 1, 500, "boom", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newTaskEngine(db), http.MethodPost, "/api/v1/controls/tasks/9/retry", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerRetryOneBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newTaskEngine(db), http.MethodPost, "/api/v1/controls/tasks/abc/retry", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// ---- Handler.CreateDispatchDue ----

func TestCoverHandlerCreateDispatchDueOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnRows(sqlmock.NewRows(taskCols))
	w := doJSON(newTaskEngine(db), http.MethodPost, "/api/v1/controls/tasks/dispatch-due", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "batch") {
		t.Fatalf("响应应含 batch 字段: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerCreateDispatchDueError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(duePrefix)).WillReturnError(errStub)
	w := doJSON(newTaskEngine(db), http.MethodPost, "/api/v1/controls/tasks/dispatch-due", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler.DispatchOne ----

func TestCoverHandlerDispatchOneBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(newTaskEngine(db), http.MethodPost, "/api/v1/controls/tasks/abc/dispatch", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

func TestCoverHandlerDispatchOneWithBody(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(newTaskEngine(db), http.MethodPost, "/api/v1/controls/tasks/9/dispatch", `{"dispatcher":"mock"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- dispatcherFromBody ----

func TestCoverDispatcherFromBody(t *testing.T) {
	newCtx := func(body string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		if body == "" {
			c.Request = httptest.NewRequest(http.MethodPost, "/x", nil)
		} else {
			req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			c.Request = req
		}
		return c
	}
	if got := dispatcherFromBody(newCtx("")); got != "" {
		t.Fatalf("无请求体应返回空，实际 %q", got)
	}
	if got := dispatcherFromBody(newCtx("{not json")); got != "" {
		t.Fatalf("非法体应返回空，实际 %q", got)
	}
	if got := dispatcherFromBody(newCtx(`{"dispatcher":" mock "}`)); got != "mock" {
		t.Fatalf("应取到并裁剪下发器名，实际 %q", got)
	}
}

// ---- getTask / dispatch / dispatchWith / Retry 的错误分支 ----

func TestCoverGetTaskNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(taskCols))
	_, err := NewService(db).getTask(tenantCtx(), 999)
	assertStatus(t, err, http.StatusNotFound)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGetTaskDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnError(errStub)
	if _, err := NewService(db).getTask(tenantCtx(), 1); err == nil {
		t.Fatal("查询报错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDispatchGetTaskError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnError(errStub)
	if _, err := NewService(db).dispatch(tenantCtx(), 9, dispatcherOrDefault("mock"), false); err == nil {
		t.Fatal("读取失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverDispatchWithSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).
		WillReturnRows(taskRow(9, 7201, taskPending, 0, 0, "", nil, nil))
	mock.ExpectExec(quote("UPDATE `control_task` SET")).WillReturnError(errStub)
	if _, err := NewService(db).dispatchWith(tenantCtx(), 9, MockDispatcher{}); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverRetryGetTaskError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE id = ?")).WillReturnError(errStub)
	if _, err := NewService(db).Retry(tenantCtx(), 9, ""); err == nil {
		t.Fatal("读取失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service.ListTasks 的错误分支 ----

func TestCoverServiceListTasksCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control_task`")).WillReturnError(errStub)
	if _, _, err := NewService(db).ListTasks(tenantCtx(), TaskQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("计数失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListTasksFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control_task`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` ORDER BY id DESC")).WillReturnError(errStub)
	if _, _, err := NewService(db).ListTasks(tenantCtx(), TaskQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("查询失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerListTasksWithControlID(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(quote("SELECT count(*) FROM `control_task` WHERE control_id = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(quote("SELECT * FROM `control_task` WHERE control_id = ? ORDER BY id DESC")).
		WillReturnRows(sqlmock.NewRows(taskCols))
	w := doJSON(newTaskEngine(db), http.MethodGet, "/api/v1/controls/tasks?controlId=7201", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
