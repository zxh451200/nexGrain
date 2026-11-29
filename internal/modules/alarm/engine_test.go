package alarm

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

// newEvalEngine 只挂 /alarms/evaluate，直接测 handler 的输入校验与干跑逻辑，不依赖 DB。
func newEvalEngine() *gin.Engine {
	e := gin.New()
	e.POST("/api/v1/alarms/evaluate", (&Handler{}).Evaluate)
	return e
}

func postEval(e *gin.Engine, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/alarms/evaluate", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// evalResp 对应统一响应体，取出 data 的三个字段。
type evalResp struct {
	Code int `json:"code"`
	Data struct {
		Matched bool   `json:"matched"`
		Level   string `json:"level"`
		Reason  string `json:"reason"`
	} `json:"data"`
}

// TestEvaluateBadInput 覆盖绑定失败分支：非 JSON、空体、字段类型不符都应 400。
func TestEvaluateBadInput(t *testing.T) {
	e := newEvalEngine()
	for _, body := range []string{
		"{not json",
		"",
		`{"logic":123,"readings":{"temperature":31.5}}`, // logic 应为字符串
		`{"readings":"oops"}`,                           // readings 应为对象
	} {
		if w := postEval(e, body); w.Code != http.StatusBadRequest {
			t.Errorf("body=%q code=%d, 期望 400，响应 %s", body, w.Code, w.Body.String())
		}
	}
}

// TestEvaluateDryRun 覆盖正常干跑：命中 / 未命中 / or + 缺失指标。
func TestEvaluateDryRun(t *testing.T) {
	e := newEvalEngine()
	cases := []struct {
		name        string
		body        string
		wantMatched bool
		wantLevel   string
	}{
		{
			name:        "and 命中",
			body:        `{"logic":"and","conditions":[{"metric":"temperature","op":"gt","value":30}],"level":"danger","readings":{"temperature":31.5}}`,
			wantMatched: true,
			wantLevel:   "danger",
		},
		{
			name:        "and 未命中",
			body:        `{"logic":"and","conditions":[{"metric":"temperature","op":"gt","value":30}],"level":"danger","readings":{"temperature":29}}`,
			wantMatched: false,
			wantLevel:   "",
		},
		{
			name:        "or 缺失指标仍命中",
			body:        `{"logic":"or","conditions":[{"metric":"temperature","op":"gt","value":30},{"metric":"humidity","op":"lt","value":60}],"level":"warn","readings":{"temperature":31}}`,
			wantMatched: true,
			wantLevel:   "warn",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postEval(e, tc.body)
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d, 期望 200，响应 %s", w.Code, w.Body.String())
			}
			var got evalResp
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("解析响应失败: %v", err)
			}
			if got.Code != 0 {
				t.Fatalf("业务 code=%d, 期望 0", got.Code)
			}
			if got.Data.Matched != tc.wantMatched {
				t.Fatalf("matched=%v, 期望 %v", got.Data.Matched, tc.wantMatched)
			}
			if got.Data.Level != tc.wantLevel {
				t.Fatalf("level=%q, 期望 %q", got.Data.Level, tc.wantLevel)
			}
			if got.Data.Reason == "" {
				t.Fatal("reason 不应为空")
			}
		})
	}
}
