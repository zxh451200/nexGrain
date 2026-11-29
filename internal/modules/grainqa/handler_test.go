package grainqa

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"nextgrain--git/core"
	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径 /grainqa/status、/grainqa/ask、
// /grainqa/report-advice 与 /grainqas 无冲突。gin 重复注册会在注册时 panic，这里提前到测试期。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// testEngine 挂上 grainqa 的 AI 路由，并在请求 context 注入租户（模拟框架的租户中间件）。
func testEngine(t *testing.T, db *gorm.DB, ai *aiGateway) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	})
	h := NewHandler(newServiceWithAI(db, ai))
	e.GET("/grainqa/status", h.Status)
	e.POST("/grainqa/ask", h.Ask)
	e.POST("/grainqa/report-advice", h.ReportAdvice)
	return e
}

func postJSON(e *gin.Engine, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func getReq(e *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

type apiResp struct {
	Code   int    `json:"code"`
	Reason string `json:"reason"`
	Data   Answer `json:"data"`
}

func decodeAnswer(t *testing.T, w *httptest.ResponseRecorder) apiResp {
	t.Helper()
	var r apiResp
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
	return r
}

// —— sqlmock 预期：上下文构建读六张表 + 落库一行 ——

func emptyRows() *sqlmock.Rows { return sqlmock.NewRows([]string{"id", "tenant_id"}) }

func condsRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "tenant_id", "warehouse", "metric", "value", "unit"}).
		AddRow(1, 1, "1号仓", "temperature", 22.5, "℃")
}

func alarmsRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "tenant_id", "level", "status"}).AddRow(2, 1, "high", "open")
}

func expectCollect(mock sqlmock.Sqlmock, conds, alarms *sqlmock.Rows) {
	mock.ExpectQuery("graincond").WillReturnRows(conds)
	mock.ExpectQuery("alarm").WillReturnRows(alarms)
	mock.ExpectQuery("quality").WillReturnRows(emptyRows())
	mock.ExpectQuery("stock").WillReturnRows(emptyRows())
	mock.ExpectQuery("quantity").WillReturnRows(emptyRows())
	mock.ExpectQuery("report").WillReturnRows(emptyRows())
}

