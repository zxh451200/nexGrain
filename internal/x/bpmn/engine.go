package bpmn

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// maxAutoSteps 防止定义成环时死循环。
const maxAutoSteps = 1000

// Start 依据定义新建并启动一个实例：token 从开始节点自动推进到第一个审批节点。
func Start(def Definition, vars map[string]string, actor string, now time.Time) (*Instance, error) {
	if errs := Validate(def); len(errs) > 0 {
		return nil, errors.New("流程定义非法: " + strings.Join(errs, "；"))
	}
	inst := &Instance{
		DefKey:         def.Key,
		Status:         StatusRunning,
		Current:        []string{def.Start},
		Done:           []string{},
		Votes:          map[string]Vote{},
		ExtraApprovers: map[string][]string{},
		Vars:           map[string]string{},
		History:        []Event{},
	}
	for k, v := range vars {
		inst.Vars[k] = v
	}
	inst.History = append(inst.History, Event{At: now, Node: def.Start, Actor: actor, Action: ActionStart})
	if err := autoAdvance(def, inst); err != nil {
		return nil, err
	}
	return inst, nil
}

// autoAdvance 反复消费 start / exclusive / end 节点，直到 Current 只剩审批节点或为空。
// Current 变空说明所有分支都已到达结束事件 —— 实例自动通过。
func autoAdvance(def Definition, inst *Instance) error {
	idx := nodeMap(def)
	for step := 0; step < maxAutoSteps; step++ {
		changed := false
		out := make([]string, 0, len(inst.Current))
		for _, key := range dedup(inst.Current) {
			n, ok := idx[key]
			if !ok {
				return fmt.Errorf("节点不存在: %s", key)
			}
			switch n.Kind {
			case KindStart, KindExclusive:
				targets, err := follow(def, inst, n)
				if err != nil {
					return err
				}
				inst.Done = appendUnique(inst.Done, key)
				out = append(out, targets...)
				changed = true
			case KindEnd:
				inst.Done = appendUnique(inst.Done, key)
				changed = true
			default: // approval：等待人工投票
				out = append(out, key)
			}
		}
		inst.Current = dedup(out)
		if !changed {
			break
		}
	}
	if len(inst.Current) == 0 {
		inst.Status = StatusApproved
	}
	return nil
}

// follow 计算节点的后继节点：排他网关走第一条命中的分支，其余节点走全部出边。
func follow(def Definition, inst *Instance, n Node) ([]string, error) {
	edges := outEdges(def, n.Key)
	if len(edges) == 0 {
		return nil, nil // 无出边的分支：token 消失
	}
	if n.Kind == KindExclusive {
		for _, e := range edges {
			if EvalCondition(e.When, inst.Vars) {
				return []string{e.To}, nil
			}
		}
		return nil, fmt.Errorf("排他网关 %s 没有可用分支", n.Key)
	}
	targets := make([]string, 0, len(edges))
	for _, e := range edges {
		targets = append(targets, e.To)
	}
	return targets, nil
}

