// Package dataqa 实现采集数据质量校验（缺失 / 超量程 / 冻结 / 跳变 / 时钟偏移 / 乱序）。
// 面向 graincond 等采集入口，在任何告警 / 上报前先做数据体检；纯函数、无外部依赖、任何输入都不 panic。
package dataqa

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// 质检项编码（前端与文档共用，勿改）。
const (
	CodeMissing    = "missing"      // 缺失：未采到读数
	CodeOutOfRange = "out_of_range" // 超量程：读数越出传感器量程
	CodeFrozen     = "frozen"       // 冻结：与上一条读数完全相同（传感器卡死）
	CodeAbrupt     = "abrupt"       // 跳变：较上一条读数变化超过阈值
	CodeClockSkew  = "clock_skew"   // 时钟偏移：采集时间与服务端时间偏差超阈值（时间同步 / NTP）
	CodeTimeOrder  = "time_order"   // 乱序 / 重复：采集时间不晚于上一条
)

// 严重级别。
const (
	SeverityError = "error"
	SeverityWarn  = "warn"
)

// 默认阈值（工程默认，可按测点 / 仓房调整；见 SpecDoc）。
const (
	DefaultClockSkewSeconds = 300   // 时钟偏移上限 5 分钟
	DefaultStaleSeconds     = 86400 // 数据陈旧上限 24 小时
)

// defaultMaxStep 各指标相邻两点的最大合理变化（跳变阈值）。
var defaultMaxStep = map[string]float64{
	"temperature": 5,
	"moisture":    1.5,
	"humidity":    15,
	"co2":         800,
	"ph3":         1,
	"pest":        5,
}

// Params 是校验参数；零值用默认阈值补齐。
type Params struct {
	ClockSkewSeconds float64
	StaleSeconds     float64
	MaxStep          map[string]float64
}

// DefaultParams 返回默认参数。
func DefaultParams() Params {
	return Params{ClockSkewSeconds: DefaultClockSkewSeconds, StaleSeconds: DefaultStaleSeconds, MaxStep: copyStep(defaultMaxStep)}
}

// Point 是一条待校验的采集读数。RangeMin / RangeMax / PrevValue 为可选（nil 表示未提供）。
type Point struct {
	Metric      string   `json:"metric"`
	Name        string   `json:"name"`
	Unit        string   `json:"unit"`
	Value       float64  `json:"value"`
	Missing     bool     `json:"missing"`
	CollectedAt string   `json:"collectedAt"`
	RangeMin    *float64 `json:"rangeMin"`
	RangeMax    *float64 `json:"rangeMax"`
	PrevValue   *float64 `json:"prevValue"`
	PrevAt      string   `json:"prevAt"`
}

// Finding 是一条质检发现。
type Finding struct {
	Index    int    `json:"index"`
	Metric   string `json:"metric"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// Summary 是质检汇总计数。
type Summary struct {
	Total      int `json:"total"`
	Ok         int `json:"ok"`
	Missing    int `json:"missing"`
	OutOfRange int `json:"outOfRange"`
	Frozen     int `json:"frozen"`
	Abrupt     int `json:"abrupt"`
	ClockSkew  int `json:"clockSkew"`
	TimeOrder  int `json:"timeOrder"`
}

// Report 是一次质检结果。
type Report struct {
	CheckedAt string    `json:"checkedAt"`
	Summary   Summary   `json:"summary"`
	Findings  []Finding `json:"findings"`
}

// CodeSpec 描述一个质检项。
type CodeSpec struct {
	Code     string `json:"code"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Note     string `json:"note"`
}

// Spec 是质检口径。
type Spec struct {
	Source     string             `json:"source"`
	Codes      []CodeSpec         `json:"codes"`
	Thresholds map[string]float64 `json:"thresholds"`
	MaxStep    map[string]float64 `json:"maxStep"`
	Note       string             `json:"note"`
}

