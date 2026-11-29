package stock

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

// 本文件补齐 stock 尚未覆盖的真实逻辑：库存台账读写/筛选/储存年限 handler、
// 损溢单核算的落库与列表（含 spec 口径）、异步导出参数与错误分支、路由注册。用 sqlmock + httptest。

func initIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func stockCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "warehouse", "grain_type", "quantity", "unit", "batch_no", "in_date"}
}

func stockRows() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(stockCols()).
		AddRow(int64(1), at, at, int64(1), "1号仓", "小麦", 100.0, "t", "B1", at)
}

func lossCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "warehouse", "position_code", "batch_no", "grain_type",
		"biz_date", "in_qty", "out_qty", "flat_qty", "in_moisture", "in_impurity", "flat_moisture", "flat_impurity",
		"out_moisture", "out_impurity", "natural_loss_rate", "water_impurity_loss", "water_impurity_gain",
		"storage_loss", "storage_loss_rate", "reasonable_loss", "excess_loss", "storage_surplus", "reasonable_surplus",
		"excess_surplus", "verdict", "reason", "status"}
}

func lossRows() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(lossCols()).
		AddRow(int64(1), at, at, int64(1), "1号仓", "P1", "B1", "小麦", at,
			1000.0, 900.0, 950.0, 14.0, 1.0, 12.5, 1.0, 12.0, 1.0, 0.2,
			10.0, 0.0, 50.0, 5.0, 40.0, 10.0, 0.0, 0.0, 0.0, "loss", "", "confirmed")
}

func stockRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/stocks", h.List)
	e.GET("/stocks/loss-surplus/spec", h.LossSurplusSpec)
	e.POST("/stocks/loss-surplus/preview", h.LossSurplusPreview)
	e.GET("/stocks/loss-surplus", h.ListLossSurplus)
	e.POST("/stocks/loss-surplus", h.CreateLossSurplus)
	e.DELETE("/stocks/loss-surplus/:id", h.DeleteLossSurplus)
	e.GET("/stocks/:id", h.Get)
	e.POST("/stocks", h.Create)
	e.PUT("/stocks/:id", h.Update)
	e.DELETE("/stocks/:id", h.Delete)
	e.DELETE("/stocks", h.DeleteBatch)
	e.GET("/stocks/:id/lifecycle", h.Lifecycle)
	e.POST("/stocks/export-async", h.CreateExport)
	return e
}

