package device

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

	"nextgrain--git/core/job"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 device 未覆盖的真实逻辑：台账 HTTP 层各分支、设备点表 handler 剩余分支、
// 异步导出与菜单种子。用 sqlmock + httptest（不连真实数据库）。点表核心逻辑见 points_test.go。

func coverInitIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

// deviceRouter 组装与 module.Register 一致的业务路由（不带鉴权中间件，便于直接测 handler）。
func deviceRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/devices", h.List)
	e.GET("/devices/points", h.ListPoints)
	e.GET("/devices/points/template", h.PointTemplate)
	e.GET("/devices/points/export", h.ExportPoints)
	e.POST("/devices/points/import", h.ImportPoints)
	e.DELETE("/devices/points", h.DeletePoints)
	e.GET("/devices/:id", h.Get)
	e.POST("/devices", h.Create)
	e.PUT("/devices/:id", h.Update)
	e.DELETE("/devices/:id", h.Delete)
	e.DELETE("/devices", h.DeleteBatch)
	e.POST("/devices/:id/status", h.SetStatus)
	e.POST("/devices/export-async", h.CreateExport)
	return e
}

func doDeviceReq(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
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

func TestCoverDeviceMeta(t *testing.T) {
	if (module{}).Name() != "device" {
		t.Fatal("模块名应为 device")
	}
	if (Device{}).TableName() != "device" {
		t.Fatal("表名应为 device")
	}
}

// ---- Handler：台账 List ----

func TestCoverHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	e := deviceRouter(NewHandler(NewService(db)))
	w := doDeviceReq(e, http.MethodGet, "/devices?keyword=测温&page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerListError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnError(errors.New("boom"))
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodGet, "/devices", ""); w.Code == http.StatusOK {
		t.Fatalf("查询出错不应 200: %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：台账 Get ----

func TestCoverHandlerGetBadAndNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnError(gorm.ErrRecordNotFound)
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodGet, "/devices/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodGet, "/devices/0", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodGet, "/devices/7", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：台账 Create / Update ----

func TestCoverHandlerCreateValidationAndOK(t *testing.T) {
	coverInitIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `device`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPost, "/devices", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodPost, "/devices", `{"kind":"sensor"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 name 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodPost, "/devices", `{"name":"测温仪-01"}`); w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerUpdateBindError(t *testing.T) {
	db, _ := mockDB(t)
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPut, "/devices/5", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodPut, "/devices/abc", `{"name":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverHandlerUpdateOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `device` SET").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPut, "/devices/5", `{"name":"改名","status":"offline"}`); w.Code != http.StatusOK {
		t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：台账 Delete / DeleteBatch ----

func TestCoverHandlerDeleteAndBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `device` WHERE id IN").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodDelete, "/devices/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodDelete, "/devices/5", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerDeleteBatchBad(t *testing.T) {
	db, _ := mockDB(t)
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodDelete, "/devices?ids=", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodDelete, "/devices?ids=1,abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
}

func TestCoverHandlerDeleteBatchOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `device` WHERE id IN").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodDelete, "/devices?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：台账 SetStatus ----

func TestCoverHandlerSetStatus(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device`").WillReturnRows(deviceRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `device` SET").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPost, "/devices/abc/status", `{"status":"online"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodPost, "/devices/5/status", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 status 应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodPost, "/devices/5/status", `{"status":"weird"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法状态应 400，实际 %d", w.Code)
	}
	if w := doDeviceReq(e, http.MethodPost, "/devices/5/status", `{"status":"online"}`); w.Code != http.StatusOK {
		t.Fatalf("置状态应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler：设备点表 ----

func TestCoverHandlerListPoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `device_point`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery("FROM `device_point`").WillReturnRows(pointRows())
	e := deviceRouter(NewHandler(NewService(db)))
	w := doDeviceReq(e, http.MethodGet, "/devices/points?keyword=TC&page=1&pageSize=10", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":2`) {
		t.Fatalf("点表列表应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerImportPointsJSON(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE device_code IN (?)")).
		WithArgs("TC-9").WillReturnRows(sqlmock.NewRows(pointColumns))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `device_point`")).WillReturnResult(sqlmock.NewResult(9, 1))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	w := doDeviceReq(e, http.MethodPost, "/devices/points/import", `{"points":[{"deviceCode":"TC-9","pointType":"temperature"}]}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"created":1`) {
		t.Fatalf("JSON 导入应 200 且 created:1，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverHandlerImportPointsEmpty(t *testing.T) {
	db, _ := mockDB(t)
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPost, "/devices/points/import", `{"points":[]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("空点表应 400，实际 %d", w.Code)
	}
}

func TestCoverHandlerDeletePointsOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `device_point` WHERE id IN")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodDelete, "/devices/points?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("删除点表应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 异步导出：exportKeyword / writeDeviceRow / ExportJob / CreateExport ----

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

func TestCoverWriteDeviceRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("设备台账", excel.SheetOptions{})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	if err := writeDeviceRow(sh, &Device{Name: "测温仪-01", Kind: "sensor", Model: "M-100", Protocol: "modbus", Location: "1 号仓", Status: "online"}); err != nil {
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
	e := deviceRouter(NewHandler(NewService(db)))
	if w := doDeviceReq(e, http.MethodPost, "/devices/export-async", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("导出中心未启用应 503，实际 %d (%s)", w.Code, w.Body.String())
	}
}

func TestCoverCreateExportSuccess(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeDeviceExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	e := deviceRouter(NewHandler(NewService(db)))
	w := doDeviceReq(e, http.MethodPost, "/devices/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"device.export"`) {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverCreateExportTooMany(t *testing.T) {
	db, mock := mockDB(t)
	job.Register(jobTypeDeviceExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db)}))
	defer job.SetDefault(nil)
	e := deviceRouter(NewHandler(NewService(db)))
	w := doDeviceReq(e, http.MethodPost, "/devices/export-async", "")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("并发超限应 429，实际 %d (%s)", w.Code, w.Body.String())
	}
}

// ---- 菜单种子 ----

func TestCoverSeedIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	rows := sqlmock.NewRows([]string{"id", "code"}).
		AddRow(int64(1), "device:list").
		AddRow(int64(2), "device:edit").
		AddRow(int64(3), "device:delete")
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
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "device:list"))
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
