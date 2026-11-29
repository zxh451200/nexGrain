package grainqa

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	coreai "nextgrain--git/core/ai"
)

// chatRequest 是发往上游的报文形状（仅测试用，断言请求内容）。
type chatRequest struct {
	Model     string `json:"model"`
	MaxTokens int    `json:"max_tokens"`
	Messages  []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

// fakeUpstream 起一个假的 OpenAI 兼容服务：status != 200 时返回错误码，否则返回 chat/completions 形状的 JSON。
func fakeUpstream(t *testing.T, status int, content string) (*httptest.Server, *chatRequest, *string, *string) {
	t.Helper()
	req := &chatRequest{}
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
			"usage":   map[string]any{"prompt_tokens": 11, "completion_tokens": 7, "total_tokens": 18},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, req, &auth, &path
}

// aiEnabled 返回一个已启用的网关，指向给定上游地址。
func aiEnabled(url string) *aiGateway {
	return &aiGateway{
		load: func(context.Context) (coreai.Config, error) {
			return coreai.Config{Enabled: true, BaseURL: url + "/v1", APIKey: "sk-test", Model: "test-model", Timeout: 30 * time.Second}, nil // 放宽测试超时：本机 httptest 在满负载机器上 2s 会偶发误判为超时（非产品行为）
		},
		log: zap.NewNop(),
	}
}

// TestAIGatewayChatFullChain 验证「构造 client → 调用 → 解析」：Bearer、路径、模型与返回内容。
func TestAIGatewayChatFullChain(t *testing.T) {
	srv, req, auth, path := fakeUpstream(t, http.StatusOK, "粮温正常，建议保持通风")
	g := aiEnabled(srv.URL)

	cfg, err := g.config(context.Background())
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	res, err := g.chat(context.Background(), cfg, askSystem, askUser("1号仓粮温怎么样", "粮情：1号仓 粮温 22.5℃"), askMaxTokens)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if res.Content != "粮温正常，建议保持通风" {
		t.Fatalf("content=%q", res.Content)
	}
	if res.TotalTokens != 18 {
		t.Fatalf("total tokens=%d", res.TotalTokens)
	}
	if *auth != "Bearer sk-test" || *path != "/v1/chat/completions" || req.Model != "test-model" || req.MaxTokens <= 0 {
		t.Fatalf("unexpected upstream request: auth=%q path=%q model=%q maxTokens=%d", *auth, *path, req.Model, req.MaxTokens)
	}
	if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
		t.Fatalf("messages=%+v", req.Messages)
	}
	if !strings.HasPrefix(req.Messages[1].Content, `{"question":`) {
		t.Fatalf("user content not JSON-delimited: %s", req.Messages[1].Content)
	}
}

// TestAIGatewayStatus 覆盖状态：启用返回模型；未启用 / 配置不完整 / 读配置失败都返回 enabled=false。
func TestAIGatewayStatus(t *testing.T) {
	cases := []struct {
		name    string
		load    func(context.Context) (coreai.Config, error)
		enabled bool
		model   string
	}{
		{"启用", func(context.Context) (coreai.Config, error) {
			return coreai.Config{Enabled: true, BaseURL: "http://127.0.0.1:1/v1", Model: "m1"}, nil
		}, true, "m1"},
		{"未启用", func(context.Context) (coreai.Config, error) {
			return coreai.Config{Enabled: false, BaseURL: "http://127.0.0.1:1/v1", Model: "m1"}, nil
		}, false, ""},
		{"配置不完整（缺地址）", func(context.Context) (coreai.Config, error) {
			return coreai.Config{Enabled: true, Model: "m1"}, nil
		}, false, ""},
		{"读配置失败", func(context.Context) (coreai.Config, error) {
			return coreai.Config{}, fmt.Errorf("db down")
		}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &aiGateway{load: tc.load, log: zap.NewNop()}
			got := g.status(context.Background())
			if got.Enabled != tc.enabled || got.Model != tc.model {
				t.Fatalf("status=%+v, 期望 enabled=%v model=%q", got, tc.enabled, tc.model)
			}
		})
	}
}

// TestAIGatewayConfigDisabled 未启用时 config 返回 ErrDisabled（上层据此映射 503）。
func TestAIGatewayConfigDisabled(t *testing.T) {
	g := &aiGateway{load: func(context.Context) (coreai.Config, error) {
		return coreai.Config{Enabled: false, BaseURL: "http://127.0.0.1:1/v1", Model: "m"}, nil
	}, log: zap.NewNop()}
	if _, err := g.config(context.Background()); err != coreai.ErrDisabled {
		t.Fatalf("err=%v, 期望 ErrDisabled", err)
	}
}

// TestAIErrMapping 覆盖上游与分类错误到统一响应的映射（含未启用带 reason）。
func TestAIErrMapping(t *testing.T) {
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
			e := aiErr(tc.err)
			if e == nil {
				t.Fatalf("aiErr(%v) 返回 nil", tc.err)
			}
			if e.Status != tc.wantStatus {
				t.Fatalf("status=%d, 期望 %d", e.Status, tc.wantStatus)
			}
			if e.Reason != tc.wantReason {
				t.Fatalf("reason=%q, 期望 %q", e.Reason, tc.wantReason)
			}
		})
	}
	if e := aiErr(fmt.Errorf("db down")); e != nil {
		t.Fatalf("非 AI 错误应返回 nil，实际 %+v", e)
	}
}

// TestCleanOutput 模型输出当不可信数据清洗：去控制字符与尖括号、归并空行、按长度截断。
func TestCleanOutput(t *testing.T) {
	in := "结论：<script>alert(1)</script>\r\n\n\n建议通风\x00\x07，保持关注"
	got := cleanOutput(in, 100)
	if strings.ContainsAny(got, "<>") || strings.ContainsRune(got, 0) || strings.ContainsRune(got, 7) {
		t.Fatalf("未清洗干净: %q", got)
	}
	if strings.Contains(got, "\n\n") {
		t.Fatalf("未归并空行: %q", got)
	}
	if !strings.Contains(got, "建议通风，保持关注") {
		t.Fatalf("内容被破坏: %q", got)
	}
	if n := len([]rune(cleanOutput(strings.Repeat("粮", 50), 10))); n != 10 {
		t.Fatalf("截断后长度=%d, 期望 10", n)
	}
}