func doStock(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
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

func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// ---- Service：台账读写 ----

func TestServiceListKeywordAndFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("warehouse LIKE ? OR grain_type LIKE ? OR unit LIKE ? OR batch_no LIKE ?")).
		WithArgs("%1号%", "%1号%", "%1号%", "%1号%", "小麦").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())

	list, total, err := NewService(db).List(ctxWithTenant(), ListQuery{
		Keyword: " 1号 ", Filters: map[string]any{"grain_type": "小麦"}, Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Warehouse != "1号仓" {
		t.Fatalf("列表结果不符: total=%d %+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceGetAndDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	svc := NewService(db)
	if _, err := svc.Get(ctxWithTenant(), 7); err == nil {
		t.Fatal("不存在应报错")
	}
	v, err := svc.Get(ctxWithTenant(), 1)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v.ID != 1 || v.GrainType != "小麦" {
		t.Fatalf("详情不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectBegin()
	mock2.ExpectExec("DELETE FROM `stock`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock2.ExpectCommit()
	if err := NewService(db2).Delete(ctxWithTenant(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveCreate(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `stock`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(ctxWithTenant(), 0, Form{Warehouse: " 1号仓 ", GrainType: "小麦", Quantity: 100, Unit: "t", InDate: ptr("2026-01-02")})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v.ID == 0 || v.Warehouse != "1号仓" || v.InDate == nil {
		t.Fatalf("新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveInvalidInDate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	if _, err := NewService(db).Save(ctxWithTenant(), 1, Form{Warehouse: "x", InDate: ptr("bad")}); err == nil {
		t.Fatal("非法 inDate 应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：台账 ----

func TestHandlerListAndGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	mock.ExpectQuery("FROM `stock`").WillReturnError(gorm.ErrRecordNotFound)
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodGet, "/stocks?page=1&pageSize=10", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodGet, "/stocks/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodGet, "/stocks/9", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateUpdateDelete(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `stock`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery("FROM `stock`").WillReturnRows(stockRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `stock`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `stock`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `stock`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodPost, "/stocks", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodPost, "/stocks", `{"grainType":"小麦"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 warehouse 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodPost, "/stocks", `{"warehouse":"1号仓","grainType":"小麦","quantity":100,"unit":"t"}`); w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodPut, "/stocks/abc", `{"warehouse":"1号仓"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodPut, "/stocks/5", `{"warehouse":"2号仓","grainType":"小麦","quantity":200}`); w.Code != http.StatusOK {
		t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodDelete, "/stocks/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodDelete, "/stocks/5", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodDelete, "/stocks", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodDelete, "/stocks?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerLifecycle(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"id", "in_date"}).AddRow(int64(1), nil))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"id", "in_date"}).AddRow(int64(1), time.Now().AddDate(-5, 0, 0)))
	mock.ExpectQuery("FROM `stock`").WillReturnError(gorm.ErrRecordNotFound)
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodGet, "/stocks/x/lifecycle", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodGet, "/stocks/1/lifecycle", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"overdue":false`) {
		t.Fatalf("无入库日期应未超期: %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodGet, "/stocks/1/lifecycle", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"overdue":true`) {
		t.Fatalf("入库 5 年应超期: %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodGet, "/stocks/9/lifecycle", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 损溢单：spec / preview / 落库 / 列表 / 删除 ----

func TestLossSurplusSpec(t *testing.T) {
	spec := lossSurplusSpec()
	if spec.Source == "" || len(spec.Formula) != 8 || len(spec.RateBands) != 4 {
		t.Fatalf("口径内容不符: source=%q formula=%d bands=%d", spec.Source, len(spec.Formula), len(spec.RateBands))
	}
	if spec.SignConvention == "" || spec.OilExcluded == "" || spec.Disclaimer == "" {
		t.Fatalf("口径说明不应为空: %+v", spec)
	}
	db, _ := mockDB(t)
	if got := NewService(db).LossSurplusSpec(ctxWithTenant()); got.Source != spec.Source {
		t.Fatalf("Spec 服务口径不符: %+v", got)
	}
}

func TestHandlerLossSurplusSpecAndPreview(t *testing.T) {
	db, _ := mockDB(t)
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodGet, "/stocks/loss-surplus/spec", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"source"`) {
		t.Fatalf("spec 应 200: %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodPost, "/stocks/loss-surplus/preview", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	body := `{"inQty":1000000,"inMoisture":14,"inImpurity":1.5,"flatMoisture":12.5,"flatImpurity":1,"outMoisture":11.5,"outImpurity":1,"outQty":970000,"naturalLossRate":0.2}`
	if w := doStock(e, http.MethodPost, "/stocks/loss-surplus/preview", body); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"verdict"`) {
		t.Fatalf("试算应 200: %d %s", w.Code, w.Body.String())
	}
}

func TestHandlerLossSurplusCreateListDelete(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `stock_loss_surplus`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery("FROM `stock_loss_surplus`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `stock_loss_surplus`").WillReturnRows(lossRows())
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `stock_loss_surplus`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := stockRouter(NewHandler(NewService(db)))

	if w := doStock(e, http.MethodPost, "/stocks/loss-surplus", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodPost, "/stocks/loss-surplus", `{"warehouse":"1号仓","bizDate":"bad"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 bizDate 应 400，实际 %d", w.Code)
	}
	body := `{"warehouse":"1号仓","grainType":"小麦","bizDate":"2026-03-01","inQty":1000000,"inMoisture":14,"inImpurity":1.5,"flatMoisture":12.5,"flatImpurity":1,"outMoisture":11.5,"outImpurity":1,"outQty":970000,"naturalLossRate":0.2}`
	if w := doStock(e, http.MethodPost, "/stocks/loss-surplus", body); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"confirmed"`) {
		t.Fatalf("生成损溢单应 200: %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodGet, "/stocks/loss-surplus?keyword=1号", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("损溢单列表应 200: %d %s", w.Code, w.Body.String())
	}
	if w := doStock(e, http.MethodDelete, "/stocks/loss-surplus/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doStock(e, http.MethodDelete, "/stocks/loss-surplus/1", ""); w.Code != http.StatusOK {
		t.Fatalf("删除损溢单应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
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

func TestWriteStockRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("库存台账", excel.SheetOptions{Header: stockExportHeader})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := writeStockRow(sh, &Stock{Warehouse: "1号仓", GrainType: "小麦", Quantity: 100, Unit: "t", InDate: &at}); err != nil {
		t.Fatalf("写行(有日期)失败: %v", err)
	}
	if err := writeStockRow(sh, &Stock{Warehouse: "1号仓"}); err != nil {
		t.Fatalf("写行(无日期)失败: %v", err)
	}
}

func TestExportJobErrors(t *testing.T) {
	if _, err := NewService(nil).ExportJob(context.Background(), &job.Job{Params: "not-json"}, func(int, string) {}); err == nil {
		t.Fatal("非法任务参数应报错")
	}
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":"k"}`}, func(int, string) {}); err == nil {
		t.Fatal("计数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCreateExportUnavailableAndSuccessAndTooMany(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)

	job.SetDefault(nil)
	if w := doStock(stockRouter(NewHandler(NewService(nil))), http.MethodPost, "/stocks/export-async", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("未启用应 503，实际 %d", w.Code)
	}

	db, mock := mockDB(t)
	job.Register(jobTypeStockExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))
	w := doStock(stockRouter(NewHandler(NewService(nil))), http.MethodPost, "/stocks/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"stock.export"`) {
		t.Fatalf("创建导出应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db2), Node: "test"}))
	if w := doStock(stockRouter(NewHandler(NewService(nil))), http.MethodPost, "/stocks/export-async", ""); w.Code != http.StatusTooManyRequests {
		t.Fatalf("并发超限应 429，实际 %d", w.Code)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 补充：模块名契约、导出空结果、损溢纯函数边界、列表错误分支 ----

func TestModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "stock" {
		t.Fatalf("模块名应为 stock，实际 %q", got)
	}
}

func TestWaterImpurityDeltaAndStandardQtyEdge(t *testing.T) {
	if got := waterImpurityDelta(1000, 12, 100); got != 0 {
		t.Fatalf("后续水杂为 100%% 时分母为 0 应返回 0，实际 %v", got)
	}
	if got := StandardQty(1000, 13, 100); got != 0 {
		t.Fatalf("标准水杂为 100%% 时分母为 0 应返回 0，实际 %v", got)
	}
}

func TestExportJobEmptyTotal(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{}`}, func(int, string) {}); err == nil {
		t.Fatal("结果存储不可用应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnError(errors.New("boom"))
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodGet, "/stocks", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("计数失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerListLossSurplusError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock_loss_surplus`").WillReturnError(errors.New("boom"))
	e := stockRouter(NewHandler(NewService(db)))
	if w := doStock(e, http.MethodGet, "/stocks/loss-surplus", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("损溢单计数失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveCreateWriteError(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `stock`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 0, Form{Warehouse: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
