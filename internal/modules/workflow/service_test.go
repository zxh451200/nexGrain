package workflow

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

func TestMain(m *testing.M) {
	_ = idgen.Init(1)
	os.Exit(m.Run())
}

// mockDB 起一个 sqlmock 的 gorm DB；SkipDefaultTransaction 省去 mock Begin/Commit。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(
		mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true},
	)
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func tenantCtx() context.Context { return tenant.With(context.Background(), 1) }

func wfCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "title", "biz_type", "status", "submitter"})
}

func expectInsert(mock sqlmock.Sqlmock, table string) {
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `" + table + "`")).WillReturnResult(sqlmock.NewResult(1, 1))
}

func expectUpdate(mock sqlmock.Sqlmock, table string) {
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `" + table + "` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectFirst(mock sqlmock.Sqlmock, table string, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `" + table + "` WHERE id = ?")).WillReturnRows(rows)
}

// ---------- service ----------

func TestWorkflowList(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `workflow`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `workflow`")).WillReturnRows(
		wfCols().AddRow(int64(1), now, now, int64(1), "T", "pesticide", "pending", "alice"),
	)
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(list) != 1 || list[0].Submitter != "alice" {
		t.Fatalf("err=%v total=%d list=%+v", err, total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestWorkflowListKeyword(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `workflow`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `workflow`")).WillReturnRows(wfCols())
	list, total, err := NewService(db).List(context.Background(), ListQuery{
		Keyword: " 药 ", Filters: map[string]any{"status": "pending"}, Page: 1, PageSize: 10,
	})
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("err=%v total=%d", err, total)
	}
}

func TestWorkflowListErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `workflow`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 失败应报错")
	}
	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `workflow`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `workflow`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db2).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 失败应报错")
	}
}

func TestWorkflowGet(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", "draft", "bob"))
	v, err := NewService(db).Get(context.Background(), 5)
	if err != nil || v.ID != 5 || v.Submitter != "bob" {
		t.Fatalf("v=%+v err=%v", v, err)
	}

	db2, mock2 := mockDB(t)
	expectFirst(mock2, "workflow", wfCols())
	if _, err := NewService(db2).Get(context.Background(), 5); err == nil {
		t.Fatal("不存在应报错")
	}

	db3, mock3 := mockDB(t)
	mock3.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `workflow` WHERE id = ?")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db3).Get(context.Background(), 5); err == nil {
		t.Fatal("查询失败应报错")
	}
}

func TestWorkflowSaveCreate(t *testing.T) {
	db, mock := mockDB(t)
	expectInsert(mock, "workflow")
	v, err := NewService(db).Save(tenantCtx(), 0, Form{Title: " 审批 ", BizType: "pesticide"})
	if err != nil || v.Title != "审批" || v.ID == 0 {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestWorkflowSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "old", "", "draft", ""))
	expectUpdate(mock, "workflow")
	v, err := NewService(db).Save(tenantCtx(), 5, Form{Title: "new", Status: "pending"})
	if err != nil || v.ID != 5 || v.Status != "pending" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestWorkflowSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "workflow", wfCols())
	if _, err := NewService(db).Save(tenantCtx(), 5, Form{Title: "x"}); err == nil {
		t.Fatal("不存在应报错")
	}
}

func TestWorkflowSaveCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `workflow`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Save(tenantCtx(), 0, Form{Title: "x"}); err == nil {
		t.Fatal("插入失败应报错")
	}
}

func TestWorkflowDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `workflow`")).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestWorkflowTransition(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", "draft", ""))
	expectUpdate(mock, "workflow")
	v, err := NewService(db).Transition(tenantCtx(), 5, "submit")
	if err != nil || v.Status != "pending" {
		t.Fatalf("v=%+v err=%v", v, err)
	}
}

func TestWorkflowTransitionErrors(t *testing.T) {
	db, mock := mockDB(t)
	expectFirst(mock, "workflow", wfCols())
	if _, err := NewService(db).Transition(tenantCtx(), 5, "submit"); err == nil {
		t.Fatal("不存在应报错")
	}

	db2, mock2 := mockDB(t)
	now := time.Now()
	expectFirst(mock2, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", "draft", ""))
	if _, err := NewService(db2).Transition(tenantCtx(), 5, "approve"); err == nil {
		t.Fatal("非法动作应报错")
	}
}

// ---------- handler ----------

func wfEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/workflows", h.List)
	g.GET("/workflows/:id", h.Get)
	g.POST("/workflows", h.Create)
	g.PUT("/workflows/:id", h.Update)
	g.DELETE("/workflows/:id", h.Delete)
	g.DELETE("/workflows", h.DeleteBatch)
	g.POST("/workflows/:id/submit", h.Submit)
	g.POST("/workflows/:id/approve", h.Approve)
	g.POST("/workflows/:id/reject", h.Reject)
	g.POST("/workflows/:id/withdraw", h.Withdraw)
	return e
}