func copyStep(m map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// SpecDoc 返回质检口径（来源 / 编码 / 阈值 / 跳变阈值）。
func SpecDoc() Spec {
	return Spec{
		Source: "采集数据质量校验（工程默认口径）",
		Codes: []CodeSpec{
			{Code: CodeMissing, Title: "缺失", Severity: SeverityError, Note: "未采到读数（传感器无响应 / 采集失败）"},
			{Code: CodeOutOfRange, Title: "超量程", Severity: SeverityError, Note: "读数越出传感器量程上下限"},
			{Code: CodeFrozen, Title: "冻结", Severity: SeverityWarn, Note: "与上一条读数完全相同，疑似传感器卡死"},
			{Code: CodeAbrupt, Title: "跳变", Severity: SeverityWarn, Note: "较上一条读数变化超过该指标阈值"},
			{Code: CodeClockSkew, Title: "时钟偏移", Severity: SeverityWarn, Note: "采集时间与服务端时间偏差超阈值（时间同步 / NTP）或数据陈旧"},
			{Code: CodeTimeOrder, Title: "乱序 / 重复", Severity: SeverityWarn, Note: "采集时间不晚于上一条"},
		},
		Thresholds: map[string]float64{"clockSkewSeconds": DefaultClockSkewSeconds, "staleSeconds": DefaultStaleSeconds},
		MaxStep:    copyStep(defaultMaxStep),
		Note:       "阈值为工程默认值，可按测点 / 仓房调整；接入现场后以甲方点表与现场标定为准。",
	}
}

var timeLayouts = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"}

func parseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func fillParams(p Params) Params {
	if p.ClockSkewSeconds <= 0 {
		p.ClockSkewSeconds = DefaultClockSkewSeconds
	}
	if p.StaleSeconds <= 0 {
		p.StaleSeconds = DefaultStaleSeconds
	}
	if p.MaxStep == nil {
		p.MaxStep = copyStep(defaultMaxStep)
	}
	return p
}

// Evaluate 对一批采集读数做质量校验。now 为服务端时间，用于时钟偏移 / 陈旧判定。
func Evaluate(points []Point, now time.Time, p Params) Report {
	p = fillParams(p)
	findings := make([]Finding, 0, len(points))
	sum := Summary{Total: len(points)}
	for i := range points {
		pt := points[i]
		idx := i + 1
		start := len(findings)
		if pt.Missing {
			findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeMissing, Severity: SeverityError, Message: "缺失：未采到读数"})
		} else {
			if pt.RangeMin != nil && pt.Value < *pt.RangeMin {
				findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeOutOfRange, Severity: SeverityError, Message: fmt.Sprintf("超量程：%.2f 低于下限 %.2f", pt.Value, *pt.RangeMin)})
			}
			if pt.RangeMax != nil && pt.Value > *pt.RangeMax {
				findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeOutOfRange, Severity: SeverityError, Message: fmt.Sprintf("超量程：%.2f 高于上限 %.2f", pt.Value, *pt.RangeMax)})
			}
			if pt.PrevValue != nil {
				if pt.Value == *pt.PrevValue {
					findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeFrozen, Severity: SeverityWarn, Message: fmt.Sprintf("冻结：与上一条读数相同（%.2f）", pt.Value)})
				}
				if step, ok := p.MaxStep[pt.Metric]; ok {
					if d := math.Abs(pt.Value - *pt.PrevValue); d > step {
						findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeAbrupt, Severity: SeverityWarn, Message: fmt.Sprintf("跳变：较上一条变化 %.2f 超过阈值 %.2f", d, step)})
					}
				}
			}
		}
		if ts, ok := parseTime(pt.CollectedAt); ok {
			if ts.After(now.Add(time.Duration(p.ClockSkewSeconds) * time.Second)) {
				findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeClockSkew, Severity: SeverityWarn, Message: "时钟偏移：采集时间晚于服务端时间超过阈值（检查时间同步 / NTP）"})
			} else if now.Sub(ts) > time.Duration(p.StaleSeconds)*time.Second {
				findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeClockSkew, Severity: SeverityWarn, Message: "时钟偏移：采集时间早于服务端时间超过阈值（数据陈旧）"})
			}
			if prev, ok := parseTime(pt.PrevAt); ok && !ts.After(prev) {
				findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeTimeOrder, Severity: SeverityWarn, Message: "乱序 / 重复：采集时间不晚于上一条"})
			}
		} else if !pt.Missing {
			findings = append(findings, Finding{Index: idx, Metric: pt.Metric, Name: pt.Name, Code: CodeClockSkew, Severity: SeverityWarn, Message: "时钟偏移：采集时间缺失或不可解析"})
		}
		if len(findings) == start {
			sum.Ok++
		}
	}
	for _, f := range findings {
		switch f.Code {
		case CodeMissing:
			sum.Missing++
		case CodeOutOfRange:
			sum.OutOfRange++
		case CodeFrozen:
			sum.Frozen++
		case CodeAbrupt:
			sum.Abrupt++
		case CodeClockSkew:
			sum.ClockSkew++
		case CodeTimeOrder:
			sum.TimeOrder++
		}
	}
	return Report{CheckedAt: now.UTC().Format(time.RFC3339), Summary: sum, Findings: findings}
}
