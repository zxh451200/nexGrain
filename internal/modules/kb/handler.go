package kb

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/aigate"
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

// List GET /kbs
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

// Get GET /kbs/:id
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

// Create POST /kbs
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /kbs/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /kbs/:id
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

// DeleteBatch DELETE /kbs?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// bind 限制请求体大小（256KiB）后解析 JSON（与 modules/ai 一致）。
func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	return response.BindJSON(c, v)
}

// parseOptionalID 解析可选 id：空串返回 (0, true)。
func parseOptionalID(s string) (idgen.ID, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	id, err := idgen.Parse(s)
	if err != nil {
		return 0, false
	}
	return id, true
}

// Status GET /kb/status：AI 未启用也返回 200 + enabled=false。
func (h *Handler) Status(c *gin.Context) {
	st, err := h.svc.Status(c.Request.Context())
	respond(c, st, err)
}

// Ask POST /kb/ask
func (h *Handler) Ask(c *gin.Context) {
	var body struct {
		Question string `json:"question"`
		TopK     int    `json:"topK"`
	}
	if !bind(c, &body) {
		return
	}
	res, err := h.svc.Ask(c.Request.Context(), body.Question, body.TopK)
	if err != nil {
		failAI(c, err)
		return
	}
	response.OK(c, res)
}

// Reindex POST /kb/reindex：docId 缺省或为 0 表示按当前租户全量重建。
func (h *Handler) Reindex(c *gin.Context) {
	var body struct {
		DocID string `json:"docId"`
	}
	if !bind(c, &body) {
		return
	}
	docID, ok := parseOptionalID(body.DocID)
	if !ok {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	n, err := h.svc.Reindex(c.Request.Context(), docID)
	if err != nil {
		respond(c, nil, err)
		return
	}
	response.OK(c, gin.H{"chunks": n})
}

// SeedStandards POST /kb/seed-standards：把内置标准摘录写入当前租户（按 title 幂等）。
func (h *Handler) SeedStandards(c *gin.Context) {
	n, err := h.svc.SeedStandards(c.Request.Context())
	if err != nil {
		respond(c, nil, err)
		return
	}
	response.OK(c, gin.H{"created": n})
}

// failAI 把 AI 分类错误映射为统一响应；非 AI 错误（配置读取失败、落库失败等）走通用 500，细节只进日志。
func failAI(c *gin.Context, err error) {
	if e := aigate.Err(err); e != nil {
		response.Fail(c, e.Wrap(err))
		return
	}
	response.Fail(c, err)
}
