package regreport

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseTime(t *testing.T) {
	// nil / 空串 -> nil,nil
	for _, in := range []*string{nil, strptr(""), strptr("   ")} {
		got, err := parseTime(in)
		if got != nil || err != nil {
			t.Fatalf("parseTime(%v)=%v,%v 期望 nil,nil", in, got, err)
		}
	}
	// 支持的多种布局
	cases := map[string]string{
		"2026-09-01T10:20:30Z": time.RFC3339Nano,
		"2026-09-01T10:20:30":  "2006-01-02T15:04:05",
		"2026-09-01 10:20:30":  "2006-01-02 15:04:05",
		"2026-09-01T10:20":     "2006-01-02T15:04",
		"2026-09-01 10:20":     "2006-01-02 15:04",
		"2026-09-01":           "2006-01-02",
	}
	for in, layout := range cases {
		got, err := parseTime(strptr(in))
		if err != nil {
			t.Fatalf("parseTime(%q) 错误: %v", in, err)
		}
		if got == nil {
			t.Fatalf("parseTime(%q) 返回 nil", in)
		}
		if want, _ := time.Parse(layout, in); !got.Equal(want) {
			t.Fatalf("parseTime(%q)=%v 期望 %v", in, got, want)
		}
	}
	// 前后空白应被裁剪
	got, err := parseTime(strptr("  2026-09-01  "))
	if err != nil || got == nil {
		t.Fatalf("带空白的日期应可解析: %v %v", got, err)
	}
	// 非法格式
	if _, err := parseTime(strptr("2026/09/01")); err == nil {
		t.Fatal("非法格式应返回错误")
	}
}

func TestJSONText(t *testing.T) {
	cases := map[string]string{
		"":          "[]",
		"   ":       "[]",
		"null":      "[]",
		"[1,2]":     "[1,2]",
		`[{"a":1}]`: `[{"a":1}]`,
		`{"a":1}`:   "[]", // 合法 JSON 但不是数组
		"[1,2":      "[]", // 非法 JSON
		"garbage":   "[]",
	}
	for in, want := range cases {
		if got := jsonText(json.RawMessage(in)); got != want {
			t.Errorf("jsonText(%q)=%q 期望 %q", in, got, want)
		}
	}
}

func TestRawJSON(t *testing.T) {
	cases := map[string]string{
		"":          "[]",
		"  ":        "[]",
		"[]":        "[]",
		`[{"a":1}]`: `[{"a":1}]`,
		"notjson":   "[]",
	}
	for in, want := range cases {
		if got := string(rawJSON(in)); got != want {
			t.Errorf("rawJSON(%q)=%q 期望 %q", in, got, want)
		}
	}
}

func TestLikeArg(t *testing.T) {
	cases := map[string]string{
		"abc":  "%abc%",
		"50%":  `%50\%%`,
		"a_b":  `%a\_b%`,
		`a\b`:  `%a\\b%`,
		"%_\\": `%\%\_\\%`,
	}
	for in, want := range cases {
		if got := likeArg(in); got != want {
			t.Errorf("likeArg(%q)=%q 期望 %q", in, got, want)
		}
	}
}

func strptr(s string) *string { return &s }
