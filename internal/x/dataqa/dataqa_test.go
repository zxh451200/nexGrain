package dataqa

import (
	"testing"
	"time"
)

func fp(v float64) *float64 { return &v }

var testNow = time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)

func findCode(r Report, code string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Code == code {
			n++
		}
	}
	return n
}

func TestEvaluateReports(t *testing.T) {
	now := testNow.Format(time.RFC3339)
	old := testNow.Add(-72 * time.Hour).Format(time.RFC3339)
	points := []Point{
		{Metric: "temperature", Name: "正常", Value: 22, CollectedAt: now},
		{Metric: "moisture", Name: "缺失", Missing: true, CollectedAt: now},
		{Metric: "temperature", Name: "超量程", Value: 120, CollectedAt: now, RangeMax: fp(60)},
		{Metric: "temperature", Name: "冻结", Value: 22.5, CollectedAt: now, PrevValue: fp(22.5), PrevAt: old},
		{Metric: "temperature", Name: "跳变", Value: 40, CollectedAt: now, PrevValue: fp(22.5), PrevAt: old},
		{Metric: "humidity", Name: "时钟偏移", Value: 60, CollectedAt: "2099-01-01T00:00:00Z"},
		{Metric: "co2", Name: "陈旧", Value: 500, CollectedAt: old},
		{Metric: "co2", Name: "乱序", Value: 500, CollectedAt: now, PrevAt: "2099-01-01T00:00:00Z"},
	}
	r := Evaluate(points, testNow, DefaultParams())
	if r.Summary.Total != 8 {
		t.Fatalf("total=%d", r.Summary.Total)
	}
	if r.Summary.Ok != 1 {
		t.Fatalf("ok=%d 期望 1（仅「正常」无发现）", r.Summary.Ok)
	}
	cases := map[string]int{CodeMissing: 1, CodeOutOfRange: 1, CodeFrozen: 1, CodeAbrupt: 1, CodeTimeOrder: 1}
	for code, want := range cases {
		if got := findCode(r, code); got != want {
			t.Errorf("code %s = %d 期望 %d", code, got, want)
		}
	}
	// clock_skew 命中「时钟偏移（未来）」与「陈旧」两条
	if got := findCode(r, CodeClockSkew); got != 2 {
		t.Errorf("clock_skew = %d 期望 2", got)
	}
}

func TestEvaluateCleanPointIsOk(t *testing.T) {
	now := testNow.Format(time.RFC3339)
	r := Evaluate([]Point{{Metric: "temperature", Name: "x", Value: 22, CollectedAt: now}}, testNow, DefaultParams())
	if r.Summary.Ok != 1 || len(r.Findings) != 0 {
		t.Fatalf("应无发现: %+v", r)
	}
}

func TestEvaluateMissingTimeIsClockSkew(t *testing.T) {
	r := Evaluate([]Point{{Metric: "temperature", Name: "x", Value: 22}}, testNow, DefaultParams())
	if findCode(r, CodeClockSkew) != 1 {
		t.Fatalf("采集时间缺失应记 clock_skew: %+v", r)
	}
}

func TestSpecDocCodes(t *testing.T) {
	s := SpecDoc()
	if len(s.Codes) != 6 {
		t.Fatalf("codes=%d 期望 6", len(s.Codes))
	}
	if len(s.MaxStep) == 0 || s.Thresholds["clockSkewSeconds"] <= 0 {
		t.Fatalf("spec 阈值缺失: %+v", s)
	}
}