func doReq(e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func TestWorkflowHandlerList(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `workflow`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `workflow`")).WillReturnRows(
		wfCols().AddRow(int64(1), now, now, int64(1), "T", "", "draft", ""),
	)
	w := doReq(wfEngine(db), http.MethodGet, "/api/v1/workflows?page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestWorkflowHandlerListError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `workflow`")).WillReturnError(errors.New("boom"))
	if w := doReq(wfEngine(db), http.MethodGet, "/api/v1/workflows", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestWorkflowHandlerGet(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", "draft", ""))
	if w := doReq(wfEngine(db), http.MethodGet, "/api/v1/workflows/5", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(wfEngine(db2), http.MethodGet, "/api/v1/workflows/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	db3, mock3 := mockDB(t)
	expectFirst(mock3, "workflow", wfCols())
	if w := doReq(wfEngine(db3), http.MethodGet, "/api/v1/workflows/5", ""); w.Code != http.StatusNotFound {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestWorkflowHandlerCreate(t *testing.T) {
	db, mock := mockDB(t)
	expectInsert(mock, "workflow")
	if w := doReq(wfEngine(db), http.MethodPost, "/api/v1/workflows", `{"title":"T"}`); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	db2, _ := mockDB(t)
	if w := doReq(wfEngine(db2), http.MethodPost, "/api/v1/workflows", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestWorkflowHandlerUpdate(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "old", "", "draft", ""))
	expectUpdate(mock, "workflow")
	if w := doReq(wfEngine(db), http.MethodPut, "/api/v1/workflows/5", `{"title":"new"}`); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(wfEngine(db2), http.MethodPut, "/api/v1/workflows/abc", `{"title":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestWorkflowHandlerDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `workflow`")).WillReturnResult(sqlmock.NewResult(0, 1))
	if w := doReq(wfEngine(db), http.MethodDelete, "/api/v1/workflows/5", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(wfEngine(db2), http.MethodDelete, "/api/v1/workflows/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestWorkflowHandlerDeleteBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `workflow`")).WillReturnResult(sqlmock.NewResult(0, 2))
	if w := doReq(wfEngine(db), http.MethodDelete, "/api/v1/workflows?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := mockDB(t)
	if w := doReq(wfEngine(db2), http.MethodDelete, "/api/v1/workflows", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	db3, _ := mockDB(t)
	if w := doReq(wfEngine(db3), http.MethodDelete, "/api/v1/workflows?ids=abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
}

func TestWorkflowHandlerActions(t *testing.T) {
	now := time.Now()
	cases := map[string]struct{ path, want string }{
		"submit":   {"/api/v1/workflows/5/submit", "pending"},
		"withdraw": {"/api/v1/workflows/5/withdraw", "draft"},
		"approve":  {"/api/v1/workflows/5/approve", "approved"},
		"reject":   {"/api/v1/workflows/5/reject", "rejected"},
	}
	starts := map[string]string{"submit": "draft", "withdraw": "pending", "approve": "pending", "reject": "pending"}
	for action, tc := range cases {
		t.Run(action, func(t *testing.T) {
			db, mock := mockDB(t)
			expectFirst(mock, "workflow", wfCols().AddRow(int64(5), now, now, int64(1), "T", "", starts[action], ""))
			expectUpdate(mock, "workflow")
			w := doReq(wfEngine(db), http.MethodPost, tc.path, "")
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"`+tc.want+`"`) {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestWorkflowHandlerActionBadID(t *testing.T) {
	db, _ := mockDB(t)
	if w := doReq(wfEngine(db), http.MethodPost, "/api/v1/workflows/abc/submit", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

// ---------- seed / 元信息 ----------

func TestWorkflowSeedIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	rows := sqlmock.NewRows([]string{"id", "code"}).
		AddRow(int64(1), "workflow:list").
		AddRow(int64(2), "workflow:edit").
		AddRow(int64(3), "workflow:delete").
		AddRow(int64(4), "workflow:def:list").
		AddRow(int64(5), "workflow:def:edit").
		AddRow(int64(6), "workflow:def:delete").
		AddRow(int64(7), "workflow:inst:list").
		AddRow(int64(8), "workflow:inst:edit").
		AddRow(int64(9), "workflow:inst:action").
		AddRow(int64(10), "workflow:submit").
		AddRow(int64(11), "workflow:approve").
		AddRow(int64(12), "workflow:reject")
	mock.ExpectQuery(regexp.QuoteMeta("FROM `sys_menu`")).WillReturnRows(rows)
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestWorkflowSeedError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("FROM `sys_menu`")).WillReturnError(errors.New("boom"))
	if err := (module{}).SeedOnStartup(db); err == nil {
		t.Fatal("期望报错")
	}
}

func TestWorkflowMeta(t *testing.T) {
	if (module{}).Name() != "workflow" {
		t.Fatal("模块名应为 workflow")
	}
	if (Workflow{}).TableName() != "workflow" {
		t.Fatal("表名应为 workflow")
	}
	if (WfDef{}).TableName() != "biz_wf_def" {
		t.Fatal("流程定义表名应为 biz_wf_def")
	}
	if (WfInst{}).TableName() != "biz_wf_inst" {
		t.Fatal("流程实例表名应为 biz_wf_inst")
	}
}
