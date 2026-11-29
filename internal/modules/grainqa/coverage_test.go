package grainqa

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

	"nextgrain--git/core"
	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/config"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 grainqa CRUD handler / service、module、seed、util 与纯函数的覆盖；
// 复用同包既有测试的 sqlmock + gin/httptest 风格（见 service_test.go / handler_test.go）。

func gqFallbackCfg() coreai.Config {
	return coreai.Config{Enabled: true, BaseURL: "http://127.0.0.1:1/v1", Model: "fallback", APIKey: "k"}
}

func gqTenant() context.Context { return tenant.With(context.Background(), 1) }

func gqRow() *sqlmock.Rows {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "title", "question", "answer", "source", "status"}).
		AddRow(int64(101), at, at, int64(1), "粮温异常", "为什么", "因为", "ai", "1")
}

func gqEngine(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	})
	e.GET("/grainqas", h.List)
	e.GET("/grainqas/:id", h.Get)
	e.POST("/grainqas", h.Create)
	e.PUT("/grainqas/:id", h.Update)
	e.DELETE("/grainqas/:id", h.Delete)
	e.DELETE("/grainqas", h.DeleteBatch)
	return e
}

func gqDo(t *testing.T, e *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// ---- util.go 纯函数 ----

func TestCoverGQParseTime(t *testing.T) {
	sp := func(s string) *string { return &s }
	cases := []struct {
		name    string
		in      *string
		want    string
		wantErr bool
	}{
		{"nil", nil, "", false},
		{"空串", sp(""), "", false},
		{"纯空白", sp("   "), "", false},
		{"日期", sp("2026-01-02"), "2026-01-02 00:00:00", false},
		{"空格秒", sp("2026-01-02 15:04:05"), "2026-01-02 15:04:05", false},
		{"分钟", sp("2026-01-02T15:04"), "2026-01-02 15:04:00", false},
		{"RFC3339", sp("2026-01-02T15:04:05Z"), "2026-01-02 15:04:05", false},
		{"非法", sp("not-a-time"), "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseTime(c.in)
			if c.wantErr {
				if err == nil {
					t.Fatalf("应报错，实际 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if c.want == "" {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", got)
				}
				return
			}
			if got == nil || got.UTC().Format("2006-01-02 15:04:05") != c.want {
				t.Fatalf("解析不符，实际 %v", got)
			}
		})
	}
}

func TestCoverGQJSONText(t *testing.T) {
	cases := map[string]string{
		"":        "[]",
		"null":    "[]",
		"[1,2]":   "[1,2]",
		"{}":      "[]",
		"badjson": "[]",
		"\"x\"":   "[]",
	}
	for in, want := range cases {
		if got := jsonText([]byte(in)); got != want {
			t.Fatalf("jsonText(%q)=%q，期望 %q", in, got, want)
		}
	}
}

func TestCoverGQRawJSON(t *testing.T) {
	cases := map[string]string{
		"":      "[]",
		"  ":    "[]",
		"[1]":   "[1]",
		"{oops": "[]",
		"null":  "null",
	}
	for in, want := range cases {
		if got := string(rawJSON(in)); got != want {
			t.Fatalf("rawJSON(%q)=%q，期望 %q", in, got, want)
		}
	}
}

func TestCoverGQLikeArg(t *testing.T) {
	if got := likeArg("50%off_x"); got != `%50\%off\_x%` {
		t.Fatalf("likeArg=%q", got)
	}
	if got := likeArg(`a\b`); got != `%a\\b%` {
		t.Fatalf("likeArg=%q", got)
	}
}

// ---- refmodel 纯函数补充 ----

func TestCoverGQMetricLabelUnitRank(t *testing.T) {
	if metricLabel("temperature") != "粮温" || metricLabel("humidity") != "仓湿" {
		t.Fatal("已知指标映射错误")
	}
	if metricLabel("") != "读数" || metricLabel("  ") != "读数" {
		t.Fatal("空指标应为读数")
	}
	if metricLabel("custom") != "custom" {
		t.Fatal("未知指标应原样返回")
	}
	if metricUnit("temperature", "℃") != "℃" {
		t.Fatal("显式单位应保留")
	}
	if metricUnit("temperature", "") != "℃" || metricUnit("humidity", "") != "%" || metricUnit("co2", "") != "ppm" || metricUnit("ph3", "") != "ppm" {
		t.Fatal("默认单位错误")
	}
	if metricUnit("custom", "") != "" {
		t.Fatal("未知指标默认单位应为空")
	}
	if metricRank("temperature") != 0 || metricRank("ph3") != 3 || metricRank("zzz") != 4 {
		t.Fatal("metricRank 错误")
	}
}

