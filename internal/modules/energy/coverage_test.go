package energy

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
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/job"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/excel"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐能耗模块尚未覆盖的真实逻辑：DB 读写（列表筛选 / 详情 / 保存 / 删除）、
// summary 聚合取数、异步导出的参数解析与错误分支、HTTP 层入参校验。
// 一律用 go-sqlmock + httptest，不连真实库、不依赖时间。

func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("打开 gorm 失败: %v", err)
	}
	return db, mock
}

func strPtr(s string) *string { return &s }

func initIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func energyCols() []string {
	return []string{"id", "created_at", "updated_at", "tenant_id", "warehouse", "meter", "kind", "value", "unit", "period_start", "period_end", "cost", "remark"}
}

func energyRows() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(energyCols()).
		AddRow(int64(1), at, at, int64(1), "1号仓", "M1", "electricity", 1200.0, "kW·h", at, nil, nil, "")
}

func energyRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/energies", h.List)
	e.GET("/energies/summary", h.Summary)
	e.GET("/energies/:id", h.Get)
	e.POST("/energies", h.Create)
	e.PUT("/energies/:id", h.Update)
	e.DELETE("/energies/:id", h.Delete)
	e.DELETE("/energies", h.DeleteBatch)
	e.POST("/energies/export-async", h.CreateExport)
	return e
}

