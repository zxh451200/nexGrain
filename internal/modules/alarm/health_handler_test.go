package alarm

import (
	"encoding/json"
	"net/http"
	"testing"

	"nextgrain--git/internal/x/aimodel"
)

type healthResp struct {
	Code int `json:"code"`
	Data struct {
		Score      float64 `json:"score"`
		Grade      string  `json:"grade"`
		Dimensions []struct {
			Key   string  `json:"key"`
			Score float64 `json:"score"`
		} `json:"dimensions"`
		Advice []string `json:"advice"`
	} `json:"data"`
}

// TestHealthScoreBadInput 绑定失败：非 JSON、字段类型不符都应 400。
func TestHealthScoreBadInput(t *testing.T) {
	e := newAlarmEngine(mustDB(t))
	for _, body := range []string{
		"{not json",
		`{"temp":"hot"}`,
		`{"days":"many"}`,
	} {
		if w := doJSON(e, http.MethodPost, "/api/v1/alarms/health-score", body); w.Code != http.StatusBadRequest {
			t.Errorf("body=%q code=%d，期望 400 (%s)", body, w.Code, w.Body.String())
		}
	}
}

// TestHealthScoreOK 正常干跑：空读数与典型读数都应返回 0-100 的综合分与说明。
func TestHealthScoreOK(t *testing.T) {
	e := newAlarmEngine(mustDB(t))
	cases := []struct {
		name string
		body string
	}{
		{"空读数（按 0 处理）", `{}`},
		{"高水分高温（应给降水/通风建议）", `{"temp":30,"moisture":16,"co2":1500,"days":200,"pestCount":8,"humidity":85}`},
		{"低温干燥（含仓湿维度）", `{"temp":2,"moisture":12,"co2":500,"days":30,"pestCount":0,"humidity":40}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doJSON(e, http.MethodPost, "/api/v1/alarms/health-score", tc.body)
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
			}
			var got healthResp
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("解析响应失败: %v", err)
			}
			if got.Code != 0 {
				t.Fatalf("业务 code=%d，期望 0", got.Code)
			}
			if got.Data.Score < 0 || got.Data.Score > 100 {
				t.Fatalf("综合分应在 0-100，实际 %v", got.Data.Score)
			}
			if got.Data.Grade == "" || len(got.Data.Advice) == 0 || len(got.Data.Dimensions) == 0 {
				t.Fatalf("评分结果不完整: %+v", got.Data)
			}
		})
	}
}

// TestEvaluateBoundaries 阈值规则引擎的边界：空条件（空规则不触发）、未知运算符、各比较运算符与临界值。
func TestEvaluateBoundaries(t *testing.T) {
	e := newEvalEngine()
	cases := []struct {
		name        string
		body        string
		wantMatched bool
		wantLevel   string
	}{
		{"空条件-空规则不触发", `{"logic":"and","conditions":[],"level":"high","readings":{"temperature":99}}`, false, ""},
		{"未知运算符-未命中", `{"logic":"and","conditions":[{"metric":"temperature","op":"xx","value":30}],"level":"high","readings":{"temperature":99}}`, false, ""},
		{"gte 临界-等于阈值命中", `{"logic":"and","conditions":[{"metric":"temperature","op":"gte","value":30}],"level":"high","readings":{"temperature":30}}`, true, "high"},
		{"gt 临界-等于阈值不命中", `{"logic":"and","conditions":[{"metric":"temperature","op":"gt","value":30}],"level":"high","readings":{"temperature":30}}`, false, ""},
		{"lte 临界-等于阈值命中", `{"logic":"and","conditions":[{"metric":"humidity","op":"lte","value":60}],"level":"low","readings":{"humidity":60}}`, true, "low"},
		{"lt 临界-等于阈值不命中", `{"logic":"and","conditions":[{"metric":"humidity","op":"lt","value":60}],"level":"low","readings":{"humidity":60}}`, false, ""},
		{"eq 命中", `{"logic":"and","conditions":[{"metric":"mode","op":"eq","value":1}],"level":"high","readings":{"mode":1}}`, true, "high"},
		{"ne 命中", `{"logic":"and","conditions":[{"metric":"mode","op":"ne","value":0}],"level":"high","readings":{"mode":1}}`, true, "high"},
		{"and 缺指标-整体不命中", `{"logic":"and","conditions":[{"metric":"temperature","op":"gt","value":30},{"metric":"humidity","op":"lt","value":60}],"level":"high","readings":{"temperature":31}}`, false, ""},
		{"or 缺指标但另一条命中-命中", `{"logic":"or","conditions":[{"metric":"temperature","op":"gt","value":30},{"metric":"humidity","op":"lt","value":60}],"level":"medium","readings":{"humidity":59}}`, true, "medium"},
		{"大写 OR 与首尾空格-按 or 处理", `{"logic":" OR ","conditions":[{"metric":"temperature","op":"gt","value":30},{"metric":"humidity","op":"lt","value":60}],"level":"medium","readings":{"humidity":59}}`, true, "medium"},
		{"or 全不命中-未命中", `{"logic":"or","conditions":[{"metric":"temperature","op":"gt","value":30},{"metric":"humidity","op":"lt","value":60}],"level":"medium","readings":{"temperature":10,"humidity":80}}`, false, ""},
		{"命中时等级去首尾空格", `{"logic":"and","conditions":[{"metric":"temperature","op":"gt","value":30}],"level":"  critical  ","readings":{"temperature":31}}`, true, "critical"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postEval(e, tc.body)
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
			}
			var got evalResp
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("解析响应失败: %v", err)
			}
			if got.Data.Matched != tc.wantMatched {
				t.Fatalf("matched=%v，期望 %v（%s）", got.Data.Matched, tc.wantMatched, w.Body.String())
			}
			if got.Data.Level != tc.wantLevel {
				t.Fatalf("level=%q，期望 %q", got.Data.Level, tc.wantLevel)
			}
			if got.Data.Reason == "" {
				t.Fatal("reason 不应为空")
			}
		})
	}
}

// TestAIEvaluatePestZeroStaysLow 未检出害虫（计数 0）时，即便高温高湿也仅让虫害分小幅抬升，虫害仍为 low。
func TestAIEvaluatePestZeroStaysLow(t *testing.T) {
	e := newAIEngine()
	w := postAI(e, `{"temp":35,"moisture":16,"pestCount":0}`)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
	}
	var got aiResp
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if got.Data.Pest.Level != aimodel.LevelLow || got.Data.Pest.Score > 25 {
		t.Fatalf("虫害计数为 0 时应保持 low（≤25 分）: %+v", got.Data.Pest)
	}
	if got.Data.Level != worseLevel(got.Data.Mold.Level, got.Data.Pest.Level) {
		t.Fatalf("综合等级应取更严重者: mold=%q pest=%q level=%q",
			got.Data.Mold.Level, got.Data.Pest.Level, got.Data.Level)
	}
}

// TestAIEvaluateBoundaries 模型风险评分的边界：零读数、阈值下方 / 临界 / 越界裁剪、负值。
func TestAIEvaluateBoundaries(t *testing.T) {
	e := newAIEngine()
	cases := []struct {
		name      string
		body      string
		wantLevel string
	}{
		{"全零-均 low", `{}`, aimodel.LevelLow},
		{"霉变阈值下方-水分 13 温度 20 均按 0 起算", `{"temp":20,"moisture":13,"co2":600,"days":0}`, aimodel.LevelLow},
		{"霉变略超起算-水分 16 触发 medium", `{"moisture":16}`, aimodel.LevelMedium},
		{"虫害计数达满分-20 头 critical", `{"pestCount":20}`, aimodel.LevelCritical},
		{"负值-按 0 处理均 low", `{"temp":-10,"moisture":-5,"co2":-100,"days":-3,"pestCount":-1}`, aimodel.LevelLow},
		{"越界超大值-分数裁剪到 100 且 critical", `{"temp":999,"moisture":999,"co2":99999,"days":99999,"pestCount":9999}`, aimodel.LevelCritical},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postAI(e, tc.body)
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d，期望 200 (%s)", w.Code, w.Body.String())
			}
			var got aiResp
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("解析响应失败: %v", err)
			}
			if got.Data.Level != tc.wantLevel {
				t.Fatalf("level=%q，期望 %q（%s）", got.Data.Level, tc.wantLevel, w.Body.String())
			}
			for _, r := range []aimodel.Risk{got.Data.Mold, got.Data.Pest} {
				if r.Score < 0 || r.Score > 100 || r.Level == "" {
					t.Fatalf("风险分应在 0-100 且带等级: %+v", r)
				}
			}
			if got.Data.Level != worseLevel(got.Data.Mold.Level, got.Data.Pest.Level) {
				t.Fatalf("综合等级应取更严重者: mold=%q pest=%q level=%q",
					got.Data.Mold.Level, got.Data.Pest.Level, got.Data.Level)
			}
		})
	}
}
