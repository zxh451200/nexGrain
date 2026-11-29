package ruleengine

import (
	"strings"
	"testing"
)

// TestMetricNameFallback 覆盖 metricName 对空 / 全空白指标的兜底。
func TestMetricNameFallback(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "(空指标)"},
		{"   ", "(空指标)"},
		{" temperature ", " temperature "},
		{"temperature", "temperature"},
	}
	for _, tc := range cases {
		if got := metricName(tc.in); got != tc.want {
			t.Errorf("metricName(%q)=%q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestEvalEmptyMetricNameInReason 通过 Eval 走通空指标路径：
// 原因里应出现「(空指标)」且该条件按未命中处理。
func TestEvalEmptyMetricNameInReason(t *testing.T) {
	rule := Rule{Logic: "or", Level: "warn", Conditions: []Condition{{Metric: "", Op: OpGT, Value: 1}}}
	matched, level, reason := Eval(rule, map[string]float64{"temperature": 30})
	if matched {
		t.Fatalf("空指标条件应视为未命中，实际 matched=true (reason=%q)", reason)
	}
	if level != "" {
		t.Fatalf("未命中时 level 应为空，实际 %q", level)
	}
	if !strings.Contains(reason, "(空指标)") {
		t.Fatalf("reason=%q，期望包含 %q", reason, "(空指标)")
	}
}
