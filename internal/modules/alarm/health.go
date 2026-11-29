package alarm

import (
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/aimodel"
)

// HealthScore POST /alarms/health-score：粮情健康综合评分（只读干跑，不落库、不下发）。
// 请求体即 aimodel.Input；返回 0-100 综合健康分、各维度明细、中文处置建议与霉变/虫害风险分。
// 权限沿用 alarm:list；参数绑定失败返回 400。
func (h *Handler) HealthScore(c *gin.Context) {
	var in aimodel.Input
	if !response.BindJSON(c, &in) {
		return
	}
	response.OK(c, aimodel.HealthScore(in))
}