func TestCoverGQIsUnqualified(t *testing.T) {
	yes := []string{"不合格", "UNQUALIFIED", "fail", "Failed", "ng", "NG", "reject", "rejected", "bad"}
	for _, s := range yes {
		if !isUnqualified(s) {
			t.Fatalf("%q 应判为不合格", s)
		}
	}
	no := []string{"", "合格", "pass", "ok", "qualified"}
	for _, s := range no {
		if isUnqualified(s) {
			t.Fatalf("%q 不应判为不合格", s)
		}
	}
}

func TestCoverGQSummarizeReportsFallback(t *testing.T) {
	if got := summarizeReports(nil); got != "" {
		t.Fatalf("空报表=%q", got)
	}
	if got := summarizeReports([]reportRow{{Title: ""}}); got != "报表 1 份" {
		t.Fatalf("无标题无类型=%q", got)
	}
	if got := summarizeReports([]reportRow{{Kind: "monthly"}}); got != "报表 1 份（最近：monthly）" {
		t.Fatalf("回落类型=%q", got)
	}
}

func TestCoverGQSummarizeQualityAllPass(t *testing.T) {
	got := summarizeQuality([]qualityRow{{Result: "合格"}, {Result: "qualified"}})
	if !strings.Contains(got, "均合格") {
		t.Fatalf("全合格=%q", got)
	}
	if summarizeQuality(nil) != "" {
		t.Fatal("空质检应为空")
	}
}

func TestCoverGQSummarizeStock(t *testing.T) {
	got := summarizeStock([]stockRow{
		{GrainType: "小麦", Quantity: 10, Unit: "t"},
		{GrainType: "小麦", Quantity: 5, Unit: "t"},
		{GrainType: "", Quantity: 1},
	})
	if !strings.Contains(got, "库存合计 16") || !strings.Contains(got, "未标注品种") {
		t.Fatalf("库存摘要=%q", got)
	}
	many := make([]stockRow, 0, 5)
	for _, gt := range []string{"a", "b", "c", "d", "e"} {
		many = append(many, stockRow{GrainType: gt, Quantity: 1})
	}
	if got := summarizeStock(many); got == "" {
		t.Fatal("多品种摘要不应为空")
	}
	if summarizeStock(nil) != "" {
		t.Fatal("空库存应为空")
	}
}

func TestCoverGQSummarizeCondsEdges(t *testing.T) {
	rows := []condRow{
		{Warehouse: "", Metric: "", Value: 1},         // 未标注仓 / 读数
		{Warehouse: "仓1", Metric: "custom", Value: 2}, // 未知指标
	}
	got := summarizeConds(rows)
	if !strings.Contains(got, "未标注仓") || !strings.Contains(got, "读数") || !strings.Contains(got, "custom") {
		t.Fatalf("边界摘要=%q", got)
	}

	// 超过 maxCondWarehouses 个仓：折叠为「等 N 个仓」。
	var many []condRow
	for i := 0; i < maxCondWarehouses+2; i++ {
		many = append(many, condRow{Warehouse: "仓" + string(rune('A'+i)), Metric: "temperature", Value: float64(i)})
	}
	if got := summarizeConds(many); !strings.Contains(got, "个仓") {
		t.Fatalf("多仓应折叠: %q", got)
	}
	if summarizeConds(nil) != "" {
		t.Fatal("空粮情应为空")
	}
}

func TestCoverGQPeriodLabel(t *testing.T) {
	if periodLabel("month") != "月报" || periodLabel("week") != "周报" {
		t.Fatal("periodLabel 错误")
	}
}

// ---- service.go ----

