package videolink

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// paramsEngine 只挂参数清单这一条只读路由，用于断言 HTTP 200 + 返回结构。
func paramsEngine(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/videolinks/params", h.Params)
	return e
}

// paramsBody 是对 GET /videolinks/params 响应的最小解析结构（统一封套的 data 部分）。
type paramsBody struct {
	Code int `json:"code"`
	Data struct {
		Params []DialParam `json:"params"`
		Note   string      `json:"note"`
	} `json:"data"`
}

// TestDialParamsEndpoint 覆盖：HTTP 200 + 结构完整、分组非空、每项 name/basis 非空、confirmed 全为 false。
func TestDialParamsEndpoint(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/videolinks/params", nil)
	paramsEngine(NewHandler(NewService(nil))).ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var got paramsBody
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v (%s)", err, w.Body.String())
	}
	if got.Code != 0 {
		t.Fatalf("code=%d，期望 0 (%s)", got.Code, w.Body.String())
	}
	if len(got.Data.Params) == 0 {
		t.Fatal("params 不应为空")
	}
	if strings.TrimSpace(got.Data.Note) == "" {
		t.Error("note 不应为空")
	}

	// 分组非空：建议的 4 组都在，且每组至少有 1 项。
	wantGroups := []string{"平台信息", "注册与鉴权", "媒体传输", "目录与订阅"}
	counts := map[string]int{}
	for _, p := range got.Data.Params {
		counts[p.Group]++
		if strings.TrimSpace(p.Group) == "" {
			t.Errorf("参数 %q 的 group 为空", p.Key)
		}
		if strings.TrimSpace(p.Key) == "" {
			t.Errorf("参数 %q 的 key 为空", p.Name)
		}
		if strings.TrimSpace(p.Name) == "" {
			t.Errorf("参数 %q 的 name 为空", p.Key)
		}
		if strings.TrimSpace(p.Basis) == "" {
			t.Errorf("参数 %q 的 basis 为空", p.Key)
		}
		if p.Confirmed {
			t.Errorf("参数 %q 的 confirmed 应为 false（仍待甲方提供）", p.Key)
		}
	}
	for _, g := range wantGroups {
		if counts[g] == 0 {
			t.Errorf("缺少分组 %q", g)
		}
	}
	if len(counts) != len(wantGroups) {
		t.Errorf("分组数=%d，期望 %d（%v）", len(counts), len(wantGroups), counts)
	}
}

// TestDialParamsReturnsCopies 覆盖：接口每次返回副本，改动返回值不影响内置清单。
func TestDialParamsReturnsCopies(t *testing.T) {
	first := dialParams()
	if len(first) == 0 {
		t.Fatal("内置参数清单不应为空")
	}
	first[0].Name = "被改坏"
	if dialParams()[0].Name == "被改坏" {
		t.Fatal("dialParams 未返回副本，内置清单被调用方污染")
	}
}

// TestDialParamsRoutesRegister 覆盖：路由注册不 panic、同 method+path 不重复（gin 重复注册会 panic），
// 且静态段 /videolinks/params 与通配 /videolinks/:id 并存。
func TestDialParamsRoutesRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})

	seen := map[string]int{}
	for _, r := range e.Routes() {
		seen[r.Method+" "+r.Path]++
	}
	for _, key := range []string{"GET /api/v1/videolinks/params", "GET /api/v1/videolinks/:id"} {
		if seen[key] != 1 {
			t.Errorf("路由 %q 注册次数=%d，期望 1", key, seen[key])
		}
	}
}
