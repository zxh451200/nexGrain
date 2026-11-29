package workflow

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/bpmn"
	"nextgrain--git/pkg/idgen"
)

// actorOf 取当前操作者标识：优先用户名，其次用户 ID（流程定义的审批人按用户名配置）。
func actorOf(c *gin.Context) string {
	if cl := auth.ClaimsFrom(c); cl != nil {
		if u := strings.TrimSpace(cl.Username); u != "" {
			return u
		}
		if cl.UserID != 0 {
			return cl.UserID.String()
		}
	}
	return "system"
}

// ---------- 流程定义 ----------

// DefList GET /wf-defs
func (h *Handler) DefList(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: map[string]any{}, Page: page, PageSize: size}
	list, total, err := h.svc.DefList(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// DefGet GET /wf-defs/:id
func (h *Handler) DefGet(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.DefGet(c.Request.Context(), id)
		respond(c, v, err)
	}
}

func (h *Handler) defSave(c *gin.Context, id idgen.ID) {
	var f DefForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.DefSave(c.Request.Context(), id, f)
	respond(c, v, err)
}

// DefCreate POST /wf-defs
func (h *Handler) DefCreate(c *gin.Context) { h.defSave(c, 0) }

// DefUpdate PUT /wf-defs/:id
func (h *Handler) DefUpdate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.defSave(c, id)
	}
}

// DefDelete DELETE /wf-defs/:id
func (h *Handler) DefDelete(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, nil, h.svc.DefDelete(c.Request.Context(), id))
	}
}

// DefValidate POST /wf-defs/validate：只校验不落库（供前端「校验」按钮）。
func (h *Handler) DefValidate(c *gin.Context) {
	var f struct {
		Definition bpmn.Definition `json:"definition"`
	}
	if !response.BindJSON(c, &f) {
		return
	}
	errs := bpmn.Validate(f.Definition)
	if errs == nil {
		errs = []string{}
	}
	response.OK(c, gin.H{"valid": len(errs) == 0, "errors": errs})
}

// DefTemplates GET /wf-templates：返回内置流程定义模板（不落库，供「新增」时套用）。
func (h *Handler) DefTemplates(c *gin.Context) {
	response.OK(c, templateDefinitions())
}

// ---------- 流程实例 ----------

// InstList GET /wf-insts
func (h *Handler) InstList(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		filters["status"] = st
	}
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: filters, Page: page, PageSize: size}
	list, total, err := h.svc.InstList(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// InstGet GET /wf-insts/:id
func (h *Handler) InstGet(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.InstGet(c.Request.Context(), id)
		respond(c, v, err)
	}
}

// InstStart POST /wf-insts
func (h *Handler) InstStart(c *gin.Context) {
	var f InstForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.InstStart(c.Request.Context(), f, actorOf(c))
	respond(c, v, err)
}

// instAction 是审批动作的公共包装：解析 id 与（可选）请求体后交给业务层。
func (h *Handler) instAction(c *gin.Context, fn func(ctx context.Context, id idgen.ID, actor string, f ActionForm) (*InstView, error)) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f ActionForm
	if c.Request.ContentLength != 0 {
		_ = c.ShouldBindJSON(&f)
	}
	f.Comment = strings.TrimSpace(f.Comment)
	f.Approver = strings.TrimSpace(f.Approver)
	f.ToNode = strings.TrimSpace(f.ToNode)
	v, err := fn(c.Request.Context(), id, actorOf(c), f)
	respond(c, v, err)
}

// InstApprove POST /wf-insts/:id/approve
func (h *Handler) InstApprove(c *gin.Context) {
	h.instAction(c, func(ctx context.Context, id idgen.ID, actor string, f ActionForm) (*InstView, error) {
		return h.svc.InstApprove(ctx, id, actor, f.Comment)
	})
}

// InstReject POST /wf-insts/:id/reject
func (h *Handler) InstReject(c *gin.Context) {
	h.instAction(c, func(ctx context.Context, id idgen.ID, actor string, f ActionForm) (*InstView, error) {
		return h.svc.InstReject(ctx, id, actor, f.Comment)
	})
}

// InstCountersign POST /wf-insts/:id/countersign
func (h *Handler) InstCountersign(c *gin.Context) {
	h.instAction(c, func(ctx context.Context, id idgen.ID, actor string, f ActionForm) (*InstView, error) {
		return h.svc.InstCountersign(ctx, id, actor, f.Approver, f.Comment)
	})
}

// InstRollback POST /wf-insts/:id/rollback
func (h *Handler) InstRollback(c *gin.Context) {
	h.instAction(c, func(ctx context.Context, id idgen.ID, actor string, f ActionForm) (*InstView, error) {
		return h.svc.InstRollback(ctx, id, actor, f.ToNode, f.Comment)
	})
}

// InstEscalate POST /wf-insts/:id/escalate
func (h *Handler) InstEscalate(c *gin.Context) {
	h.instAction(c, func(ctx context.Context, id idgen.ID, actor string, f ActionForm) (*InstView, error) {
		return h.svc.InstEscalate(ctx, id, actor, f.Comment)
	})
}
