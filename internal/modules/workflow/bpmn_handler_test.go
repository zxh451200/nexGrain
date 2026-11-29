package workflow

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/internal/x/bpmn"
)

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func doPostJSON(t *testing.T, e *gin.Engine, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	e.ServeHTTP(rec, req)
	return rec
}

// TestDefValidateHandler 覆盖 POST /wf-defs/validate 的三种返回：合法 / 非法 / 请求体非 JSON。
func TestDefValidateHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := &Handler{}
	e.POST("/wf-defs/validate", h.DefValidate)

	raw := `{"definition":` + mustJSON(t, templateDefinitions()[0].Definition) + `}`
	rec := doPostJSON(t, e, "/wf-defs/validate", raw)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid":true`) {
		t.Fatalf("合法定义应 valid=true: code=%d body=%s", rec.Code, rec.Body.String())
	}

	bad := `{"definition":{"key":"bad","start":"s","nodes":[{"key":"s","kind":"start"},{"key":"a","kind":"approval"}],"edges":[{"from":"s","to":"a"}]}}`
	rec = doPostJSON(t, e, "/wf-defs/validate", bad)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid":false`) {
		t.Fatalf("非法定义应 valid=false: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "结束节点") {
		t.Fatalf("错误信息应包含具体原因: %s", rec.Body.String())
	}

	rec = doPostJSON(t, e, "/wf-defs/validate", "not-json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非 JSON 请求体应 400，实际 %d", rec.Code)
	}
}

// TestTemplateDefinitionsAreValid 内置模板必须全部通过引擎校验。
func TestTemplateDefinitionsAreValid(t *testing.T) {
	tpls := templateDefinitions()
	if len(tpls) == 0 {
		t.Fatal("内置模板不应为空")
	}
	for _, tpl := range tpls {
		if errs := bpmn.Validate(tpl.Definition); len(errs) > 0 {
			t.Errorf("模板 %s 非法: %v", tpl.Key, errs)
		}
	}
}

// TestToInstViewEmpty 空实例的集合字段应为空切片/映射，避免序列化成 null。
func TestToInstViewEmpty(t *testing.T) {
	v := toInstView(&WfInst{}, nil)
	if v.Current == nil || v.Done == nil || v.Vars == nil || v.Votes == nil || v.History == nil {
		t.Fatalf("空实例视图集合字段不应为 nil: %+v", v)
	}
}
