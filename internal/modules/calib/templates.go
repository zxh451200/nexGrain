package calib

import (
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// CalibTemplate 是一条「计量标定 / 防雷接地检测」参考项目与周期，纯函数内置、不落库。
// 周期与依据均为**参考值**（Confirmed 一律 false）：具体项目、周期与判定标准以属地计量 / 防雷
// 主管部门及甲方要求为准 —— 与 stock 的保管定额自然损耗率参考分段同口径（参考值，待属地确认）。
type CalibTemplate struct {
	Kind        string `json:"kind"`        // 检测 / 标定类型（与台账 kind 对齐，便于按类录入）
	Item        string `json:"item"`        // 参考检测 / 标定项目
	CycleMonths int    `json:"cycleMonths"` // 参考周期（月）
	Basis       string `json:"basis"`       // 参考依据（标准 / 规程）
	Confirmed   bool   `json:"confirmed"`   // 是否已经属地主管部门 / 甲方确认（当前一律 false）
}

// TemplatesResp 是 GET /calibs/templates 的响应：参考模板 + 口径说明。
type TemplatesResp struct {
	Templates []CalibTemplate `json:"templates"`
	Note      string          `json:"note"`
}

// templateNote 是参考模板的口径说明（随接口返回，前端直接展示）。
const templateNote = "以下为计量标定 / 防雷接地检测的参考项目与周期（依据 GB/T 26882、GB 50057、GB/T 21431、JJG 539 等）；" +
	"具体项目、周期与判定标准以属地计量 / 防雷主管部门及甲方要求为准，落地时按台账逐条确认。"

// builtinTemplates 是内置的参考项目与周期，覆盖计量标定（温度 / 水分 / 衡器 / 容重 / 安全检测）、
// 防雷接地与计量溯源，与台账 kind 取值对齐。
var builtinTemplates = []CalibTemplate{
	{Kind: "温度仪表", Item: "测温电缆 / 测温仪（粮情测控系统温度）标定", CycleMonths: 12, Basis: "GB/T 26882 粮油储藏 粮情测控系统", Confirmed: false},
	{Kind: "水分仪表", Item: "快速水分测定仪校准", CycleMonths: 12, Basis: "GB 5497 粮食、油料检验 水分测定法", Confirmed: false},
	{Kind: "衡器", Item: "数字指示秤（电子衡器 / 地磅）检定", CycleMonths: 12, Basis: "JJG 539 数字指示秤检定规程", Confirmed: false},
	{Kind: "容重仪表", Item: "谷物容重器校准", CycleMonths: 12, Basis: "GB/T 5498 粮食、油料检验 容重测定法", Confirmed: false},
	{Kind: "安全检测", Item: "作业场所可燃 / 有毒气体检测报警仪检定（磷化氢等）", CycleMonths: 12, Basis: "GB 12358 作业场所环境气体检测报警仪通用技术要求", Confirmed: false},
	{Kind: "防雷接地", Item: "防雷接地电阻检测（雷雨季前）", CycleMonths: 12, Basis: "GB 50057 建筑物防雷设计规范 / GB/T 21431 建筑物防雷装置检测技术规范", Confirmed: false},
	{Kind: "防雷接地", Item: "接地装置与等电位连接检查", CycleMonths: 12, Basis: "GB 50057 建筑物防雷设计规范", Confirmed: false},
	{Kind: "计量溯源", Item: "计量标准器溯源（标准器送检）", CycleMonths: 12, Basis: "JJF 1033 计量标准考核规范", Confirmed: false},
}

// templates 返回内置参考模板的副本；每次返回全新切片，调用方修改不会互相影响。
func templates() []CalibTemplate {
	out := make([]CalibTemplate, len(builtinTemplates))
	copy(out, builtinTemplates)
	return out
}

// Templates GET /calibs/templates：内置计量标定 / 防雷接地检测参考项目与周期（只读、不落库、不写审计）。
func (h *Handler) Templates(c *gin.Context) {
	response.OK(c, TemplatesResp{Templates: templates(), Note: templateNote})
}
