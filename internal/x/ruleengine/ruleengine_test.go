package ruleengine

import (
	"strings"
	"testing"
)

// TestCompare 表驱动覆盖全部运算符，含边界与未知运算符。
func TestCompare(t *testing.T) {
	cases := []struct {
		name string
		op   Op
		a, b float64
		want bool
	}{
		{"gt 大于成立", OpGT, 31, 30, true},
		{"gt 相等不成立", OpGT, 30, 30, false},
		{"gte 相等成立", OpGTE, 30, 30, true},
		{"gte 小于不成立", OpGTE, 29, 30, false},
		{"lt 小于成立", OpLT, 29, 30, true},
		{"lt 相等不成立", OpLT, 30, 30, false},
		{"lte 相等成立", OpLTE, 30, 30, true},
		{"lte 大于不成立", OpLTE, 31, 30, false},
		{"eq 相等成立", OpEQ, 30, 30, true},
		{"eq 不等不成立", OpEQ, 30, 31, false},
		{"ne 不等成立", OpNE, 30, 31, true},
		{"ne 相等不成立", OpNE, 30, 30, false},
		{"负数 gt", OpGT, -1, -10, true},
		{"未知运算符", Op("like"), 1, 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Compare(tc.op, tc.a, tc.b); got != tc.want {
				t.Fatalf("Compare(%q,%v,%v)=%v, 期望 %v", tc.op, tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// TestEval 表驱动覆盖 and/or、缺省逻辑、缺失指标、未知运算符、空条件与各运算符。
func TestEval(t *testing.T) {
	temp := func(v float64) map[string]float64 { return map[string]float64{"temperature": v} }

	cases := []struct {
		name        string
		rule        Rule
		readings    map[string]float64
		wantMatched bool
		wantLevel   string
		wantReason  string // 非空时校验 reason 是否包含该子串
	}{
		{
			name:        "and 全部命中",
			rule:        Rule{Logic: "and", Level: "danger", Conditions: []Condition{{"temperature", OpGT, 30}, {"humidity", OpLT, 60}}},
			readings:    map[string]float64{"temperature": 31, "humidity": 50},
			wantMatched: true,
			wantLevel:   "danger",
			wantReason:  "命中",
		},
		{
			name:        "and 部分未命中",
			rule:        Rule{Logic: "and", Level: "danger", Conditions: []Condition{{"temperature", OpGT, 30}, {"humidity", OpLT, 60}}},
			readings:    map[string]float64{"temperature": 31, "humidity": 80},
			wantMatched: false,
			wantLevel:   "",
			wantReason:  "未命中",
		},
		{
			name:        "or 任一命中",
			rule:        Rule{Logic: "or", Level: "warn", Conditions: []Condition{{"temperature", OpGT, 30}, {"humidity", OpLT, 60}}},
			readings:    map[string]float64{"temperature": 20, "humidity": 50},
			wantMatched: true,
			wantLevel:   "warn",
		},
		{
			name:        "or 全部未命中",
			rule:        Rule{Logic: "or", Level: "warn", Conditions: []Condition{{"temperature", OpGT, 30}, {"humidity", OpLT, 60}}},
			readings:    map[string]float64{"temperature": 20, "humidity": 80},
			wantMatched: false,
			wantLevel:   "",
		},
		{
			name:        "缺省 logic 按 and 处理",
			rule:        Rule{Level: "danger", Conditions: []Condition{{"temperature", OpGTE, 30}, {"humidity", OpLTE, 50}}},
			readings:    map[string]float64{"temperature": 30, "humidity": 50},
			wantMatched: true,
			wantLevel:   "danger",
		},
		{
			name:        "未知 logic 按 and 处理",
			rule:        Rule{Logic: "xor", Level: "danger", Conditions: []Condition{{"temperature", OpGT, 30}}},
			readings:    map[string]float64{"temperature": 31},
			wantMatched: true,
			wantLevel:   "danger",
		},
		{
			name:        "缺失指标 and 不命中",
			rule:        Rule{Logic: "and", Level: "danger", Conditions: []Condition{{"temperature", OpGT, 30}, {"humidity", OpLT, 60}}},
			readings:    temp(31),
			wantMatched: false,
			wantReason:  "缺失读数",
		},
		{
			name:        "缺失指标 or 仍可命中",
			rule:        Rule{Logic: "or", Level: "danger", Conditions: []Condition{{"temperature", OpGT, 30}, {"humidity", OpLT, 60}}},
			readings:    temp(31),
			wantMatched: true,
			wantLevel:   "danger",
			wantReason:  "缺失读数",
		},
		{
			name:        "未知运算符视为未命中",
			rule:        Rule{Logic: "and", Level: "danger", Conditions: []Condition{{"temperature", Op("between"), 30}}},
			readings:    temp(31),
			wantMatched: false,
			wantReason:  "未知运算符",
		},
		{
			name:        "空条件不命中",
			rule:        Rule{Logic: "and", Level: "danger"},
			readings:    temp(31),
			wantMatched: false,
			wantLevel:   "",
			wantReason:  "无判定条件",
		},
		{
			name:        "eq 命中",
			rule:        Rule{Logic: "and", Level: "info", Conditions: []Condition{{"mode", OpEQ, 1}}},
			readings:    map[string]float64{"mode": 1},
			wantMatched: true,
			wantLevel:   "info",
		},
		{
			name:        "ne 命中",
			rule:        Rule{Logic: "and", Level: "info", Conditions: []Condition{{"mode", OpNE, 1}}},
			readings:    map[string]float64{"mode": 2},
			wantMatched: true,
			wantLevel:   "info",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			matched, level, reason := Eval(tc.rule, tc.readings)
			if matched != tc.wantMatched {
				t.Fatalf("matched=%v, 期望 %v (reason=%q)", matched, tc.wantMatched, reason)
			}
			if level != tc.wantLevel {
				t.Fatalf("level=%q, 期望 %q", level, tc.wantLevel)
			}
			if reason == "" {
				t.Fatal("reason 不应为空")
			}
			if tc.wantReason != "" && !strings.Contains(reason, tc.wantReason) {
				t.Fatalf("reason=%q, 期望包含 %q", reason, tc.wantReason)
			}
		})
	}
}
