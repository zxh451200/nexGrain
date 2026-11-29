package aimodel

import (
	"strings"
	"testing"
)

// TestLinHealthEqualBounds 覆盖 linHealth 在 good == bad 时的保护分支：避免除零，恒为满分。
// 生产路径不会以相等边界调用该函数，这里作为纯函数边界直接验证。
func TestLinHealthEqualBounds(t *testing.T) {
	cases := []struct {
		name string
		x    float64
		good float64
		bad  float64
	}{
		{"相等边界返回满分", 5, 10, 10},
		{"零边界返回满分", 0, 0, 0},
	}
	for _, tc := range cases {
		if got := linHealth(tc.x, tc.good, tc.bad); got != 100 {
			t.Errorf("%s：linHealth(%v,%v,%v)=%v，期望 100", tc.name, tc.x, tc.good, tc.bad, got)
		}
	}
}

// TestAdviceForHighRiskBranch 覆盖 adviceFor 中「风险偏高」分支：
// 构造霉变风险为 high（55-75）而虫害为 low 的输入，命中 high 结论分支。
func TestAdviceForHighRiskBranch(t *testing.T) {
	in := Input{Temp: 27, Moisture: 16, CO2: 500, Days: 30, PestCount: 0, Humidity: 60}
	h := HealthScore(in)
	if h.Risks.Mold.Level != LevelHigh {
		t.Fatalf("前置条件不满足：期望霉变风险为 %q，实际 %q (score=%v)", LevelHigh, h.Risks.Mold.Level, h.Risks.Mold.Score)
	}
	if h.Risks.Pest.Level == LevelHigh || h.Risks.Pest.Level == LevelCritical {
		t.Fatalf("前置条件不满足：虫害风险不应为 high/critical，实际 %q", h.Risks.Pest.Level)
	}
	if !adviceContains(h.Advice, "风险偏高") {
		t.Fatalf("期望建议命中「风险偏高」分支，实际建议 %v", h.Advice)
	}
}

func adviceContains(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
