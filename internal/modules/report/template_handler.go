package report

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// parseBoolQuery 解析 enabled 查询参数：空 / 非法返回 nil（不加筛选）。
func parseBoolQuery(s string) *bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true":
		v := true
		return &v
	case "0", "false":
		v := false
		return &v
	default:
		return nil
	}
}

// ListTemplates GET /report-templates
func (h *Handler) ListTemplates(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := TemplateQuery{
		Keyword:    strings.TrimSpace(c.Query("keyword")),
		ReportKind: strings.TrimSpace(c.Query("reportKind")),
		Enabled:    parseBoolQuery(c.Query("enabled")),
		Page:       page,
		PageSize:   size,
	}
	list, total, err := h.svc.ListTemplates(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Sources GET /report-templates/sources
// 列出表样取数可用的内置数据源（mapping_json 根键 _source 的可选值），供前端下拉选择。
func (h *Handler) Sources(c *gin.Context) {
	response.OK(c, gin.H{"default": templateSourceDefault, "sources": TemplateSources()})
}

// SourceColumns GET /report-templates/sources/:name/columns
// 返回该数据源在当前库中的真实列名，供前端「字段映射」做提示 / 自动补全；未知源名 400。
func (h *Handler) SourceColumns(c *gin.Context) {
	name := strings.TrimSpace(c.Param("name"))
	cols, err := h.svc.SourceColumns(c.Request.Context(), name)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"source":  name,
		"table":   templateRowSources[name].Table,
		"columns": cols,
		"rowNo":   true, // 通用列：序号（自 1），任何源都可映射
	})
}

// GetTemplate GET /report-templates/:id
func (h *Handler) GetTemplate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.GetTemplate(c.Request.Context(), id)
		respond(c, v, err)
	}
}

func (h *Handler) saveTemplate(c *gin.Context, id idgen.ID) {
	var f TemplateForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveTemplate(c.Request.Context(), id, f)
	respond(c, v, err)
}

// CreateTemplate POST /report-templates
func (h *Handler) CreateTemplate(c *gin.Context) { h.saveTemplate(c, 0) }

// UpdateTemplate PUT /report-templates/:id
func (h *Handler) UpdateTemplate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.saveTemplate(c, id)
	}
}

// DeleteTemplate DELETE /report-templates/:id
func (h *Handler) DeleteTemplate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, nil, h.svc.DeleteTemplates(c.Request.Context(), []idgen.ID{id}))
	}
}

// DeleteTemplates DELETE /report-templates?ids=1,2,3
func (h *Handler) DeleteTemplates(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeleteTemplates(c.Request.Context(), ids))
}

// ExportTemplateCSV GET /report-templates/:id/export-csv?period=YYYY-MM
// 按模板 columns_json 生成表头 + 「内置 report 台账取数」数据行（period 可空，按需过滤）的 CSV 附件（含 UTF-8 BOM）。
// 表样真实列与官方取数口径仍待甲方提供。
func (h *Handler) ExportTemplateCSV(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	filename, content, err := h.svc.TemplateCSV(c.Request.Context(), id, c.Query("period"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(content))
}

// PreviewTemplate POST /report-templates/:id/preview
// 请求体可空：{"period":"YYYY-MM","limit":20}；period 为空则不加期间过滤，limit 缺省 20、上限 200。
func (h *Handler) PreviewTemplate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		Period string `json:"period"`
		Limit  int    `json:"limit"`
	}
	_ = c.ShouldBindJSON(&body) // 允许空请求体：解析失败即用缺省值
	p, err := h.svc.PreviewTemplate(c.Request.Context(), id, body.Period, body.Limit)
	respond(c, p, err)
}
