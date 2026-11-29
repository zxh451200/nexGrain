package regreport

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

// List GET /regreports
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

// Get GET /regreports/:id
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

// Create POST /regreports
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /regreports/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /regreports/:id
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

// DeleteBatch DELETE /regreports?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// Validate POST /regreports/interfaces/:number/validate：按官方接口字段表预检一批待上报记录
// （只读：不落库、不写审计）。请求体 { "version": "2020"|"2022"|"", "data": [ ... ] }；
// 编号不在内置目录中时 404（error.not_found）。问题清单见 ValidateResult。
func (h *Handler) Validate(c *gin.Context) {
	var body struct {
		Version string   `json:"version"`
		Data    []Record `json:"data"`
	}
	if !response.BindJSON(c, &body) {
		return
	}
	res, err := ValidateRecords(c.Param("number"), body.Version, body.Data)
	if err != nil {
		response.Fail(c, response.NotFound("error.not_found"))
		return
	}
	response.OK(c, res)
}

// ValidateRules GET /regreports/interfaces/validate-rules：返回上报预检的全部问题码与说明（只读，不落库、不写审计）。
func (h *Handler) ValidateRules(c *gin.Context) {
	response.OK(c, gin.H{"rules": ValidateRules()})
}

// Uploaders GET /regreports/uploaders：返回可用的上报传输实现（uploaders）与身份签名器（signers）名列表。
func (h *Handler) Uploaders(c *gin.Context) {
	response.OK(c, gin.H{"uploaders": Names(), "signers": SignerNames()})
}

// Retry POST /regreports/:id/retry：重发一条记录（failed 重试；sent 幂等）。
func (h *Handler) Retry(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, seal, err := h.svc.Retry(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"report": v, "seal": seal})
}
