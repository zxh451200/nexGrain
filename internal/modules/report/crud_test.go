package report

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

// newMockDB 与 overview_test.go 的 mockDB 同源，额外打开 SkipDefaultTransaction，省去 mock Begin/Commit。
func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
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

func reportCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "title", "kind", "period", "status", "generated_at"})
}

func expectReportSelect(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report` WHERE id = ?")).WillReturnRows(rows)
}

func expectInsertReport(mock sqlmock.Sqlmock) {
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `report`")).WillReturnResult(sqlmock.NewResult(1, 1))
}

func expectUpdateReport(mock sqlmock.Sqlmock) {
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `report` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
}

// ---------- service ----------

func TestReportList(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(
		reportCols().
			AddRow(int64(2), now, now, int64(1), "B", "daily", "2026-10-18", "generated", &now).
			AddRow(int64(1), now, now, int64(1), "A", "monthly", "2026-10", "", nil),
	)
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("total=%d len=%d", total, len(list))
	}
	if list[0].Title != "B" || list[0].GeneratedAt == nil {
		t.Fatalf("第一行=%+v", list[0])
	}
	if list[1].GeneratedAt != nil {
		t.Fatalf("第二行 generatedAt 应为 nil: %+v", list[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportListKeywordAndFilter(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).
		WillReturnRows(reportCols())
	list, total, err := NewService(db).List(context.Background(), ListQuery{
		Keyword: "  药 ", Filters: map[string]any{"status": "generated"}, Page: 1, PageSize: 10,
	})
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("err=%v total=%d len=%d", err, total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportListErrors(t *testing.T) {
	t.Run("count 失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("期望报错")
		}
	})
	t.Run("find 失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnError(errors.New("boom"))
		if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
			t.Fatal("期望报错")
		}
	})
}

func TestReportGet(t *testing.T) {
	t.Run("命中", func(t *testing.T) {
		db, mock := newMockDB(t)
		now := time.Now()
		expectReportSelect(mock, reportCols().AddRow(int64(7), now, now, int64(1), "T", "daily", "p", "draft", nil))
		v, err := NewService(db).Get(context.Background(), 7)
		if err != nil || v.ID != 7 || v.Title != "T" {
			t.Fatalf("v=%+v err=%v", v, err)
		}
	})
	t.Run("不存在", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectReportSelect(mock, reportCols())
		if _, err := NewService(db).Get(context.Background(), 7); err == nil {
			t.Fatal("期望 NotFound")
		}
	})
	t.Run("查询失败", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report` WHERE id = ?")).WillReturnError(errors.New("boom"))
		if _, err := NewService(db).Get(context.Background(), 7); err == nil {
			t.Fatal("期望报错")
		}
	})
}

