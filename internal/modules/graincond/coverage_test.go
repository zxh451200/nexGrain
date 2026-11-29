package graincond

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 graincond 尚未覆盖的真实逻辑：台账 CRUD/筛选、采集落库(ingest) 的成功与
// 采集器不可用分支、数据质量 spec 与只读体检。全部用 sqlmock + httptest，不依赖真实库/网络。

func gcPtr(s string) *string { return &s }

func initIDGen(t *testing.T) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatalf("idgen.Init: %v", err)
	}
}

func graincondRows() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows(graincondCols()).
		AddRow(int64(1), int64(1), "1号仓-温度", "1号仓", "temperature", 22.5, "℃", at, at, at)
}

func graincondRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/grainconds", h.List)
	e.GET("/grainconds/collectors", h.Collectors)
	e.GET("/grainconds/series", h.Series)
	e.GET("/grainconds/quality/spec", h.QualitySpec)
	e.POST("/grainconds/quality", h.Quality)
	e.GET("/grainconds/:id", h.Get)
	e.POST("/grainconds", h.Create)
	e.PUT("/grainconds/:id", h.Update)
	e.DELETE("/grainconds/:id", h.Delete)
	e.DELETE("/grainconds", h.DeleteBatch)
	e.POST("/grainconds/ingest", h.Ingest)
	return e
}

