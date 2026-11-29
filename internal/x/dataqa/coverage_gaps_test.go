package dataqa

import (
	"testing"
	"time"
)

// TestCoverParseTimeInvalid 采集时间非空但无法解析时，parseTime 走兜底 return false；
// 经 Evaluate 表现为「时钟偏移：采集时间缺失或不可解析」（非缺失读数）。
func TestCoverParseTimeInvalid(t *testing.T) {
	if _, ok := parseTime("not-a-time"); ok {
		t.Fatal("非法时间应返回 false")
	}
	if _, ok := parseTime("   "); ok {
		t.Fatal("纯空白应返回 false")
	}
	r := Evaluate([]Point{{Metric: "temperature", Name: "x", Value: 22, CollectedAt: "not-a-time"}}, testNow, DefaultParams())
	if findCode(r, CodeClockSkew) != 1 {
		t.Fatalf("不可解析时间应记 clock_skew: %+v", r)
	}
}

// TestCoverFillParamsDefaults 零值 / 负值参数时 fillParams 逐项补默认；已提供的 MaxStep 不被覆盖。
func TestCoverFillParamsDefaults(t *testing.T) {
	p := fillParams(Params{})
	if p.ClockSkewSeconds != DefaultClockSkewSeconds || p.StaleSeconds != DefaultStaleSeconds {
		t.Fatalf("阈值未补默认: %+v", p)
	}
	if len(p.MaxStep) != len(defaultMaxStep) {
		t.Fatalf("MaxStep 未补默认: %+v", p.MaxStep)
	}

	p = fillParams(Params{ClockSkewSeconds: -1, StaleSeconds: -1, MaxStep: map[string]float64{"temperature": 1}})
	if p.ClockSkewSeconds != DefaultClockSkewSeconds || p.StaleSeconds != DefaultStaleSeconds {
		t.Fatalf("负值未收敛默认: %+v", p)
	}
	if p.MaxStep["temperature"] != 1 {
		t.Fatalf("已提供的 MaxStep 不应被覆盖: %+v", p.MaxStep)
	}
}

// TestCoverEvaluateRangeMin 读数低于下限命中 out_of_range；等于下限不算越界。
func TestCoverEvaluateRangeMin(t *testing.T) {
	now := testNow.Format(time.RFC3339)
	r := Evaluate([]Point{
		{Metric: "temperature", Name: "低于下限", Value: 5, CollectedAt: now, RangeMin: fp(10)},
		{Metric: "temperature", Name: "等于下限", Value: 10, CollectedAt: now, RangeMin: fp(10)},
	}, testNow, DefaultParams())
	if findCode(r, CodeOutOfRange) != 1 {
		t.Fatalf("应恰好 1 条越界: %+v", r.Findings)
	}
	if r.Summary.OutOfRange != 1 || r.Summary.Ok != 1 {
		t.Fatalf("summary=%+v", r.Summary)
	}
}
