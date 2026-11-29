package masterdata

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/auth"
	"nextgrain--git/pkg/idgen"
)

// nextStatus 是主数据编码变更的状态机：cur 为空视为 draft。
// approve: draft→approved；reject: draft→rejected；apply: approved→applied。非法动作返回错误。
func nextStatus(cur, action string) (string, error) {
	if cur == "" {
		cur = "draft"
	}
	switch action {
	case "approve":
		if cur == "draft" {
			return "approved", nil
		}
	case "reject":
		if cur == "draft" {
			return "rejected", nil
		}
	case "apply":
		if cur == "approved" {
			return "applied", nil
		}
	}
	return "", badReq("非法的变更动作: " + action)
}

// advance 取记录、按动作推进状态并落库：approve / apply 记录当前登录用户名，apply 额外写入生效时间。
func (s *Service) advance(ctx context.Context, id idgen.ID, action string) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	next, err := nextStatus(m.Status, action)
	if err != nil {
		return nil, err
	}
	if action == "approve" || action == "apply" {
		if cl := auth.ClaimsFromContext(ctx); cl != nil {
			m.Operator = cl.Username
		}
	}
	if action == "apply" {
		now := time.Now()
		m.EffectiveAt = &now
	}
	m.Status = next
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Approve POST /masterdatas/:id/approve：草稿 → 已审批。
func (s *Service) Approve(ctx context.Context, id idgen.ID) (*View, error) {
	return s.advance(ctx, id, "approve")
}

// Reject POST /masterdatas/:id/reject：草稿 → 已驳回。
func (s *Service) Reject(ctx context.Context, id idgen.ID) (*View, error) {
	return s.advance(ctx, id, "reject")
}

// Apply POST /masterdatas/:id/apply：已审批 → 已生效，并写入生效时间。
func (s *Service) Apply(ctx context.Context, id idgen.ID) (*View, error) {
	return s.advance(ctx, id, "apply")
}

// Approve POST /masterdatas/:id/approve，请求体可空。
func (h *Handler) Approve(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Approve(c.Request.Context(), id)
	respond(c, v, err)
}

// Reject POST /masterdatas/:id/reject，请求体可空。
func (h *Handler) Reject(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Reject(c.Request.Context(), id)
	respond(c, v, err)
}

// Apply POST /masterdatas/:id/apply，请求体可空。
func (h *Handler) Apply(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Apply(c.Request.Context(), id)
	respond(c, v, err)
}
