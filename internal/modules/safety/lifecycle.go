package safety

import (
	"context"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Close 闭环一条安全生产记录：状态置为 closed。
// 守卫：已闭环幂等返回；已审批通过的记录不可回退闭环（197 号闭环不可逆）。
func (s *Service) Close(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	switch m.Status {
	case "closed":
		v := toView(m)
		return &v, nil
	case "approved":
		return nil, badReq("已审批通过的安全记录不可再闭环")
	}
	m.Status = "closed"
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Approve 审批通过一条安全生产记录：状态置为 approved。
// 守卫：已审批通过幂等返回（须先闭环再审批为推荐流程，但此处允许直接审批以兼容整改类事项）。
func (s *Service) Approve(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Status == "approved" {
		v := toView(m)
		return &v, nil
	}
	m.Status = "approved"
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Close POST /safeties/:id/close
func (h *Handler) Close(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Close(c.Request.Context(), id)
	respond(c, v, err)
}

// Approve POST /safeties/:id/approve
func (h *Handler) Approve(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Approve(c.Request.Context(), id)
	respond(c, v, err)
}
