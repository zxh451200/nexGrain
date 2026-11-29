package kb

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/config"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/x/aigate"
)

// upstreamRequest 是发往上游的报文形状（仅测试用，断言请求内容）。
type upstreamRequest struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

// fakeUpstream 起一个假 OpenAI 兼容服务：status != 200 返回错误码，否则返回 chat/completions 形状的 JSON。
func fakeUpstream(t *testing.T, status int, content string) (*httptest.Server, *upstreamRequest, *string, *string) {
	t.Helper()
	req := &upstreamRequest{}
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, req)
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop"}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, req, &auth, &path
}

// aiGatewayFor 返回指向给定上游的已启用网关（回落到 config.yaml 的 ai.*）。
func aiGatewayFor(url string) *aigate.Gateway {
	cfg := &config.Config{}
	cfg.AI.BaseURL = url + "/v1"
	cfg.AI.APIKey = "sk-test"
	cfg.AI.Model = "test-model"
	return aigate.New(nil, cfg, nil)
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径 /kb/status、/kb/ask、/kb/reindex、
// /kb/seed-standards 与生成的 /kbs、/kbs/:id 不冲突（gin 重复注册会在注册时 panic）。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

// testEngine 挂上 kb 的智能体路由，并在请求 context 注入租户（模拟框架的租户中间件）。
func testEngine(t *testing.T, db *gorm.DB, ai *aigate.Gateway) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenant.With(c.Request.Context(), 1))
		c.Next()
	})
	h := NewHandler(newServiceWithAI(db, ai))
	e.GET("/kb/status", h.Status)
	e.POST("/kb/ask", h.Ask)
	e.POST("/kb/reindex", h.Reindex)
	e.POST("/kb/seed-standards", h.SeedStandards)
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

func decode(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, w.Body.String())
	}
}

// TestStatusReturnsOKWhenDisabled AI 未启用时 /kb/status 仍返回 200 + enabled=false + 统计。
func TestStatusReturnsOKWhenDisabled(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `kb`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(2))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `kb_chunk`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(5))

	w := getReq(testEngine(t, db, aigate.New(nil, nil, nil)), "/kb/status")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int    `json:"code"`
		Data Status `json:"data"`
	}
	decode(t, w, &r)
	if r.Code != 0 || r.Data.Enabled || r.Data.Docs != 2 || r.Data.Chunks != 5 {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAskReturnsHitsWhenDisabled AI 未启用时 /kb/ask 仍返回命中片段。
func TestAskReturnsHitsWhenDisabled(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `kb_chunk`").WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "规定粮情测控系统的技术要求，用于粮情参数检测。", 20, nil, nil))
	mock.ExpectQuery("SELECT \\* FROM `kb` WHERE id IN").WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(101, 1, "GB/T 26882 粮情测控系统", "国家标准", "", "", "1", nil, nil))

	w := postJSON(testEngine(t, db, aigate.New(nil, nil, nil)), "/kb/ask", `{"question":"粮情测控"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Code int    `json:"code"`
		Data Answer `json:"data"`
	}
	decode(t, w, &r)
	if r.Data.Enabled || len(r.Data.Hits) != 1 || r.Data.Hits[0].DocID != 101 {
		t.Fatalf("resp=%+v", r)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAskBadQuestion 空问题、超长问题、非法 JSON 都返回 400（不查库、不调模型）。
func TestAskBadQuestion(t *testing.T) {
	db, _ := mockDB(t)
	e := testEngine(t, db, aiGatewayFor("http://127.0.0.1:1"))
	cases := map[string]string{
		"空问题":    `{"question":"   "}`,
		"超长问题":   `{"question":"` + strings.Repeat("粮", maxQuestionRunes+1) + `"}`,
		"非法JSON": `{not json`,
	}
	for name, body := range cases {
		if w := postJSON(e, "/kb/ask", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: code=%d, 期望 400 (%s)", name, w.Code, w.Body.String())
		}
	}
}

// TestAskUpstreamError 上游 500 映射为 502（不泄露上游细节）。
func TestAskUpstreamError(t *testing.T) {
	srv, _, _, _ := fakeUpstream(t, http.StatusInternalServerError, "")
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `kb_chunk`").WillReturnRows(
		sqlmock.NewRows(chunkCols()).AddRow(11, 1, 101, 0, "规定粮情测控系统的技术要求。", 20, nil, nil))
	mock.ExpectQuery("SELECT \\* FROM `kb` WHERE id IN").WillReturnRows(
		sqlmock.NewRows(kbCols()).AddRow(101, 1, "GB/T 26882 粮情测控系统", "国家标准", "", "", "1", nil, nil))

	w := postJSON(testEngine(t, db, aiGatewayFor(srv.URL)), "/kb/ask", `{"question":"粮情测控"}`)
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

// TestReindexFull 全量重建（无 body）：空库时返回 chunks=0。
func TestReindexFull(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `kb`").WillReturnRows(sqlmock.NewRows(kbCols()))
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `kb_chunk`").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	w := postJSON(testEngine(t, db, aigate.New(nil, nil, nil)), "/kb/reindex", `{}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Data struct {
			Chunks int `json:"chunks"`
		} `json:"data"`
	}
	decode(t, w, &r)
	if r.Data.Chunks != 0 {
		t.Fatalf("chunks=%d, 期望 0", r.Data.Chunks)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestReindexBadDocID 非法 docId 返回 400。
func TestReindexBadDocID(t *testing.T) {
	db, _ := mockDB(t)
	w := postJSON(testEngine(t, db, aigate.New(nil, nil, nil)), "/kb/reindex", `{"docId":"not-a-number"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d, 期望 400 (%s)", w.Code, w.Body.String())
	}
}

// TestSeedStandardsIdempotent 已存在同名文档时不再写入（count > 0 即跳过），created=0。
func TestSeedStandardsIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	for range builtinStandards() {
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM `kb` WHERE title").
			WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	}
	w := postJSON(testEngine(t, db, aigate.New(nil, nil, nil)), "/kb/seed-standards", "")
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d, 期望 200 (%s)", w.Code, w.Body.String())
	}
	var r struct {
		Data struct {
			Created int `json:"created"`
		} `json:"data"`
	}
	decode(t, w, &r)
	if r.Data.Created != 0 {
		t.Fatalf("created=%d, 期望 0", r.Data.Created)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
