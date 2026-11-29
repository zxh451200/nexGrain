package report

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Generate 生成报表：状态推进为 generated 并记录生成时间，返回最新视图。
func (s *Service) Generate(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	m.Status = "generated"
	m.GeneratedAt = &now
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Generate POST /reports/:id/generate：生成报表（请求体可空）。
func (h *Handler) Generate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Generate(c.Request.Context(), id)
	respond(c, v, err)
}
