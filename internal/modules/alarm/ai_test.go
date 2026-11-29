package alarm

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/internal/x/aimodel"
)

// newAIEngine 只挂 /alarms/ai-evaluate，直接测 handler 的输入校验与评分逻辑，不依赖 DB。
func newAIEngine() *gin.Engine {
	e := gin.New()
	e.POST("/api/v1/alarms/ai-evaluate", (&Handler{}).AIEvaluate)
	return e
}

func postAI(e *gin.Engine, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/alarms/ai-evaluate", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// aiResp 对应统一响应体，取出 data 的 mold / pest / level。
type aiResp struct {
	Code int `json:"code"`
	Data struct {
		Mold  aimodel.Risk `json:"mold"`
		Pest  aimodel.Risk `json:"pest"`
		Level string       `json:"level"`
	} `json:"data"`
}

// TestAIEvaluateBadInput 覆盖绑定失败分支：非 JSON、空体、字段类型不符都应 400。
func TestAIEvaluateBadInput(t *testing.T) {
	e := newAIEngine()
	for _, body := range []string{
		"{not json",
		"",
		`{"temp":"hot"}`,        // temp 应为数字
		`{"days":"many"}`,       // days 应为整数
		`{"pestCount":{"n":1}}`, // pestCount 应为数字
	} {
		if w := postAI(e, body); w.Code != http.StatusBadRequest {
			t.Errorf("body=%q code=%d, 期望 400，响应 %s", body, w.Code, w.Body.String())
		}
	}
}

// TestAIEvaluateOK 覆盖正常分支：极高 / 中 / 全零，并校验综合等级取更严重者。
func TestAIEvaluateOK(t *testing.T) {
	e := newAIEngine()
	cases := []struct {
		name      string
		body      string
		wantLevel string
	}{
		{
			name:      "极高：霉变与虫害均 critical",
			body:      `{"temp":16,"moisture":16,"co2":1500,"days":180,"pestCount":20}`,
			wantLevel: aimodel.LevelCritical,
		},
		{
			name:      "中：霉变与虫害均 medium",
			body:      `{"temp":26,"moisture":14.5,"co2":1000,"days":90,"pestCount":6}`,
			wantLevel: aimodel.LevelMedium,
		},
		{
			name:      "全零：均 low",
			body:      `{}`,
			wantLevel: aimodel.LevelLow,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postAI(e, tc.body)
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d, 期望 200，响应 %s", w.Code, w.Body.String())
			}
			var got aiResp
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("解析响应失败: %v", err)
			}
			if got.Code != 0 {
				t.Fatalf("业务 code=%d, 期望 0", got.Code)
			}
			if got.Data.Level != tc.wantLevel {
				t.Fatalf("level=%q, 期望 %q", got.Data.Level, tc.wantLevel)
			}
			if got.Data.Mold.Level == "" || got.Data.Pest.Level == "" {
				t.Fatalf("mold/pest 等级不应为空: %+v", got.Data)
			}
			if got.Data.Level != worseLevel(got.Data.Mold.Level, got.Data.Pest.Level) {
				t.Fatalf("综合等级 %q 应取 mold=%q / pest=%q 中更严重者",
					got.Data.Level, got.Data.Mold.Level, got.Data.Pest.Level)
			}
		})
	}
}