func expectInsert(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO .grainqa.").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

func disabledGateway() *aiGateway {
	return &aiGateway{load: func(context.Context) (coreai.Config, error) { return coreai.Config{}, nil }, log: zap.NewNop()}
}

// TestStatusReturnsOKWhenDisabled AI 未启用时 /grainqa/status 仍返回 200 + enabled=false（与 /ai/status 一致）。
func TestStatusReturnsOKWhenDisabled(t *testing.T) {
	db, mock := mockDB(t)
	e := testEngine(t, db, disabledGateway())
	w := getReq(e, "/grainqa/status")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int `json:"code"`
		Data struct {
			Enabled bool   `json:"enabled"`
			Model   string `json:"model"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if r.Code != 0 || r.Data.Enabled {
		t.Fatalf("resp=%+v, 期望 code=0 enabled=false", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStatusEnabled 启用时返回当前模型。
func TestStatusEnabled(t *testing.T) {
	db, _ := mockDB(t)
	e := testEngine(t, db, aiEnabled("http://127.0.0.1:1"))
	w := getReq(e, "/grainqa/status")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Data struct {
			Enabled bool   `json:"enabled"`
			Model   string `json:"model"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Data.Enabled || r.Data.Model != "test-model" {
		t.Fatalf("resp=%+v", r)
	}
}

// TestAskFullChain ask 全链路：读事实 → 调上游 → 清洗 → 落库 → 返回 id/sources/model/createdAt。
func TestAskFullChain(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	srv, req, _, _ := fakeUpstream(t, http.StatusOK, "结论：1号仓粮温 22.5℃，处于安全范围；建议保持常规巡检。")
	db, mock := mockDB(t)
	expectCollect(mock, condsRows(), alarmsRows())
	expectInsert(mock)

	e := testEngine(t, db, aiEnabled(srv.URL))
	w := postJSON(e, "/grainqa/ask", `{"question":"1号仓粮温是否正常？"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeAnswer(t, w)
	if got.Code != 0 || got.Data.ID == 0 {
		t.Fatalf("resp=%+v", got)
	}
	if !strings.Contains(got.Data.Answer, "安全范围") || got.Data.Model != "test-model" || got.Data.CreatedAt.IsZero() {
		t.Fatalf("data=%+v", got.Data)
	}
	if !reflect.DeepEqual(got.Data.Sources, []string{"粮情读数", "告警"}) {
		t.Fatalf("sources=%v", got.Data.Sources)
	}
	// 用户问题与事实只进 user 内容（JSON），永不进 system；事实摘要包含粮情数字。
	if req.Messages[0].Role != "system" || strings.Contains(req.Messages[0].Content, "1号仓粮温是否正常") {
		t.Fatal("用户输入泄漏进 system")
	}
	if !strings.Contains(req.Messages[1].Content, `"question":"1号仓粮温是否正常？"`) || !strings.Contains(req.Messages[1].Content, "22.5") {
		t.Fatalf("user 内容缺少问题或事实: %s", req.Messages[1].Content)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAskBadQuestion 空问题、超长问题、非法 JSON 都返回 400。
func TestAskBadQuestion(t *testing.T) {
	db, _ := mockDB(t)
	e := testEngine(t, db, aiEnabled("http://127.0.0.1:1"))
	cases := map[string]string{
		"空问题":    `{"question":"   "}`,
		"超长问题":   `{"question":"` + strings.Repeat("粮", maxQuestionRunes+1) + `"}`,
		"非法JSON": `{not json`,
	}
	for name, body := range cases {
		w := postJSON(e, "/grainqa/ask", body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: code=%d, 期望 400 (%s)", name, w.Code, w.Body.String())
		}
	}
}

// TestAskAIDisabled 未启用返回 503 + reason AI_DISABLED，且不查库（未设任何查询预期，查库即失败）。
func TestAskAIDisabled(t *testing.T) {
	db, mock := mockDB(t)
	e := testEngine(t, db, disabledGateway())
	w := postJSON(e, "/grainqa/ask", `{"question":"粮温怎么样"}`)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code=%d, 期望 503 (%s)", w.Code, w.Body.String())
	}
	if got := decodeAnswer(t, w); got.Reason != "AI_DISABLED" {
		t.Fatalf("reason=%q, 期望 AI_DISABLED", got.Reason)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAskUpstreamError 上游 500 映射为 502（不泄露上游细节）。
func TestAskUpstreamError(t *testing.T) {
	srv, _, _, _ := fakeUpstream(t, http.StatusInternalServerError, "")
	db, mock := mockDB(t)
	expectCollect(mock, emptyRows(), emptyRows())
	e := testEngine(t, db, aiEnabled(srv.URL))
	w := postJSON(e, "/grainqa/ask", `{"question":"粮温怎么样"}`)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("code=%d, 期望 502 (%s)", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "boom") {
		t.Fatal("上游细节泄露")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestReportAdviceHappyPath 处置建议：指定 month，空表优雅降级、sources 为空，仍落库并返回。
func TestReportAdviceHappyPath(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	srv, req, _, _ := fakeUpstream(t, http.StatusOK, "总体平稳。\n1. 保持通风。")
	db, mock := mockDB(t)
	expectCollect(mock, emptyRows(), emptyRows())
	expectInsert(mock)

	e := testEngine(t, db, aiEnabled(srv.URL))
	w := postJSON(e, "/grainqa/report-advice", `{"period":"month"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	got := decodeAnswer(t, w)
	if got.Code != 0 || got.Data.ID == 0 || got.Data.CreatedAt.IsZero() {
		t.Fatalf("resp=%+v", got)
	}
	if len(got.Data.Sources) != 0 {
		t.Fatalf("sources=%v, 期望空", got.Data.Sources)
	}
	if !strings.Contains(req.Messages[1].Content, `"period":"month"`) || !strings.Contains(req.Messages[1].Content, "暂无数据") {
		t.Fatalf("user 内容缺少周期或事实: %s", req.Messages[1].Content)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestReportAdviceBadPeriod 非法周期返回 400，且不查库、不调模型。
func TestReportAdviceBadPeriod(t *testing.T) {
	db, _ := mockDB(t)
	e := testEngine(t, db, aiEnabled("http://127.0.0.1:1"))
	if w := postJSON(e, "/grainqa/report-advice", `{"period":"day"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d, 期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestNormalizePeriod 周期归一化：缺省与大小写归一，非法值报错。
func TestNormalizePeriod(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "week", false},
		{"week", "week", false},
		{"  WEEK ", "week", false},
		{"month", "month", false},
		{"day", "", true},
	}
	for _, tc := range cases {
		got, err := normalizePeriod(tc.in)
		if tc.wantErr != (err != nil) {
			t.Fatalf("normalizePeriod(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
		if !tc.wantErr && got != tc.want {
			t.Fatalf("normalizePeriod(%q)=%q, 期望 %q", tc.in, got, tc.want)
		}
	}
}
