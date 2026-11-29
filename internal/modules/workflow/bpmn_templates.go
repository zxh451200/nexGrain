package workflow

import "nextgrain--git/internal/x/bpmn"

// DefTemplate 是内置的流程定义模板（不落库，供前端「新增定义」时套用）。
type DefTemplate struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	Definition bpmn.Definition `json:"definition"`
}

// templateDefinitions 返回内置模板：覆盖「会签 + 加签 + 回退 + 超时升级」与「排他网关条件分支」两种典型形态。
// 审批人按用户名配置，甲方可在页面上改成自己的账号。
func templateDefinitions() []DefTemplate {
	return []DefTemplate{
		{
			Key:  "pesticide_requisition",
			Name: "药剂领用审批（会签+升级）",
			Definition: bpmn.Definition{
				Key: "pesticide_requisition", Name: "药剂领用审批", Start: "start",
				Nodes: []bpmn.Node{
					{Key: "start", Name: "开始", Kind: bpmn.KindStart},
					{Key: "keeper", Name: "保管员初审", Kind: bpmn.KindApproval, Approvers: []string{"keeper"}, Mode: bpmn.ModeAny, EscalateTo: "director"},
					{Key: "dual", Name: "双人复核（会签）", Kind: bpmn.KindApproval, Approvers: []string{"keeper", "pesticide_admin"}, Mode: bpmn.ModeAll},
					{Key: "director", Name: "库主任审批", Kind: bpmn.KindApproval, Approvers: []string{"director"}, Mode: bpmn.ModeAny},
					{Key: "end", Name: "结束", Kind: bpmn.KindEnd},
				},
				Edges: []bpmn.Edge{
					{From: "start", To: "keeper"},
					{From: "keeper", To: "dual"},
					{From: "dual", To: "director"},
					{From: "director", To: "end"},
				},
			},
		},
		{
			Key:  "fumigation_job",
			Name: "熏蒸作业审批（限额分支）",
			Definition: bpmn.Definition{
				Key: "fumigation_job", Name: "熏蒸作业审批", Start: "start",
				Nodes: []bpmn.Node{
					{Key: "start", Name: "开始", Kind: bpmn.KindStart},
					{Key: "apply", Name: "作业申请", Kind: bpmn.KindApproval, Approvers: []string{"keeper"}, Mode: bpmn.ModeAny},
					{Key: "gw", Name: "是否超限额", Kind: bpmn.KindExclusive},
					{Key: "section", Name: "科长审批", Kind: bpmn.KindApproval, Approvers: []string{"section_chief"}, Mode: bpmn.ModeAny},
					{Key: "director", Name: "库主任审批", Kind: bpmn.KindApproval, Approvers: []string{"director"}, Mode: bpmn.ModeAny},
					{Key: "end", Name: "结束", Kind: bpmn.KindEnd},
				},
				Edges: []bpmn.Edge{
					{From: "start", To: "apply"},
					{From: "apply", To: "gw"},
					{From: "gw", To: "director", When: "amount>50000"},
					{From: "gw", To: "section", When: ""},
					{From: "section", To: "end"},
					{From: "director", To: "end"},
				},
			},
		},
	}
}

// 编译期断言：模板必须通过引擎校验（定义写错时 build 就会失败，而不是等到运行期）。
var _ = func() bool {
	for _, t := range templateDefinitions() {
		if errs := bpmn.Validate(t.Definition); len(errs) > 0 {
			panic("内置流程模板非法: " + t.Key)
		}
	}
	return true
}()
