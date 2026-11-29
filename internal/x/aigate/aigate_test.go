package aigate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/config"
)

// upstreamRequest 是发往上游的报文形状（仅测试用，断言请求内容）。
type upstreamRequest struct {
	Model     string `json:"model"`
	MaxTokens int    `json:"max_tokens"`
	Messages  []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

// fakeUpstream 起一个假的 OpenAI 兼容服务：status != 200 返回错误码，否则返回 chat/completions 形状的 JSON。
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
			"usage":   map[string]any{"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, req, &auth, &path
}

// enabled 返回一个已启用的网关，指向给定上游地址。
func enabled(url string) *Gateway {
	return &Gateway{
		load: func(context.Context) (coreai.Config, error) {
			return coreai.Config{Enabled: true, BaseURL: url + "/v1", APIKey: "sk-test", Model: "test-model", Timeout: 30 * time.Second}, nil // 放宽测试超时：本机 httptest 在满负载机器上 2s 会偶发误判为超时（非产品行为）
		},
		log: zap.NewNop(),
	}
}

// TestGatewayChatSuccess 覆盖「已启用 → 调用成功」：Bearer、路径、模型、消息与返回内容。
func TestGatewayChatSuccess(t *testing.T) {
	srv, req, auth, path := fakeUpstream(t, http.StatusOK, "1号仓粮温 22.5℃，处于安全范围")
	g := enabled(srv.URL)

	res, err := g.Chat(context.Background(), "系统提示", `{"question":"粮温是否正常"}`, 256)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.Content != "1号仓粮温 22.5℃，处于安全范围" || res.TotalTokens != 8 {
		t.Fatalf("result=%+v", res)
	}
	if *auth != "Bearer sk-test" || *path != "/v1/chat/completions" {
		t.Fatalf("auth=%q path=%q", *auth, *path)
	}
	if req.Model != "test-model" || req.MaxTokens != 256 {
		t.Fatalf("req=%+v", req)
	}
	if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
		t.Fatalf("messages=%+v", req.Messages)
	}
}

// TestGatewayDisabled 未启用时 Chat 返回 ErrDisabled（上层据此映射 503）。
func TestGatewayDisabled(t *testing.T) {
	g := &Gateway{
		load: func(context.Context) (coreai.Config, error) {
			return coreai.Config{Enabled: false, BaseURL: "http://127.0.0.1:1/v1", Model: "m"}, nil
		},
		log: zap.NewNop(),
	}
	if _, err := g.Chat(context.Background(), "s", "u", 32); !errors.Is(err, coreai.ErrDisabled) {
		t.Fatalf("err=%v, 期望 ErrDisabled", err)
	}
	// 零值 New：db / cfg / log 全为 nil 时不 panic，按未启用处理。
	if _, err := New(nil, nil, nil).Chat(context.Background(), "s", "u", 32); !errors.Is(err, coreai.ErrDisabled) {
		t.Fatalf("New(nil,nil,nil) err=%v, 期望 ErrDisabled", err)
	}
}

// TestGatewayUpstream500 上游 500 → 分类为 ErrUpstream，Err 映射为 502，且不外泄响应体。
func TestGatewayUpstream500(t *testing.T) {
	srv, _, _, _ := fakeUpstream(t, http.StatusInternalServerError, "")
	g := enabled(srv.URL)

	_, err := g.Chat(context.Background(), "s", "u", 32)
	if !errors.Is(err, coreai.ErrUpstream) {
		t.Fatalf("err=%v, 期望 ErrUpstream", err)
	}
	if strings.Contains(err.Error(), "boom") {
		t.Fatalf("错误信息泄露上游响应体: %v", err)
	}
	e := Err(err)
	if e == nil || e.Status != http.StatusBadGateway {
		t.Fatalf("Err=%+v, 期望 502", e)
	}
	if strings.Contains(e.Msg, "boom") || strings.Contains(e.Key, "boom") {
		t.Fatalf("响应泄露上游细节: %+v", e)
	}
}

// TestNewFallbackConfig 未配置 sys_setting 时回落到 config.yaml 的 ai.*。
func TestNewFallbackConfig(t *testing.T) {
	cfg := &config.Config{}
	cfg.AI.BaseURL = "http://127.0.0.1:9/v1"
	cfg.AI.APIKey = "sk-cfg"
	cfg.AI.Model = "qwen-plus"

	st := New(nil, cfg, nil).Status(context.Background())
	if !st.Enabled || st.Model != "qwen-plus" {
		t.Fatalf("status=%+v, 期望 enabled=true model=qwen-plus", st)
	}
	if st := New(nil, nil, nil).Status(context.Background()); st.Enabled {
		t.Fatalf("无配置时应 enabled=false, 得到 %+v", st)
	}
}

// TestLoadSettingsReadsRow sys_setting(section=ai) 有保存值时优先于回落值。
func TestLoadSettingsReadsRow(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("sys_setting").WillReturnRows(
		sqlmock.NewRows([]string{"content"}).AddRow(`{"enabled":true,"baseUrl":"http://127.0.0.1:9/v1","model":"saved-model"}`))

	st := New(db, nil, zap.NewNop()).Status(context.Background())
	if !st.Enabled || st.Model != "saved-model" {
		t.Fatalf("status=%+v, 期望 enabled=true model=saved-model", st)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestErrMapping 覆盖分类错误到统一响应的映射（含未启用带 reason）。
func TestErrMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantReason string
	}{
		{"未启用", coreai.ErrDisabled, http.StatusServiceUnavailable, "AI_DISABLED"},
		{"限流", coreai.ErrRateLimited, http.StatusTooManyRequests, ""},
		{"输入过长", coreai.ErrInputTooLong, http.StatusBadRequest, ""},
		{"非法输入", coreai.ErrBadInput, http.StatusBadRequest, ""},
		{"超时", coreai.ErrTimeout, http.StatusGatewayTimeout, ""},
		{"坏输出", coreai.ErrBadOutput, http.StatusBadGateway, ""},
		{"上游错误", fmt.Errorf("%w: status 500", coreai.ErrUpstream), http.StatusBadGateway, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := Err(tc.err)
			if e == nil {
				t.Fatalf("Err(%v) 返回 nil", tc.err)
			}
			if e.Status != tc.wantStatus || e.Reason != tc.wantReason {
				t.Fatalf("e=%+v, 期望 status=%d reason=%q", e, tc.wantStatus, tc.wantReason)
			}
		})
	}
	if e := Err(fmt.Errorf("db down")); e != nil {
		t.Fatalf("非 AI 错误应返回 nil，实际 %+v", e)
	}
}

// TestCleanOutput 模型输出当不可信数据清洗：去控制字符与尖括号、归并空行、按长度截断。
func TestCleanOutput(t *testing.T) {
	in := "结论：<script>alert(1)</script>\r\n\n\n建议通风\x00\x07，保持关注"
	got := CleanOutput(in, 100)
	if strings.ContainsAny(got, "<>") || strings.ContainsRune(got, 0) || strings.ContainsRune(got, 7) {
		t.Fatalf("未清洗干净: %q", got)
	}
	if strings.Contains(got, "\n\n") {
		t.Fatalf("未归并空行: %q", got)
	}
	if !strings.Contains(got, "建议通风，保持关注") {
		t.Fatalf("内容被破坏: %q", got)
	}
	if n := len([]rune(CleanOutput(strings.Repeat("粮", 50), 10))); n != 10 {
		t.Fatalf("截断后长度=%d, 期望 10", n)
	}
}
