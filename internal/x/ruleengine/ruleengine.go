// Package ruleengine 是纯函数式的可视化规则判定核心：不依赖数据库、不依赖框架，
// 便于单独测试与在多处复用（告警干跑、实时判定等）。
package ruleengine

import (
	"fmt"
	"strings"
)

// Op 是条件比较运算符，取值与前端可视化规则配置保持一致（小写）。
type Op string

const (
	OpGT  Op = "gt"  // 大于 >
	OpGTE Op = "gte" // 大于等于 >=
	OpLT  Op = "lt"  // 小于 <
	OpLTE Op = "lte" // 小于等于 <=
	OpEQ  Op = "eq"  // 等于 ==
	OpNE  Op = "ne"  // 不等于 !=
)

// opSymbol 把运算符映射成人类可读符号，仅用于拼装中文 reason。
var opSymbol = map[Op]string{
	OpGT:  ">",
	OpGTE: "≥",
	OpLT:  "<",
	OpLTE: "≤",
	OpEQ:  "=",
	OpNE:  "≠",
}

// Compare 对 a、b 应用运算符 op；未知运算符一律返回 false。单独暴露便于测试。
func Compare(op Op, a, b float64) bool {
	switch op {
	case OpGT:
		return a > b
	case OpGTE:
		return a >= b
	case OpLT:
		return a < b
	case OpLTE:
		return a <= b
	case OpEQ:
		return a == b
	case OpNE:
		return a != b
	default:
		return false
	}
}

// Condition 是单条判定条件：取 readings[metric] 的读数与 value 按 op 比较。
type Condition struct {
	Metric string  `json:"metric"`
	Op     Op      `json:"op"`
	Value  float64 `json:"value"`
}

// Rule 是一条可视化规则。
// Logic 取值 "and" / "or"；空串、未知值一律按 "and" 处理（缺省为 and）。
type Rule struct {
	Logic      string      `json:"logic"`
	Conditions []Condition `json:"conditions"`
	Level      string      `json:"level"`
}

// Eval 判定规则 r 在读数 readings 下是否命中，返回 (是否命中, 等级, 中文原因)。
//
// 判定规则：
//   - Logic 为 "or"（忽略大小写与首尾空格）时，任一条件命中即命中；否则按 "and"（缺省）
//     处理，需要全部条件命中。
//   - 缺失指标：readings 中没有该 metric 时，该条件按「未命中」处理，并在原因里标注
//     「缺失读数」。and 模式下会让整条规则不命中；or 模式下不影响其它条件命中。
//   - 未知运算符：该条件按「未命中」处理，并在原因里标注「未知运算符」。
//   - 空条件（Conditions 为空）：按「未命中」处理，即空规则不触发告警，避免无条件规则误报。
//
// 命中时 level 取 r.Level（去首尾空格）；未命中时 level 为空串。
func Eval(r Rule, readings map[string]float64) (matched bool, level string, reason string) {
	logic := strings.ToLower(strings.TrimSpace(r.Logic))
	if logic != "or" {
		logic = "and"
	}
	if len(r.Conditions) == 0 {
		return false, "", fmt.Sprintf("逻辑=%s；无判定条件，视为未命中", logic)
	}

	hits := make([]bool, 0, len(r.Conditions))
	parts := make([]string, 0, len(r.Conditions))
	for _, cond := range r.Conditions {
		name := metricName(cond.Metric)
		v, ok := readings[cond.Metric]
		if !ok {
			hits = append(hits, false)
			parts = append(parts, fmt.Sprintf("%s 缺失读数，未命中", name))
			continue
		}
		sym, known := opSymbol[cond.Op]
		if !known {
			hits = append(hits, false)
			parts = append(parts, fmt.Sprintf("%s 未知运算符 %q，未命中", name, cond.Op))
			continue
		}
		hit := Compare(cond.Op, v, cond.Value)
		hits = append(hits, hit)
		verdict := "未命中"
		if hit {
			verdict = "命中"
		}
		parts = append(parts, fmt.Sprintf("%s 读数 %.6g %s %.6g %s", name, v, sym, cond.Value, verdict))
	}

	if logic == "or" {
		matched = anyTrue(hits)
	} else {
		matched = allTrue(hits)
	}
	conclusion := "未命中"
	if matched {
		conclusion = "命中"
	}
	reason = fmt.Sprintf("逻辑=%s；%s → %s", logic, strings.Join(parts, "；"), conclusion)
	if matched {
		level = strings.TrimSpace(r.Level)
	}
	return matched, level, reason
}

// metricName 给指标名兜底，空指标在原因里也可读。
func metricName(m string) string {
	if strings.TrimSpace(m) == "" {
		return "(空指标)"
	}
	return m
}

func anyTrue(b []bool) bool {
	for _, v := range b {
		if v {
			return true
		}
	}
	return false
}

func allTrue(b []bool) bool {
	for _, v := range b {
		if !v {
			return false
		}
	}
	return true
}
