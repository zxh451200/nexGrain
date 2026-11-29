package safety

import (
	"bytes"
	"context"
	"encoding/json"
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
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/auth"
	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// TestMain 初始化雪花 ID 生成器（Create 的 BeforeCreate 需要）。
func TestMain(m *testing.M) {
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// coverSafetyColumns 是 safety 表全部列（与模型一致）。
var coverSafetyColumns = []string{"id", "created_at", "updated_at", "tenant_id", "title", "category", "level", "status"}

func safetyRowSet() *sqlmock.Rows {
	created := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(coverSafetyColumns).
		AddRow(int64(7001), created, created, int64(1), "隐患整改", "隐患排查", "high", "open")
}

func tenantMW() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	}
}

func newSafetyEngine(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.GET("/safeties", h.List)
	g.GET("/safeties/:id", h.Get)
	g.POST("/safeties", h.Create)
	g.PUT("/safeties/:id", h.Update)
	g.DELETE("/safeties/:id", h.Delete)
	g.DELETE("/safeties", h.DeleteBatch)
	g.POST("/safeties/:id/close", h.Close)
	g.POST("/safeties/:id/approve", h.Approve)
	g.POST("/safeties/export-async", h.CreateExport)
	return e
}

func doJSON(t *testing.T, e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

// ---- service ----

func TestCoverFormApplySafety(t *testing.T) {
	m := &Safety{}
	f := Form{Title: " 标题 ", Category: " 隐患 ", Level: " high ", Status: " open "}
	if err := f.apply(m); err != nil {
		t.Fatalf("apply 出错: %v", err)
	}
	if m.Title != "标题" || m.Category != "隐患" || m.Level != "high" || m.Status != "open" {
		t.Fatalf("apply 结果不符: %+v", m)
	}
}

func TestCoverIds64Safety(t *testing.T) {
	got := ids64([]idgen.ID{1, 2})
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("ids64=%v", got)
	}
}

func TestCoverServiceGetSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	v, err := NewService(db).Get(context.Background(), idgen.ID(7001))
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.Title != "隐患整改" || v.Level != "high" {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceGetNotFoundSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverSafetyColumns))
	_, err := NewService(db).Get(context.Background(), idgen.ID(999))
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveCreateSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(tenant.With(context.Background(), 1), 0, Form{Title: " 新隐患 ", Category: "违章", Level: "medium"})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v == nil || v.Title != "新隐患" || v.ID == 0 {
		t.Fatalf("Save 新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveUpdateSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(context.Background(), idgen.ID(7001), Form{Title: "隐患整改", Status: "closed"})
	if err != nil {
		t.Fatalf("Save 更新出错: %v", err)
	}
	if v == nil || v.Status != "closed" {
		t.Fatalf("Save 更新结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` ORDER BY id DESC")).WillReturnRows(safetyRowSet())
	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Title != "隐患整改" {
		t.Fatalf("List 结果不符: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListFilterSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety` WHERE level = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE level = ?")).WillReturnRows(safetyRowSet())
	_, total, err := NewService(db).List(context.Background(), ListQuery{Filters: map[string]any{"level": "high"}, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 {
		t.Fatalf("total=%d，期望 1", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListKeywordSafety(t *testing.T) {
	db, mock := mockDB(t)
	like := `%50\%off%`
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety` WHERE (title LIKE ? OR category LIKE ? OR level LIKE ? OR status LIKE ?)")).
		WithArgs(like, like, like, like).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE (title LIKE ? OR category LIKE ? OR level LIKE ? OR status LIKE ?)")).
		WillReturnRows(sqlmock.NewRows(coverSafetyColumns))
	_, total, err := NewService(db).List(context.Background(), ListQuery{Keyword: "50%off", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 0 {
		t.Fatalf("total=%d，期望 0", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceListErrorsSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` ORDER BY id DESC")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db2).List(context.Background(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 出错应返回错误")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceDeleteSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `safety` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceApproveNotFoundSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverSafetyColumns))
	if _, err := NewService(db).Approve(context.Background(), idgen.ID(999)); err == nil {
		t.Fatal("记录不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- handler ----

func TestCoverHandlerListSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` ORDER BY id DESC")).WillReturnRows(safetyRowSet())
	w := doJSON(t, newSafetyEngine(db), http.MethodGet, "/api/v1/safeties?page=1&pageSize=10", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || body.Data.Total != 1 {
		t.Fatalf("响应不符: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	w := doJSON(t, newSafetyEngine(db), http.MethodGet, "/api/v1/safeties/7001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetBadIDSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newSafetyEngine(db), http.MethodGet, "/api/v1/safeties/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerCreateSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties", `{"title":"新隐患"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerCreateBadJSONSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties", `{"level":"high"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerUpdateSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodPut, "/api/v1/safeties/7001", `{"title":"隐患整改"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `safety` WHERE id IN (?)")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodDelete, "/api/v1/safeties/7001", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `safety` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodDelete, "/api/v1/safeties?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchBadSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newSafetyEngine(db), http.MethodDelete, "/api/v1/safeties?ids=abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerCloseSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/7001/close", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerApproveSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/7001/approve", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerCloseBadIDSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/abc/close", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

// ---- export ----

func TestCoverExportKeywordSafety(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/x?keyword=%20abc%20", nil)
	if got := exportKeyword(c); got != "abc" {
		t.Fatalf("query 关键字=%q", got)
	}
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"keyword":"k1"}`))
	c2.Request.Header.Set("Content-Type", "application/json")
	if got := exportKeyword(c2); got != "k1" {
		t.Fatalf("body 关键字=%q", got)
	}
	c3, _ := gin.CreateTestContext(httptest.NewRecorder())
	c3.Request = httptest.NewRequest(http.MethodPost, "/x", nil)
	if got := exportKeyword(c3); got != "" {
		t.Fatalf("空体关键字=%q", got)
	}
}

func TestCoverWriteSafetyRow(t *testing.T) {
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	sh, err := w.NewSheet("安全生产", excel.SheetOptions{Header: safetyExportHeader})
	if err != nil {
		t.Fatalf("NewSheet 出错: %v", err)
	}
	if err := writeSafetyRow(sh, &Safety{Title: "T", Category: "C", Level: "high", Status: "open"}); err != nil {
		t.Fatalf("写行出错: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close 出错: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("xlsx 内容为空")
	}
}

func TestCoverExportJobInvalidParamsSafety(t *testing.T) {
	db, _ := mockDB(t)
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: "{bad"}, func(int, string) {}); err == nil {
		t.Fatal("非法参数应报错")
	}
}

func TestCoverExportJobCountErrorSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":""}`}, func(int, string) {}); err == nil {
		t.Fatal("计数出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverExportJobZeroRowsSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	var lastMsg string
	_, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":""}`}, func(_ int, s string) { lastMsg = s })
	if err == nil {
		t.Fatal("无导出存储时应报错")
	}
	if lastMsg != "共 0 行" {
		t.Fatalf("进度消息=%q", lastMsg)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- module / seed ----

func TestCoverModuleNameSafety(t *testing.T) {
	if (module{}).Name() != "safety" {
		t.Fatalf("Name=%q", module{}.Name())
	}
}

func TestCoverSeedMenusExistingSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "safety:list").
			AddRow(int64(2), "safety:edit").
			AddRow(int64(3), "safety:delete").
			AddRow(int64(4), "dir:safety:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSeedMenusMissingSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_menu`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_menu`")).WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_menu`")).WillReturnResult(sqlmock.NewResult(3, 1))
	mock.ExpectCommit()
	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 导出中心接入 ----

func setJobDefault(t *testing.T, m *job.Manager) {
	t.Helper()
	prev := job.Default()
	job.SetDefault(m)
	t.Cleanup(func() { job.SetDefault(prev) })
}

func TestCoverCreateExportUnavailableSafety(t *testing.T) {
	db, _ := mockDB(t)
	setJobDefault(t, nil)
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/export-async", `{"keyword":""}`)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code=%d，期望 503 (%s)", w.Code, w.Body.String())
	}
}

func TestCoverCreateExportHappySafety(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeSafetyExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db)}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/export-async", `{"keyword":"a"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverRoutesRegisterSafety(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	(module{}).Register(e.Group("/api/v1"), &core.Deps{})
}

func TestCoverHandlerListErrorSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `safety`")).WillReturnError(errors.New("boom"))
	w := doJSON(t, newSafetyEngine(db), http.MethodGet, "/api/v1/safeties", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerGetNotFoundSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverSafetyColumns))
	w := doJSON(t, newSafetyEngine(db), http.MethodGet, "/api/v1/safeties/999", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 第 33 轮补充：隐患排查 / 生命周期 / 保存 / 导出筛选 的未覆盖分支 ----

func TestCoverSafetyExportQueryKeyword(t *testing.T) {
	db, _ := mockDB(t)
	if q := NewService(db).safetyExportQuery(context.Background(), " 隐患 "); q == nil {
		t.Fatal("应返回查询（含关键字分支）")
	}
}

func TestCoverGetHazardNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).
		WillReturnRows(sqlmock.NewRows(coverHazardColumns))
	_, err := NewService(db).getHazard(context.Background(), idgen.ID(7001), idgen.ID(9201))
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGetHazardDBError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).getHazard(context.Background(), idgen.ID(7001), idgen.ID(9201)); err == nil {
		t.Fatal("查询出错应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateHazardBadFoundAt(t *testing.T) {
	db, _ := mockDB(t)
	bad := "2026/10/18"
	if _, err := NewService(db).CreateHazard(context.Background(), idgen.ID(7001), HazardForm{Title: "隐患", FoundAt: &bad}); err == nil {
		t.Fatal("发现时间格式非法应报错")
	}
}

func TestCoverCreateHazardFoundAtSet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety_hazard`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	at := "2026-05-01"
	v, err := NewService(db).CreateHazard(tenant.With(context.Background(), 1), idgen.ID(7001), HazardForm{Title: "隐患", FoundAt: &at})
	if err != nil {
		t.Fatalf("CreateHazard 出错: %v", err)
	}
	if v.FoundAt.UTC().Format("2006-01-02") != "2026-05-01" {
		t.Fatalf("FoundAt=%v", v.FoundAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateHazardCreateError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety_hazard`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).CreateHazard(tenant.With(context.Background(), 1), idgen.ID(7001), HazardForm{Title: "隐患"}); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSetHazardStatusGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).WillReturnError(errors.New("boom"))
	if _, err := NewService(db).SetHazardStatus(context.Background(), idgen.ID(7001), idgen.ID(9201), hazardRectified); err == nil {
		t.Fatal("读取失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSetHazardStatusSaveError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety_hazard` WHERE id = ? AND safety_id = ?")).WillReturnRows(hazardRowSet(hazardOpen))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety_hazard`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).SetHazardStatus(context.Background(), idgen.ID(7001), idgen.ID(9201), hazardRectified); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCloseIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverSafetyColumns).AddRow(int64(7001), now, now, int64(1), "标题", "隐患", "high", "closed"))
	v, err := NewService(db).Close(context.Background(), idgen.ID(7001))
	if err != nil || v == nil || v.Status != "closed" {
		t.Fatalf("已闭环应幂等成功: %+v %v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCloseApprovedGuard(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverSafetyColumns).AddRow(int64(7001), now, now, int64(1), "标题", "隐患", "high", "approved"))
	_, err := NewService(db).Close(context.Background(), idgen.ID(7001))
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusBadRequest {
		t.Fatalf("已审批不可闭环，期望 400，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCloseSaveError(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverSafetyColumns).AddRow(int64(7001), now, now, int64(1), "标题", "隐患", "high", "open"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Close(context.Background(), idgen.ID(7001)); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverApproveIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverSafetyColumns).AddRow(int64(7001), now, now, int64(1), "标题", "隐患", "high", "approved"))
	v, err := NewService(db).Approve(context.Background(), idgen.ID(7001))
	if err != nil || v == nil || v.Status != "approved" {
		t.Fatalf("已审批应幂等成功: %+v %v", v, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverApproveSaveError(t *testing.T) {
	db, mock := mockDB(t)
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows(coverSafetyColumns).AddRow(int64(7001), now, now, int64(1), "标题", "隐患", "high", "open"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Approve(context.Background(), idgen.ID(7001)); err == nil {
		t.Fatal("回写失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerApproveBadIDSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/abc/approve", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverServiceSaveUpdateNotFoundSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(sqlmock.NewRows(coverSafetyColumns))
	_, err := NewService(db).Save(context.Background(), idgen.ID(999), Form{Title: "x"})
	var re *response.Error
	if !errors.As(err, &re) || re.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveCreateErrorSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `safety`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(tenant.With(context.Background(), 1), 0, Form{Title: "x"}); err == nil {
		t.Fatal("新增失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverServiceSaveUpdateErrorSafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `safety` WHERE id = ?")).WillReturnRows(safetyRowSet())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `safety`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(context.Background(), idgen.ID(7001), Form{Title: "x"}); err == nil {
		t.Fatal("更新失败应返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchSkipsEmptySafety(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `safety` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngine(db), http.MethodDelete, "/api/v1/safeties?ids=1,,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchEmptySafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newSafetyEngine(db), http.MethodDelete, "/api/v1/safeties?ids=,", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerHazardCreateBadIDSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/abc/hazards", `{"title":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerHazardStatusBadIDSafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/abc/hazards/9201/status", `{"status":"rectified"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverHandlerHazardStatusBadBodySafety(t *testing.T) {
	db, _ := mockDB(t)
	w := doJSON(t, newHazardEngine(db), http.MethodPost, "/api/v1/safeties/7001/hazards/9201/status", `{}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400 (%s)", w.Code, w.Body.String())
	}
}

// ---- 导出中心：actorID / 并发超限 / 一般错误的未覆盖分支 ----

func newSafetyEngineClaims(db *gorm.DB, uid idgen.ID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(tenantMW())
	e.Use(func(c *gin.Context) {
		auth.SetClaims(c, &auth.Claims{UserID: uid, TenantID: 1})
		c.Next()
	})
	h := NewHandler(NewService(db))
	g := e.Group("/api/v1")
	g.POST("/safeties/export-async", h.CreateExport)
	return e
}

func TestCoverCreateExportWithClaimsSafety(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeSafetyExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0)))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := doJSON(t, newSafetyEngineClaims(db, idgen.ID(42)), http.MethodPost, "/api/v1/safeties/export-async?keyword=k", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportTooManySafety(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeSafetyExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(3)))
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/export-async", "")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("code=%d，期望 429 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportSubmitErrorSafety(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeSafetyExport, NewService(db).ExportJob)
	setJobDefault(t, job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job` WHERE owner_id = ? AND status IN (?,?)")).WillReturnError(errors.New("boom"))
	w := doJSON(t, newSafetyEngine(db), http.MethodPost, "/api/v1/safeties/export-async", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500 (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
