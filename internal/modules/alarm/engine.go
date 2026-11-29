package alarm

import (
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/ruleengine"
)

// evalRequest 是 POST /alarms/evaluate 的请求体：一条可视化规则 + 一组指标读数。
// 内嵌 ruleengine.Rule，其 logic/conditions/level 字段会被提升到顶层，与请求体结构一致。
type evalRequest struct {
	ruleengine.Rule
	Readings map[string]float64 `json:"readings"`
}

// evalResult 是干跑返回：是否命中、等级建议、中文原因。
type evalResult struct {
	Matched bool   `json:"matched"`
	Level   string `json:"level"`
	Reason  string `json:"reason"`
}

// Evaluate POST /alarms/evaluate：可视化规则干跑（dry-run），只读、不落库、不写审计。
// 权限沿用 alarm:list；参数绑定失败返回 400。
func (h *Handler) Evaluate(c *gin.Context) {
	var body evalRequest
	if !response.BindJSON(c, &body) {
		return
	}
	matched, level, reason := ruleengine.Eval(body.Rule, body.Readings)
	response.OK(c, evalResult{Matched: matched, Level: level, Reason: reason})
}
