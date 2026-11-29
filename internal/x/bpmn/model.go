// Package bpmn 是一套自研的 BPMN 2.0 子集流程引擎，覆盖粮库审批所需的
// 「开始 → 审批（或签/会签）→ 排他网关（条件分支）→ 结束」，并支持加签、回退、超时升级。
//
// 设计取舍：运行期不引入外部 BPMN 引擎（lib-bpmn-engine / GFlow），以规避供应链与授权不确定性；
// 本包是纯函数实现（无数据库、无框架依赖），可单独测试，由 workflow 模块宿主。
// 若后续要换成标准 BPMN 引擎，只需替换 workflow 层的实现（workflow.Engine 抽象已预留）。
package bpmn

import (
	"fmt"
	"strings"
	"time"
)

// NodeKind 是节点类型。
type NodeKind string

const (
	KindStart     NodeKind = "start"     // 开始事件
	KindApproval  NodeKind = "approval"  // 人工审批任务
	KindExclusive NodeKind = "exclusive" // 排他网关（条件分支）
	KindEnd       NodeKind = "end"       // 结束事件
)

// 审批模式。
const (
	ModeAny = "any" // 或签：任一审批人同意即通过
	ModeAll = "all" // 会签：全部审批人同意才通过
)

// 实例状态。
const (
	StatusRunning   = "running"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
)

// 流转动作（同时作为历史事件的动作名）。
const (
	ActionStart       = "start"
	ActionApprove     = "approve"
	ActionReject      = "reject"
	ActionCountersign = "countersign"
	ActionRollback    = "rollback"
	ActionEscalate    = "escalate"
)

// 单条投票的取值。
const (
	VoteApprove = "approve"
	VoteReject  = "reject"
)

// Node 是一个流程节点。Approvers 用「用户名」标识审批人（模块层把当前登录用户名传进来比对）。
type Node struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	Kind       NodeKind `json:"kind"`
	Approvers  []string `json:"approvers,omitempty"`
	Mode       string   `json:"mode,omitempty"`       // 仅审批节点：any（默认）/ all
	EscalateTo string   `json:"escalateTo,omitempty"` // 仅审批节点：超时升级目标节点 key
}

// Edge 是一条顺序流（连线）。When 为条件表达式，如 "amount>10000"；空 = 默认/无条件。
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	When string `json:"when,omitempty"`
}

