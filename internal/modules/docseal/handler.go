package docseal

import (
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// Handler 是 HTTP 层，只做参数解析和响应（全部只读）。
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// List GET /docseals
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	list, total, err := h.svc.List(c.Request.Context(), ListQuery{Keyword: c.Query("keyword"), Page: page, PageSize: size})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Spec GET /docseals/spec
func (h *Handler) Spec(c *gin.Context) { response.OK(c, SpecDoc()) }

// Chain GET /docseals/chain?module=&docKey=
func (h *Handler) Chain(c *gin.Context) {
	v, err := h.svc.Chain(c.Request.Context(), c.Query("module"), c.Query("docKey"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, v)
}

// Verify POST /docseals/verify —— 对任意链条做离线校验（只读，不落库、不写审计）。
func (h *Handler) Verify(c *gin.Context) {
	var req VerifyRequest
	if !response.BindJSON(c, &req) {
		return
	}
	response.OK(c, h.svc.Verify(req))
}
