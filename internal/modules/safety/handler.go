package safety

import (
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

// List GET /safeties
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: filters, Page: page, PageSize: size}
	list, total, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /safeties/:id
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

// Create POST /safeties
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /safeties/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /safeties/:id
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

// DeleteBatch DELETE /safeties?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// HazardList GET /safeties/:id/hazards：只读查询某事项的隐患排查台账（按发现时间升序）。
func (h *Handler) HazardList(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	items, err := h.svc.ListHazards(c.Request.Context(), id)
	respond(c, gin.H{"items": items}, err)
}

// HazardCreate POST /safeties/:id/hazards：登记一条隐患。
func (h *Handler) HazardCreate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f HazardForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreateHazard(c.Request.Context(), id, f)
	respond(c, v, err)
}

// HazardStatus POST /safeties/:id/hazards/:hid/status：推进隐患状态（整改 / 验收 / 闭环）。
func (h *Handler) HazardStatus(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	hid, err := idgen.Parse(c.Param("hid"))
	if err != nil || hid == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	var body struct {
		Status string `json:"status" binding:"required"`
	}
	if !response.BindJSON(c, &body) {
		return
	}
	v, err := h.svc.SetHazardStatus(c.Request.Context(), id, hid, body.Status)
	respond(c, v, err)
}
