package graincond

import (
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/dataqa"
)

// qualityRequest 是数据质量校验请求体。
type qualityRequest struct {
	Points []dataqa.Point `json:"points"`
}

// QualitySpec GET /grainconds/quality/spec —— 质检口径（只读）。
func (h *Handler) QualitySpec(c *gin.Context) {
	response.OK(c, dataqa.SpecDoc())
}

// Quality POST /grainconds/quality —— 对一批采集读数做质量校验（只读，不落库、不写审计）。
func (h *Handler) Quality(c *gin.Context) {
	var req qualityRequest
	if !response.BindJSON(c, &req) {
		return
	}
	response.OK(c, dataqa.Evaluate(req.Points, time.Now(), dataqa.DefaultParams()))
}