func TestReportSaveCreate(t *testing.T) {
	db, mock := newMockDB(t)
	expectInsertReport(mock)
	v, err := NewService(db).Save(tenantCtx(), 0, Form{Title: " 日报 ", Kind: "daily", Period: "p"})
	if err != nil {
		t.Fatalf("Save 失败: %v", err)
	}
	if v.Title != "日报" || v.ID == 0 {
		t.Fatalf("v=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportSaveUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectReportSelect(mock, reportCols().AddRow(int64(7), now, now, int64(1), "old", "daily", "p", "draft", nil))
	expectUpdateReport(mock)
	v, err := NewService(db).Save(tenantCtx(), 7, Form{Title: "new", Status: "generated"})
	if err != nil {
		t.Fatalf("Save 失败: %v", err)
	}
	if v.ID != 7 || v.Title != "new" || v.Status != "generated" {
		t.Fatalf("v=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportSaveUpdateNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	expectReportSelect(mock, reportCols())
	if _, err := NewService(db).Save(tenantCtx(), 7, Form{Title: "x"}); err == nil {
		t.Fatal("期望 NotFound")
	}
}

func TestReportSaveBadGeneratedAt(t *testing.T) {
	db, _ := newMockDB(t)
	bad := "not-a-date"
	if _, err := NewService(db).Save(tenantCtx(), 0, Form{Title: "x", GeneratedAt: &bad}); err == nil {
		t.Fatal("非法 generatedAt 应报错")
	}
}

func TestReportDelete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `report`")).WillReturnResult(sqlmock.NewResult(0, 2))
	if err := NewService(db).Delete(tenantCtx(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}
}

func TestReportGenerate(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectReportSelect(mock, reportCols().AddRow(int64(9), now, now, int64(1), "T", "daily", "p", "draft", nil))
	expectUpdateReport(mock)
	v, err := NewService(db).Generate(tenantCtx(), 9)
	if err != nil {
		t.Fatalf("Generate 失败: %v", err)
	}
	if v.Status != "generated" || v.GeneratedAt == nil {
		t.Fatalf("v=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportGenerateNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	expectReportSelect(mock, reportCols())
	if _, err := NewService(db).Generate(tenantCtx(), 9); err == nil {
		t.Fatal("期望 NotFound")
	}
}

// ---------- handler ----------

func reportEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/reports", h.List)
	g.GET("/reports/:id", h.Get)
	g.POST("/reports", h.Create)
	g.PUT("/reports/:id", h.Update)
	g.DELETE("/reports/:id", h.Delete)
	g.DELETE("/reports", h.DeleteBatch)
	g.POST("/reports/:id/generate", h.Generate)
	g.POST("/reports/export-async", h.CreateExport)
	return e
}

func doReportReq(e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	var r *strings.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	var req *http.Request
	if r != nil {
		req = httptest.NewRequest(method, path, r)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func TestReportHandlerList(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `report`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `report`")).WillReturnRows(
		reportCols().AddRow(int64(1), now, now, int64(1), "T", "daily", "p", "draft", nil),
	)
	w := doReportReq(reportEngine(db), http.MethodGet, "/api/v1/reports?page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestReportHandlerGetParamID(t *testing.T) {
	db, _ := newMockDB(t)
	w := doReportReq(reportEngine(db), http.MethodGet, "/api/v1/reports/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestReportHandlerGetNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	expectReportSelect(mock, reportCols())
	w := doReportReq(reportEngine(db), http.MethodGet, "/api/v1/reports/7", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestReportHandlerCreate(t *testing.T) {
	db, mock := newMockDB(t)
	expectInsertReport(mock)
	w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports", `{"title":"T","kind":"daily"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"title":"T"`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestReportHandlerCreateBadJSON(t *testing.T) {
	db, _ := newMockDB(t)
	w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports", "{bad")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestReportHandlerUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectReportSelect(mock, reportCols().AddRow(int64(7), now, now, int64(1), "old", "", "", "", nil))
	expectUpdateReport(mock)
	w := doReportReq(reportEngine(db), http.MethodPut, "/api/v1/reports/7", `{"title":"new"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestReportHandlerUpdateBadID(t *testing.T) {
	db, _ := newMockDB(t)
	w := doReportReq(reportEngine(db), http.MethodPut, "/api/v1/reports/abc", `{"title":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestReportHandlerDelete(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `report`")).WillReturnResult(sqlmock.NewResult(0, 1))
	if w := doReportReq(reportEngine(db), http.MethodDelete, "/api/v1/reports/7", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := newMockDB(t)
	if w := doReportReq(reportEngine(db2), http.MethodDelete, "/api/v1/reports/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestReportHandlerDeleteBatch(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `report`")).WillReturnResult(sqlmock.NewResult(0, 2))
	if w := doReportReq(reportEngine(db), http.MethodDelete, "/api/v1/reports?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
	db2, _ := newMockDB(t)
	if w := doReportReq(reportEngine(db2), http.MethodDelete, "/api/v1/reports", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	db3, _ := newMockDB(t)
	if w := doReportReq(reportEngine(db3), http.MethodDelete, "/api/v1/reports?ids=abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
}

func TestReportHandlerGenerate(t *testing.T) {
	db, mock := newMockDB(t)
	now := time.Now()
	expectReportSelect(mock, reportCols().AddRow(int64(9), now, now, int64(1), "T", "", "", "draft", nil))
	expectUpdateReport(mock)
	if w := doReportReq(reportEngine(db), http.MethodPost, "/api/v1/reports/9/generate", ""); w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	db2, _ := newMockDB(t)
	if w := doReportReq(reportEngine(db2), http.MethodPost, "/api/v1/reports/abc/generate", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

// ---------- seed / 元信息 ----------

func TestReportSeedIdempotent(t *testing.T) {
	db, mock := newMockDB(t)
	rows := sqlmock.NewRows([]string{"id", "code"}).
		AddRow(int64(1), "report:list").
		AddRow(int64(2), "report:edit").
		AddRow(int64(3), "report:delete")
	mock.ExpectQuery(regexp.QuoteMeta("FROM `sys_menu`")).WillReturnRows(rows)
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 失败: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestReportSeedOnStartupError(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("FROM `sys_menu`")).WillReturnError(errors.New("boom"))
	if err := (module{}).SeedOnStartup(db); err == nil {
		t.Fatal("期望报错")
	}
}

func TestReportMeta(t *testing.T) {
	if (module{}).Name() != "report" {
		t.Fatal("模块名应为 report")
	}
	if (Report{}).TableName() != "report" {
		t.Fatal("表名应为 report")
	}
}
