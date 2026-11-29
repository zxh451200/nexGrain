package base

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/job"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 base 未覆盖的真实逻辑：HTTP 层各分支（handler）、异步导出的参数解析与错误分支、
// 路由注册门禁与菜单种子。用 sqlmock + httptest（不连真实数据库）。

func coverInitIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

// baseRouter 组装与 module.Register 一致的业务路由（不带鉴权中间件，便于直接测 handler）。
func baseRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/bases", h.List)
	e.GET("/bases/codes/spec", h.CodeSpec)
	e.GET("/bases/codes/preview", h.CodePreview)
	e.GET("/bases/:id", h.Get)
	e.POST("/bases", h.Create)
	e.PUT("/bases/:id", h.Update)
	e.DELETE("/bases/:id", h.Delete)
	e.DELETE("/bases", h.DeleteBatch)
	e.POST("/bases/:id/status", h.SetStatus)
	e.POST("/bases/export-async", h.CreateExport)
	return e
}

func doBaseReq(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	req = req.WithContext(tenant.With(req.Context(), 1))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// ---- 路由注册门禁：静态段 /bases/codes/* 与 /bases/:id 不得冲突 ----

func TestCoverRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := gin.New().Group("/api/v1")
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("Register 触发 panic（疑似路由冲突）: %v", rec)
		}
	}()
	module{}.Register(g, &core.Deps{})
}

func TestCoverMeta(t *testing.T) {
	if (module{}).Name() != "base" {
		t.Fatal("模块名应为 base")
	}
	if (Base{}).TableName() != "base" {
		t.Fatal("表名应为 base")
	}
}

// ---- Handler：List ----

func TestCoverHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `base`").WillReturnRows(baseRows())
	e := baseRouter(NewHandler(NewService(db)))
	w := doBaseReq(e, http.MethodGet, "/bases?keyword=一号&page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerListError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnError(errors.New("boom"))
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodGet, "/bases", ""); w.Code == http.StatusOK {
		t.Fatalf("查询出错不应 200: %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：Get ----

func TestCoverHandlerGetBadAndNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnError(gorm.ErrRecordNotFound)
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodGet, "/bases/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodGet, "/bases/0", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodGet, "/bases/7", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：Create / Update ----

func TestCoverHandlerCreateValidationAndOK(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `base`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodPost, "/bases", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodPost, "/bases", `{"zone":"A"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 name 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodPost, "/bases", `{"name":"一号库"}`); w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerUpdateBindError(t *testing.T) {
	db, _ := mockDB(t)
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodPut, "/bases/5", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodPut, "/bases/abc", `{"name":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverHandlerUpdateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `base` SET").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodPut, "/bases/5", `{"name":"改名","status":"enabled"}`); w.Code != http.StatusOK {
		t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：Delete / DeleteBatch ----

func TestCoverHandlerDeleteAndBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `base` WHERE id IN").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodDelete, "/bases/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodDelete, "/bases/5", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchBad(t *testing.T) {
	db, _ := mockDB(t)
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodDelete, "/bases?ids=", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodDelete, "/bases?ids=1,abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverHandlerDeleteBatchOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `base` WHERE id IN").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodDelete, "/bases?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：SetStatus ----

func TestCoverHandlerSetStatus(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `base`").WillReturnRows(baseRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `base` SET").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodPost, "/bases/abc/status", `{"status":"enabled"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodPost, "/bases/5/status", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 status 应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodPost, "/bases/5/status", `{"status":"weird"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法状态应 400，实际 %d", w.Code)
	}
	if w := doBaseReq(e, http.MethodPost, "/bases/5/status", `{"status":"enabled"}`); w.Code != http.StatusOK {
		t.Fatalf("置状态应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 异步导出：exportKeyword / writeBaseRow / ExportJob / CreateExport ----

func TestCoverExportKeyword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	get := func(path string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, path, nil)
		return exportKeyword(c)
	}
	if got := get("/x?keyword=%20abc%20"); got != "abc" {
		t.Fatalf("GET 关键字 = %q", got)
	}
	if got := get("/x"); got != "" {
		t.Fatalf("无关键字 = %q", got)
	}
	post := func(body string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		return exportKeyword(c)
	}
	if got := post(`{"keyword":"xyz"}`); got != "xyz" {
		t.Fatalf("POST 关键字 = %q", got)
	}
	if got := post("not-json"); got != "" {
		t.Fatalf("非法体 = %q", got)
	}
}

func TestCoverWriteBaseRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("库房档案", excel.SheetOptions{})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	if err := writeBaseRow(sh, &Base{Name: "一号库", Zone: "A区", GrainType: "小麦", Capacity: 1000, Status: "enabled"}); err != nil {
		t.Fatalf("写行失败: %v", err)
	}
}

func TestCoverExportJobBadParams(t *testing.T) {
	if _, err := NewService(nil).ExportJob(context.Background(), &job.Job{Params: "not-json"}, func(int, string) {}); err == nil {
		t.Fatal("非法参数应报错")
	}
}

func TestCoverCreateExportUnavailable(t *testing.T) {
	job.SetDefault(nil)
	db, _ := mockDB(t)
	e := baseRouter(NewHandler(NewService(db)))
	if w := doBaseReq(e, http.MethodPost, "/bases/export-async", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("导出中心未启用应 503，实际 %d (%s)", w.Code, w.Body.String())
	}
}

func TestCoverCreateExportSuccess(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeBaseExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	e := baseRouter(NewHandler(NewService(db)))
	w := doBaseReq(e, http.MethodPost, "/bases/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"base.export"`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportTooMany(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeBaseExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	e := baseRouter(NewHandler(NewService(db)))
	w := doBaseReq(e, http.MethodPost, "/bases/export-async", "")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("并发超限应 429，实际 %d (%s)", w.Code, w.Body.String())
	}
}

// ---- 菜单种子 ----

func TestCoverSeedIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	rows := sqlmock.NewRows([]string{"id", "code"}).
		AddRow(int64(1), "base:list").
		AddRow(int64(2), "base:edit").
		AddRow(int64(3), "base:delete")
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(rows)
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 失败: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSeedInsertsMissing(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "base:list"))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(3, 1))
	mock.ExpectCommit()
	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverSeedError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
	if err := (module{}).SeedOnStartup(db); err == nil {
		t.Fatal("期望报错")
	}
}