func doGraincond(e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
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

// ---- Service：台账读写 ----

func TestServiceListKeywordAndFilters(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("name LIKE ? OR warehouse LIKE ? OR metric LIKE ? OR unit LIKE ?")).
		WithArgs("%温度%", "%温度%", "%温度%", "%温度%", "temperature").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())

	list, total, err := NewService(db).List(ctxWithTenant(), ListQuery{
		Keyword: " 温度 ", Filters: map[string]any{"metric": "temperature"}, Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Metric != "temperature" {
		t.Fatalf("列表结果不符: total=%d %+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceGetAndDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())
	svc := NewService(db)
	if _, err := svc.Get(ctxWithTenant(), 7); err == nil {
		t.Fatal("不存在应报错")
	}
	v, err := svc.Get(ctxWithTenant(), 1)
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v.ID != 1 || v.Value != 22.5 {
		t.Fatalf("详情不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectBegin()
	mock2.ExpectExec("DELETE FROM `graincond`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock2.ExpectCommit()
	if err := NewService(db2).Delete(ctxWithTenant(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveCreateUpdateAndInvalid(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `graincond`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `graincond`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	svc := NewService(db)

	v, err := svc.Save(ctxWithTenant(), 0, Form{Name: " 1号仓-温度 ", Warehouse: "1号仓", Metric: "temperature", Value: 22.5, CollectedAt: gcPtr("2026-01-02 03:04:05")})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v.ID == 0 || v.Name != "1号仓-温度" || v.CollectedAt == nil {
		t.Fatalf("新增结果不符: %+v", v)
	}
	if _, err := svc.Save(ctxWithTenant(), 1, Form{Name: "改名", Value: 30}); err != nil {
		t.Fatalf("Save 修改出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())
	if _, err := NewService(db2).Save(ctxWithTenant(), 1, Form{Name: "x", CollectedAt: gcPtr("bad")}); err == nil {
		t.Fatal("非法 collectedAt 应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- HTTP：台账 CRUD ----

func TestHandlerCrud(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())
	mock.ExpectQuery("FROM `graincond`").WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `graincond`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `graincond`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `graincond`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `graincond`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	e := graincondRouter(NewHandler(NewService(db)))

	if w := doGraincond(e, http.MethodGet, "/grainconds?page=1&pageSize=10", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("列表应 200: %d %s", w.Code, w.Body.String())
	}
	if w := doGraincond(e, http.MethodGet, "/grainconds/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodGet, "/grainconds/9", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodPost, "/grainconds", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodPost, "/grainconds", `{"warehouse":"1号仓"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 name 应 400，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodPost, "/grainconds", `{"name":"1号仓-温度","warehouse":"1号仓","metric":"temperature","value":22.5}`); w.Code != http.StatusOK {
		t.Fatalf("新增应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doGraincond(e, http.MethodPut, "/grainconds/x", `{"name":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodPut, "/grainconds/5", `{"name":"改名"}`); w.Code != http.StatusOK {
		t.Fatalf("修改应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doGraincond(e, http.MethodDelete, "/grainconds/x", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodDelete, "/grainconds/5", ""); w.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w := doGraincond(e, http.MethodDelete, "/grainconds", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 应 400，实际 %d", w.Code)
	}
	if w := doGraincond(e, http.MethodDelete, "/grainconds?ids=1,2", ""); w.Code != http.StatusOK {
		t.Fatalf("批量删除应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 采集落库：模拟器成功 / 无测点 400 / 驱动未实现 500 ----

func TestHandlerIngestSimulator(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	for i := 0; i < 4; i++ {
		mock.ExpectExec("INSERT INTO `graincond`").WillReturnResult(sqlmock.NewResult(int64(i+1), 1))
	}
	mock.ExpectCommit()
	e := graincondRouter(NewHandler(NewService(db)))
	w := doGraincond(e, http.MethodPost, "/grainconds/ingest", "")
	if w.Code != http.StatusOK {
		t.Fatalf("模拟采集应 200，实际 %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Source    string `json:"source"`
			Collected int    `json:"collected"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	if body.Data.Source != "simulator" || body.Data.Collected != 4 {
		t.Fatalf("采集结果不符: %+v", body.Data)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerIngestNoPoints(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(sqlmock.NewRows(devicePointCols()))
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodPost, "/grainconds/ingest?collector=modbus", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("无可用测点应 400，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandlerIngestDriverUnavailable(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnRows(devicePointRows())
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodPost, "/grainconds/ingest?collector=modbus", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("占位驱动采集失败应 500，实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- 数据质量：spec + 只读体检 ----

func TestHandlerQualitySpecAndEvaluate(t *testing.T) {
	db, _ := mockDB(t)
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodGet, "/grainconds/quality/spec", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"codes"`) {
		t.Fatalf("spec 应 200: %d %s", w.Code, w.Body.String())
	}
	if w := doGraincond(e, http.MethodPost, "/grainconds/quality", "{bad"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", w.Code)
	}
	body := `{"points":[{"metric":"temperature","name":"1号仓-温度","value":25,"collectedAt":"2026-10-18T08:00:00Z"}]}`
	w := doGraincond(e, http.MethodPost, "/grainconds/quality", body)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"summary"`) {
		t.Fatalf("体检应 200: %d %s", w.Code, w.Body.String())
	}
}

// ---- 补充：模块名契约、util 纯函数、列表/采集器错误分支、采集落库失败 ----

func TestModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "graincond" {
		t.Fatalf("模块名应为 graincond，实际 %q", got)
	}
}

func TestJSONTextAndRawJSON(t *testing.T) {
	jsonCases := []struct {
		in   json.RawMessage
		want string
	}{
		{nil, "[]"}, {json.RawMessage(""), "[]"}, {json.RawMessage("null"), "[]"},
		{json.RawMessage("abc"), "[]"}, {json.RawMessage(`{"a":1}`), "[]"},
		{json.RawMessage(`[1,2]`), "[1,2]"}, {json.RawMessage("  [1]  "), "[1]"},
	}
	for _, c := range jsonCases {
		if got := jsonText(c.in); got != c.want {
			t.Errorf("jsonText(%s)=%q，期望 %q", c.in, got, c.want)
		}
	}
	rawCases := []struct{ in, want string }{
		{"", "[]"}, {"   ", "[]"}, {"abc", "[]"}, {"[1,2]", "[1,2]"}, {`{"a":1}`, `{"a":1}`},
	}
	for _, c := range rawCases {
		if got := string(rawJSON(c.in)); got != c.want {
			t.Errorf("rawJSON(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestHandlerListCountError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnError(errors.New("boom"))
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodGet, "/grainconds", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("计数失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCollectorsError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnError(errors.New("boom"))
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodGet, "/grainconds/collectors", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("点表读取失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestIngestLoadError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `device_point` WHERE enabled = ? ORDER BY device_code ASC")).
		WithArgs(true).WillReturnError(errors.New("boom"))
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodPost, "/grainconds/ingest?collector=modbus", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("测点装载失败应 500，实际 %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestIngestInsertFailure(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `graincond`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodPost, "/grainconds/ingest", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("落库失败应 500（整批回滚），实际 %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveCreateWriteError(t *testing.T) {
	initIDGen(t)
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `graincond`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 0, Form{Name: "x"}); err == nil {
		t.Fatal("写入失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