// Definition 是一份流程定义。
type Definition struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Start string `json:"start"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Vote 是某个节点上「审批人 → 意见」的投票记录，意见取 approve / reject。
type Vote map[string]string

// Event 是一条流转历史。
type Event struct {
	At      time.Time `json:"at"`
	Node    string    `json:"node"`
	Actor   string    `json:"actor"`
	Action  string    `json:"action"`
	Comment string    `json:"comment,omitempty"`
}

// Instance 是一个流程实例。token 用 Current（当前活动节点集合）表示。
type Instance struct {
	DefKey         string              `json:"defKey"`
	Status         string              `json:"status"`
	Current        []string            `json:"current"`
	Done           []string            `json:"done"`
	Votes          map[string]Vote     `json:"votes"`
	ExtraApprovers map[string][]string `json:"extraApprovers,omitempty"` // 加签追加的审批人
	Vars           map[string]string   `json:"vars"`
	History        []Event             `json:"history"`
}

// nodeMap 建立 key -> Node 索引。
func nodeMap(def Definition) map[string]Node {
	m := make(map[string]Node, len(def.Nodes))
	for _, n := range def.Nodes {
		if n.Key != "" {
			m[n.Key] = n
		}
	}
	return m
}

// outEdges 返回某节点的全部出边。
func outEdges(def Definition, key string) []Edge {
	var out []Edge
	for _, e := range def.Edges {
		if e.From == key {
			out = append(out, e)
		}
	}
	return out
}

// reachable 返回从 from 出发可达的全部节点（含 from）。
func reachable(def Definition, from string) map[string]bool {
	seen := map[string]bool{from: true}
	stack := []string{from}
	for len(stack) > 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, e := range outEdges(def, k) {
			if !seen[e.To] {
				seen[e.To] = true
				stack = append(stack, e.To)
			}
		}
	}
	return seen
}

// modeOf 归一化审批模式：空串按 any。
func modeOf(n Node) string {
	m := strings.ToLower(strings.TrimSpace(n.Mode))
	if m == "" {
		return ModeAny
	}
	return m
}

// Validate 校验流程定义的完整性，返回全部问题（空切片表示合法）。
func Validate(def Definition) []string {
	var errs []string
	if strings.TrimSpace(def.Key) == "" {
		errs = append(errs, "流程 key 不能为空")
	}
	if len(def.Nodes) == 0 {
		errs = append(errs, "流程至少需要一个节点")
		return errs
	}
	idx := make(map[string]Node, len(def.Nodes))
	for _, n := range def.Nodes {
		key := strings.TrimSpace(n.Key)
		if key == "" {
			errs = append(errs, "存在 key 为空的节点")
			continue
		}
		if _, dup := idx[key]; dup {
			errs = append(errs, fmt.Sprintf("节点 key 重复: %s", key))
			continue
		}
		idx[key] = n
	}
	for _, n := range def.Nodes {
		if strings.TrimSpace(n.Key) == "" {
			continue
		}
		switch n.Kind {
		case KindStart, KindApproval, KindExclusive, KindEnd:
		default:
			errs = append(errs, fmt.Sprintf("节点 %s 的类型非法: %s", n.Key, n.Kind))
		}
		if n.Kind != KindApproval {
			continue
		}
		if m := modeOf(n); m != ModeAny && m != ModeAll {
			errs = append(errs, fmt.Sprintf("节点 %s 的审批模式非法: %s", n.Key, n.Mode))
		}
		if t := strings.TrimSpace(n.EscalateTo); t != "" {
			if _, ok := idx[t]; !ok {
				errs = append(errs, fmt.Sprintf("节点 %s 的升级目标不存在: %s", n.Key, t))
			}
		}
	}
	if strings.TrimSpace(def.Start) == "" {
		errs = append(errs, "未指定开始节点")
	} else if n, ok := idx[def.Start]; !ok {
		errs = append(errs, "开始节点不存在: "+def.Start)
	} else if n.Kind != KindStart {
		errs = append(errs, "开始节点类型必须是 start: "+def.Start)
	}
	endCount := 0
	for _, n := range def.Nodes {
		if n.Kind == KindEnd {
			endCount++
		}
	}
	if endCount == 0 {
		errs = append(errs, "流程至少需要一个结束节点")
	}
	for _, e := range def.Edges {
		if _, ok := idx[e.From]; !ok {
			errs = append(errs, fmt.Sprintf("连线起点不存在: %s", e.From))
		}
		if _, ok := idx[e.To]; !ok {
			errs = append(errs, fmt.Sprintf("连线终点不存在: %s", e.To))
		}
	}
	for _, n := range def.Nodes {
		if n.Kind != KindExclusive {
			continue
		}
		edges := outEdges(def, n.Key)
		if len(edges) == 0 {
			errs = append(errs, fmt.Sprintf("排他网关 %s 没有出边", n.Key))
			continue
		}
		hasDefault := false
		for _, e := range edges {
			if strings.TrimSpace(e.When) == "" {
				hasDefault = true
			}
		}
		if !hasDefault {
			errs = append(errs, fmt.Sprintf("排他网关 %s 缺少默认出边（when 为空）", n.Key))
		}
	}
	if def.Start != "" {
		if _, ok := idx[def.Start]; ok {
			reach := reachable(def, def.Start)
			for _, n := range def.Nodes {
				if strings.TrimSpace(n.Key) == "" {
					continue
				}
				if !reach[n.Key] {
					errs = append(errs, fmt.Sprintf("节点 %s 从开始节点不可达", n.Key))
				}
			}
		}
	}
	return errs
}