func doEnergy(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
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

// ---- util.go ----

func TestParseTimeAndOptString(t *testing.T) {
	if got, err := parseTime(nil); err != nil || got != nil {
		t.Fatalf("nil 应返回 nil,nil 实际 %v %v", got, err)
	}
	if _, err := parseTime(strPtr("2026/10/18")); err == nil {
		t.Fatal("非法格式应报错")
	}
	if got, err := parseTime(strPtr(" 2026-10-18 ")); err != nil || got == nil || got.Day() != 18 {
		t.Fatalf("合法日期应解析成功: %v %v", got, err)
	}
	if optString("   ") != nil {
		t.Fatal("空白应返回 nil")
	}
	if v := optString(" x "); v == nil || *v != " x " {
		t.Fatal("非空应原样返回指针")
	}
	if likeArg("a%b_c") != `%a\%b\_c%` {
		t.Fatalf("likeArg 转义不符: %q", likeArg("a%b_c"))
	}
}

// ---- Service：apply 校验 ----

func TestFormApplyValidation(t *testing.T) {
	var m Energy
	if err := (Form{Kind: "sunlight"}).apply(&m); err == nil {
		t.Fatal("未知类型应报错")
	}
	if err := (Form{Kind: KindElectricity, PeriodStart: strPtr("bad")}).apply(&m); err == nil {
		t.Fatal("非法 periodStart 应报错")
	}
	if err := (Form{Kind: KindElectricity, PeriodEnd: strPtr("bad")}).apply(&m); err == nil {
		t.Fatal("非法 periodEnd 应报错")
	}
	if err := (Form{Kind: KindElectricity, PeriodStart: strPtr("2026-02-01"), PeriodEnd: strPtr("2026-01-01")}).apply(&m); err == nil {
		t.Fatal("结束早于开始应报错")
	}
	f := Form{Warehouse: "  1号仓 ", Meter: " M1 ", Kind: "  ELECTRICITY ", Value: 100, Unit: " ", Remark: " 备注 "}
	if err := f.apply(&m); err != nil {
		t.Fatalf("合法表单不应报错: %v", err)
	}
	if m.Warehouse != "1号仓" || m.Meter != "M1" || m.Kind != KindElectricity || m.Remark != "备注" {
		t.Fatalf("字段应被 trim/归一: %+v", m)
	}
	if m.Unit != UnitKWh {
		t.Fatalf("空单位应取归一单位 %s，实际 %s", UnitKWh, m.Unit)
	}
}

// ---- Service：List 无筛选 ----

func TestServiceListNoFilter(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())

	list, total, err := NewService(db).List(ctxWithTenant(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 2 || len(list) != 1 {
		t.Fatalf("total=%d len=%d", total, len(list))
	}
	if list[0].Warehouse != "1号仓" || list[0].Kind != KindElectricity || list[0].Value != 1200 {
		t.Fatalf("行映射不符: %+v", list[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：List 关键字 + 类型 + 仓房 + 日期范围 ----

func TestServiceListWithFilters(t *testing.T) {
	db, mock := mockDB(t)
	from := time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("warehouse LIKE ? OR meter LIKE ? OR remark LIKE ?")).
		WithArgs("%1号%", "%1号%", "%1号%", KindElectricity, "1号仓", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())

	list, total, err := NewService(db).List(ctxWithTenant(), ListQuery{
		Keyword: " 1号 ", Kind: " ELECTRICITY ", Warehouse: " 1号仓 ", From: &from, To: &to, Page: 2, PageSize: 5,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("total=%d len=%d", total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Get ----

func TestServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Get(ctxWithTenant(), 7); err == nil {
		t.Fatal("不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceGetOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	v, err := NewService(db).Get(ctxWithTenant(), 1)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v.ID != 1 || v.Warehouse != "1号仓" {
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
	mock.ExpectExec("INSERT INTO `biz_energy`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(ctxWithTenant(), 0, Form{Warehouse: "1号仓", Kind: KindElectricity, Value: 100, PeriodStart: strPtr("2026-01-01")})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v.ID == 0 || v.Unit != UnitKWh || v.Kind != KindElectricity {
		t.Fatalf("新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `biz_energy`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(ctxWithTenant(), 1, Form{Warehouse: "2号仓", Kind: KindGas, Value: 9, Unit: "m³"})
	if err != nil {
		t.Fatalf("Save 修改出错: %v", err)
	}
	if v.Warehouse != "2号仓" || v.Kind != KindGas || v.Value != 9 {
		t.Fatalf("修改未写入新值: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Save(ctxWithTenant(), 9, Form{Warehouse: "x", Kind: KindElectricity}); err == nil {
		t.Fatal("修改不存在的记录应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `biz_energy`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(ctxWithTenant(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service：Summary 取数与单位储粮能耗 ----

func TestServiceSummaryEmpty(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows(energyCols()))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"q"}).AddRow(0.0))

	s, err := NewService(db).Summary(ctxWithTenant(), SummaryQuery{})
	if err != nil {
		t.Fatalf("Summary 出错: %v", err)
	}
	if len(s.Totals) != 0 || len(s.ByWarehouse) != 0 || s.CO2eTotal != 0 || s.EnergyPerStock != 0 {
		t.Fatalf("空数据应全空: %+v", s)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSummaryAggregatesAndPerStock(t *testing.T) {
	db, mock := mockDB(t)
	at := func(m time.Month) time.Time { return time.Date(2026, m, 3, 0, 0, 0, 0, time.UTC) }
	rows := sqlmock.NewRows(energyCols()).
		AddRow(int64(1), at(1), at(1), int64(1), "1号仓", "M1", "electricity", 1000.0, "kW·h", at(1), nil, nil, "").
		AddRow(int64(2), at(2), at(2), int64(1), "1号仓", "M2", "electricity", 1400.0, "kW·h", at(2), nil, floatPtr(800), "")
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(rows)
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"q"}).AddRow(12000.0))

	s, err := NewService(db).Summary(ctxWithTenant(), SummaryQuery{Warehouse: "1号仓"})
	if err != nil {
		t.Fatalf("Summary 出错: %v", err)
	}
	if len(s.Totals) != 1 || s.Totals[0].Kind != KindElectricity || !near(s.Totals[0].Value, 2400) {
		t.Fatalf("按类型汇总不符: %+v", s.Totals)
	}
	if s.StockAmount != 12000 || !near(s.EnergyPerStock, 0.2) {
		t.Fatalf("单位储粮能耗不符: stock=%v perStock=%v", s.StockAmount, s.EnergyPerStock)
	}
	if len(s.Trend) != 2 {
		t.Fatalf("趋势应补齐两月: %+v", s.Trend)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSummaryStockUnavailable(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows(energyCols()).
		AddRow(int64(1), time.Now(), time.Now(), int64(1), "1号仓", "M1", "electricity", 500.0, "kW·h", time.Now(), nil, nil, ""))
	mock.ExpectQuery("FROM `stock`").WillReturnError(errors.New("table not found"))

	s, err := NewService(db).Summary(ctxWithTenant(), SummaryQuery{})
	if err != nil {
		t.Fatalf("取库存失败应降级而不报错: %v", err)
	}
	if s.StockAmount != 0 || s.EnergyPerStock != 0 {
		t.Fatalf("库存不可用时应按 0 处理: %+v", s)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func floatPtr(v float64) *float64 { return &v }

// ---- HTTP 层 ----

func TestHandlerListBadDates(t *testing.T) {
	db, _ := mockDB(t)
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodGet, "/energies?from=bad", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 from 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodGet, "/energies?to=bad", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 to 应 400，实际 %d", w.Code)
	}
}

func TestHandlerListOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	e := energyRouter(NewHandler(NewService(db)))
	w := doEnergy(e, http.MethodGet, "/energies?page=1&pageSize=10&kind=electricity", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerGetBadAndNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(gorm.ErrRecordNotFound)
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodGet, "/energies/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodGet, "/energies/0", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("id=0 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodGet, "/energies/7", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerCreateValidation(t *testing.T) {
	db, _ := mockDB(t)
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodPost, "/energies", "{not json"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodPost, "/energies", `{"kind":"electricity"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 warehouse 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodPost, "/energies", `{"warehouse":"1号仓","kind":"sunlight"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("未知类型应 400，实际 %d", w.Code)
	}
}

func TestHandlerCreateOK(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `biz_energy`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	e := energyRouter(NewHandler(NewService(db)))
	w := doEnergy(e, http.MethodPost, "/energies", `{"warehouse":"1号仓","kind":"electricity","value":100}`)
	if w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerUpdateBadIDAndBadPeriod(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(energyRows())
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodPut, "/energies/abc", `{"warehouse":"1号仓","kind":"electricity"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	w := doEnergy(e, http.MethodPut, "/energies/5", `{"warehouse":"1号仓","kind":"electricity","periodStart":"2026-02-01","periodEnd":"2026-01-01"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("结束早于开始应 400，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBadIDAndOK(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `biz_energy`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodDelete, "/energies/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodDelete, "/energies/5", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerDeleteBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `biz_energy`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodDelete, "/energies", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodDelete, "/energies?ids=abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodDelete, "/energies?ids=1,%202", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerSummary(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows(energyCols()))
	mock.ExpectQuery("FROM `stock`").WillReturnRows(sqlmock.NewRows([]string{"q"}).AddRow(0.0))
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodGet, "/energies/summary?from=bad", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 from 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodGet, "/energies/summary?to=bad", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 to 应 400，实际 %d", w.Code)
	}
	if w := doEnergy(e, http.MethodGet, "/energies/summary?from=2026-01-01&to=2026-03-01&warehouse=1号仓", ""); w.Code != http.StatusOK {
		t.Fatalf("汇总应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 异步导出 ----

func TestExportParamsFrom(t *testing.T) {
	get := func(target string) exportParams {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, target, nil)
		return exportParamsFrom(c)
	}
	p := get("/x?keyword=%20k%20&kind=electricity&warehouse=1号仓&from=2026-01-01&to=2026-03-01")
	if p.Keyword != "k" || p.Kind != "electricity" || p.Warehouse != "1号仓" || p.From != "2026-01-01" || p.To != "2026-03-01" {
		t.Fatalf("查询参数解析不符: %+v", p)
	}
	post := func(body string) exportParams {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		return exportParamsFrom(c)
	}
	p = post(`{"keyword":"body-kw","kind":"gas"}`)
	if p.Keyword != "body-kw" || p.Kind != "gas" {
		t.Fatalf("POST 体解析不符: %+v", p)
	}
	if p := post("not-json"); p.Keyword != "" {
		t.Fatalf("非法体应留空: %+v", p)
	}
}

func TestExportJobErrors(t *testing.T) {
	if _, err := NewService(nil).ExportJob(context.Background(), &job.Job{Params: "not-json"}, func(int, string) {}); err == nil {
		t.Fatal("非法任务参数应报错")
	}
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{"keyword":"k"}`}, func(int, string) {}); err == nil {
		t.Fatal("计数失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestWriteEnergyRow(t *testing.T) {
	sh, err := excel.NewWriter(io.Discard).NewSheet("能耗", excel.SheetOptions{Header: energyExportHeader})
	if err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := writeEnergyRow(sh, &Energy{Warehouse: "1号仓", Kind: KindElectricity, Value: 10, Unit: "kW·h", PeriodStart: &at}); err != nil {
		t.Fatalf("写行(无费用)失败: %v", err)
	}
	cost := 12.5
	if err := writeEnergyRow(sh, &Energy{Warehouse: "1号仓", Kind: KindGas, Value: 5, Cost: &cost}); err != nil {
		t.Fatalf("写行(有费用)失败: %v", err)
	}
}

func TestCreateExportUnavailable(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	job.SetDefault(nil)
	e := energyRouter(NewHandler(NewService(nil)))
	if w := doEnergy(e, http.MethodPost, "/energies/export-async", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("导出中心未启用应 503，实际 %d %s", w.Code, w.Body.String())
	}
}

func TestCreateExportSuccess(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	db, mock := mockDB(t)
	job.Register(jobTypeEnergyExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_job`")).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))

	e := energyRouter(NewHandler(NewService(nil)))
	w := doEnergy(e, http.MethodPost, "/energies/export-async?keyword=k", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"energy.export"`) {
		t.Fatalf("创建导出应 200: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCreateExportTooMany(t *testing.T) {
	old := job.Default()
	defer job.SetDefault(old)
	db, mock := mockDB(t)
	job.Register(jobTypeEnergyExport, NewService(nil).ExportJob)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `sys_job`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(3))
	job.SetDefault(job.New(job.Options{Store: job.NewGormStore(db), Node: "test"}))

	e := energyRouter(NewHandler(NewService(nil)))
	if w := doEnergy(e, http.MethodPost, "/energies/export-async", ""); w.Code != http.StatusTooManyRequests {
		t.Fatalf("并发超限应 429，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 补充：模块名契约、聚合归月、表外类型、导出空结果、列表错误分支 ----

func TestModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "energy" {
		t.Fatalf("模块名应为 energy，实际 %q", got)
	}
}

func TestRowToAggAndPeriodOf(t *testing.T) {
	t1 := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)
	cost := 12.0
	m := &Energy{Kind: KindElectricity, Value: 1.5, Unit: "MWh", PeriodEnd: &t1, Cost: &cost}
	m.CreatedAt = t2
	row := rowToAgg(m)
	if !row.Period.Equal(t1) {
		t.Fatalf("无开始日期时应取结束日期，实际 %v", row.Period)
	}
	if row.Kind != KindElectricity || !near(row.Value, 1500) || !near(row.Cost, 12) {
		t.Fatalf("聚合行换算不符: %+v", row)
	}
	noPeriod := &Energy{Kind: KindGas, Value: 1, Unit: "m³"}
	noPeriod.CreatedAt = t2
	if !rowToAgg(noPeriod).Period.Equal(t2) {
		t.Fatal("无起止日期时应回退创建时间")
	}
	withStart := &Energy{Kind: KindGas, Value: 1, Unit: "m³", PeriodStart: &t1}
	withStart.CreatedAt = t2
	if !rowToAgg(withStart).Period.Equal(t1) {
		t.Fatal("有开始日期时应优先取开始日期")
	}
	if rowToAgg(&Energy{Kind: KindGas, Value: 1}).Cost != 0 {
		t.Fatal("费用为空应按 0 计")
	}
}

func TestNextMonthInvalid(t *testing.T) {
	if nextMonth("2026-01") != "2026-02" {
		t.Fatalf("下月应为 2026-02，实际 %q", nextMonth("2026-01"))
	}
	if nextMonth("bad") != "" {
		t.Fatalf("非法月份应返回空串，实际 %q", nextMonth("bad"))
	}
}

func TestSummarizeUnknownKind(t *testing.T) {
	rows := []aggRow{{Warehouse: "x", Kind: "weird", Value: 5, Period: date(2026, 1, 1)}}
	totals, _, _, _ := summarize(rows)
	if len(totals) != 1 || totals[0].Kind != "weird" {
		t.Fatalf("表外类型也应输出，避免静默丢数: %+v", totals)
	}
}

func TestExportJobEmptyTotal(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(0))
	if _, err := NewService(db).ExportJob(context.Background(), &job.Job{Params: `{}`}, func(int, string) {}); err == nil {
		t.Fatal("结果存储不可用应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `biz_energy`").WillReturnError(errors.New("boom"))
	e := energyRouter(NewHandler(NewService(db)))
	if w := doEnergy(e, http.MethodGet, "/energies", ""); w.Code != http.StatusInternalServerError {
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
	mock.ExpectExec("INSERT INTO `biz_energy`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 0, Form{Warehouse: "x", Kind: KindElectricity}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
