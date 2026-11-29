package calib

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/job"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 calib 尚未覆盖的真实逻辑：列表关键字/筛选、详情、保存/删除、到期 handler、
// 参考模板接口、异步导出的参数解析与错误分支、HTTP 入参校验与路由注册。用 sqlmock + httptest。

func initIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func calibCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "name", "kind", "device_code", "check_date", "next_due", "result", "remark"}
}

func calibRows() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(calibCols()).
		AddRow(int64(1), at, at, int64(1), "温度计1", "温度仪表", "TC-1", at, at, "合格", "")
}

func calibRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/calibs", h.List)
	e.GET("/calibs/templates", h.Templates)
	e.GET("/calibs/:id", h.Get)
	e.POST("/calibs", h.Create)
	e.PUT("/calibs/:id", h.Update)
	e.DELETE("/calibs/:id", h.Delete)
	e.DELETE("/calibs", h.DeleteBatch)
	e.GET("/calibs/:id/due", h.Due)
	e.POST("/calibs/export-async", h.CreateExport)
	return e
}

func doCalib(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func ctxWithTenant() context.Context { return tenant.With(context.Background(), 1) }

// ---- 路由注册门禁：静态段 /calibs/templates 与 /calibs/:id 不得冲突 ----

func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// ---- Service：列表关键字 + Filters ----

func TestServiceListKeywordAndFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("name LIKE ? OR kind LIKE ? OR device_code LIKE ? OR result LIKE ?")).
		WithArgs("%温度%", "%温度%", "%温度%", "%温度%", "温度仪表").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())

	list, total, err := NewService(db).List(ctxWithTenant(), ListQuery{
		Keyword: " 温度 ", Filters: map[string]any{"kind": "温度仪表"}, Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Name != "温度计1" {
		t.Fatalf("列表结果不符: total=%d %+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Get ----

func TestServiceGetNotFoundAndOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	svc := NewService(db)
	if _, err := svc.Get(ctxWithTenant(), 7); err == nil {
		t.Fatal("不存在应报错")
	}
	v, err := svc.Get(ctxWithTenant(), 1)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v.ID != 1 || v.Name != "温度计1" || v.DeviceCode != "TC-1" {
		t.Fatalf("详情不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Save / Delete ----

func TestServiceSaveCreate(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `calib`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(ctxWithTenant(), 0, Form{Name: " 新表 ", Kind: " 温度仪表 ", CheckDate: ptr("2026-01-02"), NextDue: ptr("2027-01-02")})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v.ID == 0 || v.Name != "新表" || v.CheckDate == nil || v.NextDue == nil {
		t.Fatalf("新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdateAndNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `calib`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(ctxWithTenant(), 1, Form{Name: "改名", Kind: "衡器"})
	if err != nil {
		t.Fatalf("Save 修改出错: %v", err)
	}
	if v.Name != "改名" || v.Kind != "衡器" {
		t.Fatalf("修改未写入新值: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery("FROM `calib`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db2).Save(ctxWithTenant(), 9, Form{Name: "x"}); err == nil {
		t.Fatal("修改不存在应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveInvalidNextDue(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	if _, err := NewService(db).Save(ctxWithTenant(), 1, Form{Name: "x", NextDue: ptr("bad")}); err == nil {
		t.Fatal("非法 nextDue 应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `calib`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(ctxWithTenant(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP 层 ----

func TestHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	e := calibRouter(NewHandler(NewService(db)))
	w := doCalib(e, http.MethodGet, "/calibs?keyword=温度&page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerGetBadAndNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnError(gorm.ErrRecordNotFound)
	e := calibRouter(NewHandler(NewService(db)))
	if w := doCalib(e, http.MethodGet, "/calibs/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodGet, "/calibs/0", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodGet, "/calibs/7", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateValidationAndOK(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `calib`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	e := calibRouter(NewHandler(NewService(db)))
	if w := doCalib(e, http.MethodPost, "/calibs", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodPost, "/calibs", `{"kind":"温度仪表"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 name 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodPost, "/calibs", `{"name":"温度计1","kind":"温度仪表"}`); w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerUpdateBadIDAndBadDate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	e := calibRouter(NewHandler(NewService(db)))
	if w := doCalib(e, http.MethodPut, "/calibs/abc", `{"name":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodPut, "/calibs/5", `{"name":"x","checkDate":"bad"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 checkDate 应 400，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerUpdateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(calibRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `calib`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := calibRouter(NewHandler(NewService(db)))
	w := doCalib(e, http.MethodPut, "/calibs/5", `{"name":"改名","kind":"衡器"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteAndBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `calib`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := calibRouter(NewHandler(NewService(db)))
	if w := doCalib(e, http.MethodDelete, "/calibs/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodDelete, "/calibs/5", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectBegin()
	mock2.ExpectExec("DELETE FROM `calib`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock2.ExpectCommit()
	e2 := calibRouter(NewHandler(NewService(db2)))
	if w := doCalib(e2, http.MethodDelete, "/calibs", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e2, http.MethodDelete, "/calibs?ids=a,b", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e2, http.MethodDelete, "/calibs?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 到期判断 handler ----

func TestHandlerDue(t *testing.T) {
	db, mock := mockDB(t)
	future := time.Now().AddDate(0, 0, 10)
	past := time.Now().AddDate(0, 0, -10)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"id", "next_due"}).AddRow(int64(1), nil))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"id", "next_due"}).AddRow(int64(1), future))
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"id", "next_due"}).AddRow(int64(1), past))
	mock.ExpectQuery("FROM `calib`").WillReturnError(gorm.ErrRecordNotFound)
	e := calibRouter(NewHandler(NewService(db)))
	if w := doCalib(e, http.MethodGet, "/calibs/abc/due", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doCalib(e, http.MethodGet, "/calibs/1/due", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"hasDue":false`) {
		t.Fatalf("无到期日应 200 hasDue=false: %d %s", w.Code, w.Body.String())
	}
	if w := doCalib(e, http.MethodGet, "/calibs/1/due", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"overdue":false`) {
		t.Fatalf("未来到期应未逾期: %d %s", w.Code, w.Body.String())
	}
	if w := doCalib(e, http.MethodGet, "/calibs/1/due", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"overdue":true`) {
		t.Fatalf("过去到期应逾期: %d %s", w.Code, w.Body.String())
	}
	if w := doCalib(e, http.MethodGet, "/calibs/9/due", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 参考模板接口 ----

func TestHandlerTemplates(t *testing.T) {
	db, _ := mockDB(t)
	e := calibRouter(NewHandler(NewService(db)))
	w := doCalib(e, http.MethodGet, "/calibs/templates", "")
	if w.Code != http.StatusOK {
		t.Fatalf("模板应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"templates"`) || !strings.Contains(w.Body.String(), `"note"`) {
		t.Fatalf("响应应含 templates 与 note: %s", w.Body.String())
	}
}

// ---- 异步导出 ----

func TestExportKeyword(t *testing.T) {
	get := func(target string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, target, nil)
		return exportKeyword(c)
	}
	if got := get("/x?keyword=%20abc%20"); got != "abc" {
		t.Fatalf("GET 关键字=%q", got)
	}
	post := func(body string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		return exportKeyword(c)
	}
	if got := post(`{"keyword":"body-kw"}`); got != "body-kw" {
		t.Fatalf("POST 关键字=%q", got)
	}
	if got := post("not-json"); got != "" {
		t.Fatalf("非法体应留空: %q", got)
	}
}

func TestExportJobErrors(t *testing.T) {
	if _, err := NewService(nil).ExportJob(context.Background(), &job.Job{Params: "not-json"}, func(int, string) {}); err == nil {
		t.Fatal("非法任务参数应报错")
	}
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":"k"}`}, func(int, string) {}); err == nil {
		t.Fatal("计数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestWriteCalibRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("计量标定", excel.SheetOptions{Header: calibExportHeader})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := writeCalibRow(sh, &Calib{Name: "温度计1", Kind: "温度仪表", CheckDate: &at}); err != nil {
		t.Fatalf("写行(无到期)失败: %v", err)
	}
	if err := writeCalibRow(sh, &Calib{Name: "x", NextDue: &at}); err != nil {
		t.Fatalf("写行(有到期)失败: %v", err)
	}
}

func TestCreateExportUnavailableAndSuccessAndTooMany(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)

	job.SetDefault(nil)
	if w := doCalib(calibRouter(NewHandler(NewService(nil))), http.MethodPost, "/calibs/export-async", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("未启用应 503，实际 %d", w.Code)
	}

	db, mock := mockDB(t)
	job.Register(jobTypeCalibExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	w := doCalib(calibRouter(NewHandler(NewService(nil))), http.MethodPost, "/calibs/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"calib.export"`) {
		t.Fatalf("创建导出应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db2), Node: "test"}))
	if w := doCalib(calibRouter(NewHandler(NewService(nil))), http.MethodPost, "/calibs/export-async", ""); w.Code != http.StatusTooManyRequests {
		t.Fatalf("并发超限应 429，实际 %d", w.Code)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 补充：模块名契约、导出空结果、列表错误分支 ----

func TestModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "calib" {
		t.Fatalf("模块名应为 calib，实际 %q", got)
	}
}

func TestExportJobEmptyTotal(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{}`}, func(int, string) {}); err == nil {
		t.Fatal("结果存储不可用应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").WillReturnError(errors.New("boom"))
	e := calibRouter(NewHandler(NewService(db)))
	if w := doCalib(e, http.MethodGet, "/calibs", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("计数失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveCreateWriteError(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `calib`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 0, Form{Name: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
