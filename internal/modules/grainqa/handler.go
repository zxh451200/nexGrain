package grainqa

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Handler 是 HTTP 层，只做参数解析和响应。
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func paramID(c *gin.Context) (idgen.ID, bool) {
	id, err := idgen.Parse(c.Param("id"))
	if err != nil || id == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return 0, false
	}
	return id, true
}

func respond(c *gin.Context, data any, err error) {
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, data)
}

// List GET /grainqas
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	if v := c.Query("status"); v != "" {
		filters["status"] = v
	}
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: filters, Page: page, PageSize: size}
	list, total, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /grainqas/:id
func (h *Handler) Get(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.Get(c.Request.Context(), id)
		respond(c, v, err)
	}
}

func (h *Handler) save(c *gin.Context, id idgen.ID) {
	var f Form
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Save(c.Request.Context(), id, f)
	respond(c, v, err)
}

// Create POST /grainqas
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /grainqas/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /grainqas/:id
func (h *Handler) Delete(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, nil, h.svc.Delete(c.Request.Context(), []idgen.ID{id}))
	}
}

func parseIDs(list []string) ([]idgen.ID, bool) {
	var ids []idgen.ID
	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		id, err := idgen.Parse(s)
		if err != nil {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// DeleteBatch DELETE /grainqas?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// bind 限制请求体大小后解析 JSON（与 modules/ai 一致，256KiB）。
func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	return response.BindJSON(c, v)
}

// Status GET /grainqa/status：AI 未启用也返回 200 + enabled=false（与 /ai/status 一致）。
func (h *Handler) Status(c *gin.Context) {
	response.OK(c, h.svc.aiStatus(c.Request.Context()))
}

// Ask POST /grainqa/ask
func (h *Handler) Ask(c *gin.Context) {
	var body struct {
		Question string `json:"question"`
	}
	if !bind(c, &body) {
		return
	}
	res, err := h.svc.Ask(c.Request.Context(), body.Question)
	if err != nil {
		failAI(c, err)
		return
	}
	response.OK(c, res)
}

// ReportAdvice POST /grainqa/report-advice
func (h *Handler) ReportAdvice(c *gin.Context) {
	var body struct {
		Period string `json:"period"`
	}
	if !bind(c, &body) {
		return
	}
	res, err := h.svc.ReportAdvice(c.Request.Context(), body.Period)
	if err != nil {
		failAI(c, err)
		return
	}
	response.OK(c, res)
}

// failAI 把 AI 分类错误映射为统一响应；非 AI 错误（配置读取失败、落库失败等）走通用 500，细节只进日志。
func failAI(c *gin.Context, err error) {
	if e := aiErr(err); e != nil {
		response.Fail(c, e.Wrap(err))
		return
	}
	response.Fail(c, err)
}
