package alarm

import (
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/aimodel"
)

// AIEvaluate POST /alarms/ai-evaluate：霉变/虫害 AI 风险评分（只读干跑，不落库、不下发）。
// 请求体即 aimodel.Input；返回 mold / pest 两份评分与二者中更严重的综合等级。
// 权限沿用 alarm:list；参数绑定失败返回 400。
func (h *Handler) AIEvaluate(c *gin.Context) {
	var in aimodel.Input
	if !response.BindJSON(c, &in) {
		return
	}
	mold := aimodel.MoldRisk(in)
	pest := aimodel.PestRisk(in)
	response.OK(c, gin.H{
		"mold":  mold,
		"pest":  pest,
		"level": worseLevel(mold.Level, pest.Level),
	})
}

// severityRank 是等级严重度排序：critical > high > medium > low；未知等级排最低。
var severityRank = map[string]int{
	aimodel.LevelLow:      0,
	aimodel.LevelMedium:   1,
	aimodel.LevelHigh:     2,
	aimodel.LevelCritical: 3,
}

// worseLevel 返回两个等级中更严重的一个。
func worseLevel(a, b string) string {
	if severityRank[a] >= severityRank[b] {
		return a
	}
	return b
}