func TestCoverGQBadReqAndIds64(t *testing.T) {
	if err := badReq("x"); err == nil {
		t.Fatal("badReq 应返回错误")
	}
	got := ids64([]idgen.ID{1, 2, 3})
	if len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Fatalf("ids64=%v", got)
	}
}

func TestCoverGQServiceGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).WillReturnRows(gqRow())
	v, err := NewService(db).Get(gqTenant(), idgen.ID(101))
	if err != nil {
		t.Fatalf("Get 出错: %v", err)
	}
	if v == nil || v.Title != "粮温异常" || v.Source != "ai" {
		t.Fatalf("Get 结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "title", "question", "answer", "source", "status"}))
	_, err := NewService(db).Get(gqTenant(), idgen.ID(999))
	if err == nil {
		t.Fatal("不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `grainqa`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` ORDER BY id DESC")).WillReturnRows(gqRow())
	list, total, err := NewService(db).List(gqTenant(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List 出错: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Title != "粮温异常" {
		t.Fatalf("List 结果不符: total=%d list=%+v", total, list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceListKeywordFilters(t *testing.T) {
	db, mock := mockDB(t)
	like := likeArg("粮温")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `grainqa` WHERE")).
		WithArgs(like, like, "1").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE")).WillReturnRows(gqRow())
	_, total, err := NewService(db).List(gqTenant(), ListQuery{
		Keyword: " 粮温 ", Filters: map[string]any{"status": "1"}, Page: 2, PageSize: 5,
	})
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

func TestCoverGQServiceListErrors(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `grainqa`")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(gqTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("count 出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `grainqa`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` ORDER BY id DESC")).WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db2).List(gqTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("find 出错应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceSaveCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `grainqa`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(gqTenant(), 0, Form{Title: " 新问答 ", Question: "q", Answer: "a", Source: " ai ", Status: "1"})
	if err != nil {
		t.Fatalf("Save 新增出错: %v", err)
	}
	if v == nil || v.ID == 0 || v.Title != "新问答" || v.Source != "ai" {
		t.Fatalf("Save 新增结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).WillReturnRows(gqRow())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `grainqa`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	v, err := NewService(db).Save(gqTenant(), idgen.ID(101), Form{Title: "改名", Status: "0"})
	if err != nil {
		t.Fatalf("Save 更新出错: %v", err)
	}
	if v == nil || v.Title != "改名" || v.Status != "0" {
		t.Fatalf("Save 更新结果不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceSaveUpdateNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}))
	if _, err := NewService(db).Save(gqTenant(), idgen.ID(999), Form{Title: "x"}); err == nil {
		t.Fatal("更新不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `grainqa` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := NewService(db).Delete(gqTenant(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("Delete 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQApplyAndToView(t *testing.T) {
	var m Grainqa
	if err := (Form{Title: " T ", Question: "q", Answer: "a", Source: " s ", Status: "1"}).apply(&m); err != nil {
		t.Fatalf("apply 出错: %v", err)
	}
	if m.Title != "T" || m.Source != "s" || m.Question != "q" {
		t.Fatalf("apply 结果不符: %+v", m)
	}
	m.ID = 7
	v := toView(&m)
	if v.ID != 7 || v.Title != "T" {
		t.Fatalf("toView=%+v", v)
	}
}

// ---- handler.go ----

func TestCoverGQHandlerList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `grainqa` WHERE status = ?")).
		WithArgs("1").
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE status = ? ORDER BY id DESC")).WillReturnRows(gqRow())
	w := getReq(gqEngine(NewHandler(NewService(db))), "/grainqas?page=1&pageSize=10&status=1")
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

func TestCoverGQHandlerListError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `grainqa`")).WillReturnError(errors.New("boom"))
	w := getReq(gqEngine(NewHandler(NewService(db))), "/grainqas")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d，期望 500", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).WillReturnRows(gqRow())
	w := getReq(gqEngine(NewHandler(NewService(db))), "/grainqas/101")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerGetNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}))
	w := getReq(gqEngine(NewHandler(NewService(db))), "/grainqas/999")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d，期望 404", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerBadID(t *testing.T) {
	db, _ := mockDB(t)
	e := gqEngine(NewHandler(NewService(db)))
	for _, target := range []string{"/grainqas/abc", "/grainqas/0"} {
		if w := getReq(e, target); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d，期望 400", target, w.Code)
		}
	}
}

func TestCoverGQHandlerCreate(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `grainqa`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := postJSON(gqEngine(NewHandler(NewService(db))), "/grainqas", `{"title":"新问答"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerCreateBadJSON(t *testing.T) {
	db, _ := mockDB(t)
	w := postJSON(gqEngine(NewHandler(NewService(db))), "/grainqas", `{"source":"ai"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverGQHandlerUpdate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).WillReturnRows(gqRow())
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `grainqa`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := gqDo(t, gqEngine(NewHandler(NewService(db))), http.MethodPut, "/grainqas/101", `{"title":"改名"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerUpdateBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := gqDo(t, gqEngine(NewHandler(NewService(db))), http.MethodPut, "/grainqas/abc", `{"title":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverGQHandlerDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `grainqa` WHERE id IN (?)")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	w := gqDo(t, gqEngine(NewHandler(NewService(db))), http.MethodDelete, "/grainqas/101", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerDeleteBadID(t *testing.T) {
	db, _ := mockDB(t)
	w := gqDo(t, gqEngine(NewHandler(NewService(db))), http.MethodDelete, "/grainqas/abc", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d，期望 400", w.Code)
	}
}

func TestCoverGQHandlerDeleteBatch(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `grainqa` WHERE id IN (?,?)")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	w := gqDo(t, gqEngine(NewHandler(NewService(db))), http.MethodDelete, "/grainqas?ids=1,2", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQHandlerDeleteBatchBad(t *testing.T) {
	db, _ := mockDB(t)
	e := gqEngine(NewHandler(NewService(db)))
	if w := gqDo(t, e, http.MethodDelete, "/grainqas", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 ids: code=%d，期望 400", w.Code)
	}
	if w := gqDo(t, e, http.MethodDelete, "/grainqas?ids=abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 ids: code=%d，期望 400", w.Code)
	}
}

// ---- module.go / seed.go ----

func TestCoverGQModuleName(t *testing.T) {
	if (module{}).Name() != "grainqa" {
		t.Fatalf("Name=%q", module{}.Name())
	}
}

func TestCoverGQDepsNil(t *testing.T) {
	if depsConfig(nil) != nil || depsLog(nil) != nil {
		t.Fatal("nil Deps 应返回 nil")
	}
	if depsConfig(&core.Deps{}) != nil || depsLog(&core.Deps{}) != nil {
		t.Fatal("空 Deps 应返回 nil")
	}
}

func TestCoverGQQaRateLimit(t *testing.T) {
	if qaRateLimit(nil) == nil {
		t.Fatal("nil Deps 应返回直通中间件")
	}
	if qaRateLimit(&core.Deps{}) == nil {
		t.Fatal("缺 Config 应返回直通中间件")
	}
	if qaRateLimit(&core.Deps{Config: &config.Config{}}) == nil {
		t.Fatal("有 Config 应返回中间件")
	}
}

func TestCoverGQSeedMenusExisting(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`code` FROM `sys_menu` WHERE code IN")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "grainqa:list").
			AddRow(int64(2), "grainqa:edit").
			AddRow(int64(3), "grainqa:delete").
			AddRow(int64(4), "dir:grainqa:list"))
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQSeedMenusMissing(t *testing.T) {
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

// ---- ai.go ----

func TestCoverGQAiLoader(t *testing.T) {
	// db 为 nil：直接用 fallback。
	if _, err := aiLoader(nil, gqFallbackCfg())(context.Background()); err != nil {
		t.Fatalf("nil db 应无错: %v", err)
	}

	// 查询出错。
	db, mock := mockDB(t)
	mock.ExpectQuery("sys_setting").WillReturnError(errors.New("boom"))
	if _, err := aiLoader(db, gqFallbackCfg())(context.Background()); err == nil {
		t.Fatal("查询出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	// 无记录：回落 fallback。
	db2, mock2 := mockDB(t)
	mock2.ExpectQuery("sys_setting").WillReturnRows(sqlmock.NewRows([]string{"content"}))
	if _, err := aiLoader(db2, gqFallbackCfg())(context.Background()); err != nil {
		t.Fatalf("空记录应回落: %v", err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	// 内容损坏：回落 fallback。
	db3, mock3 := mockDB(t)
	mock3.ExpectQuery("sys_setting").WillReturnRows(sqlmock.NewRows([]string{"content"}).AddRow("not-json"))
	if _, err := aiLoader(db3, gqFallbackCfg())(context.Background()); err != nil {
		t.Fatalf("损坏内容应回落: %v", err)
	}
	if err := mock3.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	// 正常 JSON。
	db4, mock4 := mockDB(t)
	mock4.ExpectQuery("sys_setting").WillReturnRows(sqlmock.NewRows([]string{"content"}).
		AddRow(`{"enabled":true,"model":"m","baseUrl":"http://127.0.0.1:1/v1"}`))
	got, err := aiLoader(db4, gqFallbackCfg())(context.Background())
	if err != nil {
		t.Fatalf("正常 JSON 应无错: %v", err)
	}
	if !got.Enabled || got.Model != "m" {
		t.Fatalf("解析结果不符: %+v", got)
	}
	if err := mock4.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQNewAIGatewayAndStatusNil(t *testing.T) {
	g := newAIGateway(nil, nil, nil)
	if g == nil {
		t.Fatal("nil 参数也应返回非空网关")
	}
	if st := g.status(context.Background()); st.Enabled {
		t.Fatalf("未配置应 enabled=false: %+v", st)
	}
	// Service.ai 为 nil 时 aiStatus 返回零值。
	if st := NewService(nil).aiStatus(context.Background()); st.Enabled {
		t.Fatalf("未装配应 enabled=false: %+v", st)
	}
}

// ---- 追加：限流直通执行、AI 装配与 generate 错误分支、Save 写失败 ----

func TestCoverGQQaRateLimitPassthrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/x", qaRateLimit(nil), func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestCoverGQNewAIGatewayWithConfig(t *testing.T) {
	cfg := &config.Config{}
	cfg.AI.BaseURL = "http://127.0.0.1:1/v1"
	cfg.AI.Model = "m"
	cfg.AI.APIKey = "k"
	g := newAIGateway(nil, cfg, nil)
	got, err := g.load(context.Background())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !got.Enabled || got.Model != "m" {
		t.Fatalf("回落配置不符: %+v", got)
	}
}

func TestCoverGQGenerateCollectError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("graincond").WillReturnError(errors.New("boom"))
	if _, err := newServiceWithAI(db, aiEnabled("http://127.0.0.1:1")).Ask(gqTenant(), "粮温怎么样"); err == nil {
		t.Fatal("collect 出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQGenerateBadOutput(t *testing.T) {
	srv, _, _, _ := fakeUpstream(t, http.StatusOK, "")
	db, mock := mockDB(t)
	expectCollect(mock, emptyRows(), emptyRows())
	if _, err := newServiceWithAI(db, aiEnabled(srv.URL)).Ask(gqTenant(), "粮温怎么样"); err == nil {
		t.Fatal("空输出应报错（ErrBadOutput）")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQGenerateInsertError(t *testing.T) {
	srv, _, _, _ := fakeUpstream(t, http.StatusOK, "结论：正常")
	db, mock := mockDB(t)
	expectCollect(mock, emptyRows(), emptyRows())
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO .grainqa.").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := newServiceWithAI(db, aiEnabled(srv.URL)).Ask(gqTenant(), "粮温怎么样"); err == nil {
		t.Fatal("落库出错应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCoverGQServiceSaveErrors(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `grainqa`")).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(gqTenant(), 0, Form{Title: "x"}); err == nil {
		t.Fatal("新增写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}

	db2, mock2 := mockDB(t)
	mock2.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `grainqa` WHERE id = ?")).WillReturnRows(gqRow())
	mock2.ExpectBegin()
	mock2.ExpectExec(regexp.QuoteMeta("UPDATE `grainqa`")).WillReturnError(errors.New("boom"))
	mock2.ExpectRollback()
	if _, err := NewService(db2).Save(gqTenant(), idgen.ID(101), Form{Title: "y"}); err == nil {
		t.Fatal("更新写失败应报错")
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
