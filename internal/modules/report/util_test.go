package report

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReportParseTime(t *testing.T) {
	if v, err := parseTime(nil); v != nil || err != nil {
		t.Fatalf("nil 应返回 nil,nil，实际 %v,%v", v, err)
	}
	empty := "   "
	if v, err := parseTime(&empty); v != nil || err != nil {
		t.Fatalf("空串应返回 nil,nil，实际 %v,%v", v, err)
	}
	ok := []string{"2026-10-18T10:00:00Z", "2026-10-18T10:00:00", "2026-10-18 10:00:00", "2026-10-18T10:00", "2026-10-18 10:00", "2026-10-18"}
	for _, s := range ok {
		s := s
		if v, err := parseTime(&s); err != nil || v == nil {
			t.Fatalf("parseTime(%q) = %v,%v", s, v, err)
		}
	}
	bad := "18/10/2026"
	if _, err := parseTime(&bad); err == nil {
		t.Fatal("非法日期应报错")
	}
}

func TestReportJSONText(t *testing.T) {
	cases := map[string]string{
		"":         "[]",
		"null":     "[]",
		`{"a":1}`:  "[]",
		`[1,2]`:    "[1,2]",
		`not-json`: "[]",
	}
	for in, want := range cases {
		if got := jsonText(json.RawMessage(in)); got != want {
			t.Errorf("jsonText(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestReportRawJSON(t *testing.T) {
	if got := string(rawJSON("")); got != "[]" {
		t.Errorf("空串 -> %q", got)
	}
	if got := string(rawJSON("not-json")); got != "[]" {
		t.Errorf("非法 -> %q", got)
	}
	if got := string(rawJSON(`[1]`)); got != "[1]" {
		t.Errorf("合法 -> %q", got)
	}
}

func TestReportLikeArg(t *testing.T) {
	if got := likeArg("50%"); got != `%50\%%` {
		t.Errorf("likeArg(50%%) = %q", got)
	}
	if got := likeArg("a_b"); got != `%a\_b%` {
		t.Errorf("likeArg(a_b) = %q", got)
	}
	if got := likeArg("plain"); got != "%plain%" {
		t.Errorf("likeArg(plain) = %q", got)
	}
}

func TestReportOverviewTodayBounds(t *testing.T) {
	start, end := overviewTodayBounds(time.Date(2026, 10, 18, 23, 59, 59, 0, time.FixedZone("CST", 8*3600)))
	want := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)
	if !start.Equal(want) {
		t.Fatalf("start=%v 期望 %v", start, want)
	}
	if !end.Equal(want.AddDate(0, 0, 1)) {
		t.Fatalf("end=%v", end)
	}
}
