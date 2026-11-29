package patrol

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

// List GET /patrols
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := ListQuery{
		Keyword:  strings.TrimSpace(c.Query("keyword")),
		Status:   strings.TrimSpace(c.Query("status")),
		Filters:  map[string]any{},
		Page:     page,
		PageSize: size,
	}
	list, total, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /patrols/:id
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

// Create POST /patrols
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /patrols/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /patrols/:id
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

// DeleteBatch DELETE /patrols?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// Templates GET /patrols/templates：内置巡仓检查项模板（只读，纯函数，不落库）。
func (h *Handler) Templates(c *gin.Context) {
	response.OK(c, templates())
}

// Start POST /patrols/:id/start：开始巡仓（pending / in_progress -> in_progress）。
func (h *Handler) Start(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.Start(c.Request.Context(), id)
		respond(c, v, err)
	}
}

// Finish POST /patrols/:id/finish：完成巡仓，写结论并把随行检查项落库。
func (h *Handler) Finish(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f FinishForm
	// 允许空请求体（只写 finished_at），有 body 时才解析。
	if c.Request != nil && c.Request.ContentLength != 0 {
		if !response.BindJSON(c, &f) {
			return
		}
	}
	v, err := h.svc.Finish(c.Request.Context(), id, f)
	respond(c, v, err)
}

// Report POST /patrols/:id/report：异常上报，落一条检查项明细，不改任务状态。
func (h *Handler) Report(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f ItemForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Report(c.Request.Context(), id, f)
	respond(c, v, err)
}

// Items GET /patrols/:id/items：某任务下的检查项明细列表。
func (h *Handler) Items(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.Items(c.Request.Context(), id)
		respond(c, v, err)
	}
}