// activeApproval 返回当前唯一的活动审批节点；没有或多个都报错。
func activeApproval(def Definition, inst *Instance) (Node, error) {
	idx := nodeMap(def)
	var found []Node
	for _, key := range dedup(inst.Current) {
		if n, ok := idx[key]; ok && n.Kind == KindApproval {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		return Node{}, errors.New("当前没有待审批节点")
	}
	if len(found) > 1 {
		return Node{}, errors.New("当前存在多个待审批节点，无法确定操作目标")
	}
	return found[0], nil
}

func requireRunning(inst *Instance) error {
	if inst.Status != StatusRunning {
		return fmt.Errorf("流程实例已结束（%s），不能继续操作", inst.Status)
	}
	return nil
}

// effectiveApprovers 合并节点配置的审批人与加签追加的审批人。
func effectiveApprovers(n Node, inst *Instance) []string {
	out := append([]string(nil), n.Approvers...)
	for _, a := range inst.ExtraApprovers[n.Key] {
		if !contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// satisfied 判断节点是否满足通过条件：
// 未配置审批人时任意一人表态即完成；any 任一同意；all 全部同意。
func satisfied(mode string, approvers []string, votes Vote) bool {
	if len(approvers) == 0 {
		return len(votes) > 0
	}
	if mode == ModeAll {
		for _, a := range approvers {
			if votes[a] != VoteApprove {
				return false
			}
		}
		return true
	}
	for _, a := range approvers {
		if votes[a] == VoteApprove {
			return true
		}
	}
	return false
}

// Approve 记录一次同意；满足条件则推进到后继节点。
func Approve(def Definition, inst *Instance, actor, comment string, now time.Time) error {
	if err := requireRunning(inst); err != nil {
		return err
	}
	node, err := activeApproval(def, inst)
	if err != nil {
		return err
	}
	approvers := effectiveApprovers(node, inst)
	if len(approvers) > 0 && !contains(approvers, actor) {
		return fmt.Errorf("用户 %s 不是节点「%s」的审批人", actor, nodeName(node))
	}
	if inst.Votes[node.Key] == nil {
		inst.Votes[node.Key] = Vote{}
	}
	inst.Votes[node.Key][actor] = VoteApprove
	inst.History = append(inst.History, Event{At: now, Node: node.Key, Actor: actor, Action: ActionApprove, Comment: comment})
	if !satisfied(modeOf(node), approvers, inst.Votes[node.Key]) {
		return nil
	}
	inst.Done = appendUnique(inst.Done, node.Key)
	inst.Current = removeKey(inst.Current, node.Key)
	targets, err := follow(def, inst, node)
	if err != nil {
		return err
	}
	inst.Current = dedup(append(inst.Current, targets...))
	return autoAdvance(def, inst)
}

// Reject 记录一次否决：政策上任一节点被否决即整条实例失败（rejected）。
func Reject(def Definition, inst *Instance, actor, comment string, now time.Time) error {
	if err := requireRunning(inst); err != nil {
		return err
	}
	node, err := activeApproval(def, inst)
	if err != nil {
		return err
	}
	if !contains(effectiveApprovers(node, inst), actor) {
		return fmt.Errorf("用户 %s 不是节点「%s」的审批人", actor, nodeName(node))
	}
	if inst.Votes[node.Key] == nil {
		inst.Votes[node.Key] = Vote{}
	}
	inst.Votes[node.Key][actor] = VoteReject
	inst.History = append(inst.History, Event{At: now, Node: node.Key, Actor: actor, Action: ActionReject, Comment: comment})
	inst.Done = appendUnique(inst.Done, node.Key)
	inst.Current = nil
	inst.Status = StatusRejected
	return nil
}

// Countersign 加签：往当前审批节点追加一个审批人（all 模式下需其也同意）。
func Countersign(def Definition, inst *Instance, actor, approver, comment string, now time.Time) error {
	if err := requireRunning(inst); err != nil {
		return err
	}
	approver = strings.TrimSpace(approver)
	if approver == "" {
		return errors.New("加签人不能为空")
	}
	node, err := activeApproval(def, inst)
	if err != nil {
		return err
	}
	if inst.ExtraApprovers == nil {
		inst.ExtraApprovers = map[string][]string{}
	}
	if !contains(effectiveApprovers(node, inst), approver) {
		inst.ExtraApprovers[node.Key] = append(inst.ExtraApprovers[node.Key], approver)
	}
	inst.History = append(inst.History, Event{At: now, Node: node.Key, Actor: actor, Action: ActionCountersign, Comment: trimComment(comment, "加签 "+approver)})
	return nil
}

// Rollback 回退：把 token 退回某个已办审批节点，清除该节点及其下游的投票与完成标记，
// 使其可重新审批。只允许回退到审批节点。
func Rollback(def Definition, inst *Instance, actor, toNode, comment string, now time.Time) error {
	if err := requireRunning(inst); err != nil {
		return err
	}
	toNode = strings.TrimSpace(toNode)
	if toNode == "" {
		return errors.New("回退目标节点不能为空")
	}
	target, ok := nodeMap(def)[toNode]
	if !ok {
		return fmt.Errorf("回退目标节点不存在: %s", toNode)
	}
	if target.Kind != KindApproval {
		return fmt.Errorf("只能回退到审批节点: %s", toNode)
	}
	down := reachable(def, toNode)
	for key := range down {
		delete(inst.Votes, key)
		delete(inst.ExtraApprovers, key)
	}
	inst.Done = removeKeys(inst.Done, down)
	inst.Current = []string{toNode}
	inst.History = append(inst.History, Event{At: now, Node: toNode, Actor: actor, Action: ActionRollback, Comment: comment})
	return autoAdvance(def, inst)
}

// Escalate 超时升级：把当前审批节点让给其 EscalateTo 指定的节点（通常更高级别），
// 并清除目标节点的历史投票。可由 core/job 定时扫描超时实例触发。
func Escalate(def Definition, inst *Instance, actor, comment string, now time.Time) error {
	if err := requireRunning(inst); err != nil {
		return err
	}
	node, err := activeApproval(def, inst)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(node.EscalateTo)
	if target == "" {
		return fmt.Errorf("节点「%s」未配置升级目标", nodeName(node))
	}
	if _, ok := nodeMap(def)[target]; !ok {
		return fmt.Errorf("升级目标节点不存在: %s", target)
	}
	inst.Done = appendUnique(inst.Done, node.Key)
	inst.Done = removeKey(inst.Done, target)
	delete(inst.Votes, target)
	delete(inst.ExtraApprovers, target)
	inst.Current = []string{target}
	inst.History = append(inst.History, Event{At: now, Node: target, Actor: actor, Action: ActionEscalate, Comment: comment})
	return autoAdvance(def, inst)
}

func nodeName(n Node) string {
	if strings.TrimSpace(n.Name) != "" {
		return n.Name
	}
	return n.Key
}

func trimComment(comment, fallback string) string {
	if c := strings.TrimSpace(comment); c != "" {
		return c
	}
	return fallback
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func appendUnique(list []string, v string) []string {
	if contains(list, v) {
		return list
	}
	return append(list, v)
}

func removeKey(list []string, v string) []string {
	out := list[:0:0]
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func removeKeys(list []string, drop map[string]bool) []string {
	out := make([]string, 0, len(list))
	for _, x := range list {
		if !drop[x] {
			out = append(out, x)
		}
	}
	return out
}

func dedup(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, x := range list {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
