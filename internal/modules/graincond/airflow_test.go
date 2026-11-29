package graincond

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// newAirflowEngine 只挂 /grainconds/airflow-sim，直接测 handler 的输入校验与仿真输出，不依赖 DB。
func newAirflowEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/api/v1/grainconds/airflow-sim", (&Handler{}).AirflowSim)
	return e
}

func postAirflow(e *gin.Engine, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/grainconds/airflow-sim", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

// airflowResp 对应统一响应体，取出 data 的关键字段。
type airflowResp struct {
	Code int `json:"code"`
	Data struct {
		GridX               int     `json:"gridX"`
		GridY               int     `json:"gridY"`
		GridZ               int     `json:"gridZ"`
		Vectors             []any   `json:"vectors"`
		AchievableFlowRatio float64 `json:"achievableFlowRatio"`
	} `json:"data"`
}

// TestAirflowSimBadInput 覆盖 400 分支：非 JSON、空体、字段类型不符、配置非法（零尺寸 / 负风量）。
func TestAirflowSimBadInput(t *testing.T) {
	e := newAirflowEngine()
	for _, body := range []string{
		"{not json",
		"",
		`{"lengthM":"big"}`, // 类型不符
		`{}`,                // 尺寸全 0 → 配置非法
		`{"lengthM":10,"widthM":6,"heightM":4,"fanFlowM3H":-1}`, // 风量为负
	} {
		if w := postAirflow(e, body); w.Code != http.StatusBadRequest {
			t.Errorf("body=%q code=%d，期望 400，响应 %s", body, w.Code, w.Body.String())
		}
	}
}

// TestAirflowSimOK 覆盖正常分支：经典地槽通风应返回 200、非空速度场与合理的可达风量比。
func TestAirflowSimOK(t *testing.T) {
	e := newAirflowEngine()
	body := `{"lengthM":10,"widthM":6,"heightM":4,"grain":"稻谷","duct":"floor","ductCount":1,` +
		`"fanFlowM3H":3000,"fanPressurePa":1200,"airTempC":12,"grainTempC":24,"targetTempC":18,` +
		`"moisturePct":13.5,"durationH":12}`
	w := postAirflow(e, body)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200，响应 %s", w.Code, w.Body.String())
	}
	var got airflowResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if got.Code != 0 {
		t.Fatalf("业务 code=%d，期望 0", got.Code)
	}
	if got.Data.GridX <= 0 || got.Data.GridY <= 0 || got.Data.GridZ <= 0 {
		t.Fatalf("网格应全为正: %+v", got.Data)
	}
	if len(got.Data.Vectors) != got.Data.GridX*got.Data.GridY*got.Data.GridZ {
		t.Fatalf("矢量数 %d 与网格不匹配", len(got.Data.Vectors))
	}
	if got.Data.AchievableFlowRatio <= 0 || got.Data.AchievableFlowRatio > 1 {
		t.Fatalf("可达风量比应落在 (0,1]，实际 %v", got.Data.AchievableFlowRatio)
	}
}

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径 POST /grainconds/airflow-sim
// 若与 /grainconds/:id 冲突，gin 会在注册时 panic；这里提前到测试期暴露。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
