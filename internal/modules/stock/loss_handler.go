package stock

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// LossSurplusSpec GET /stocks/loss-surplus/spec —— 核算口径（只读）。
func (h *Handler) LossSurplusSpec(c *gin.Context) {
	response.OK(c, h.svc.LossSurplusSpec(c.Request.Context()))
}

// LossSurplusPreview POST /stocks/loss-surplus/preview —— 试算（只读，不落库、不写审计）。
func (h *Handler) LossSurplusPreview(c *gin.Context) {
	var in LossSurplusInput
	if !response.BindJSON(c, &in) {
		return
	}
	response.OK(c, ComputeLossSurplus(in))
}

// ListLossSurplus GET /stocks/loss-surplus
func (h *Handler) ListLossSurplus(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Page: page, PageSize: size}
	list, total, err := h.svc.ListLossSurplus(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// CreateLossSurplus POST /stocks/loss-surplus
func (h *Handler) CreateLossSurplus(c *gin.Context) {
	var f LossSurplusForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreateLossSurplus(c.Request.Context(), f)
	respond(c, v, err)
}

// DeleteLossSurplus DELETE /stocks/loss-surplus/:id
func (h *Handler) DeleteLossSurplus(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, nil, h.svc.DeleteLossSurplus(c.Request.Context(), []idgen.ID{id}))
	}
}
