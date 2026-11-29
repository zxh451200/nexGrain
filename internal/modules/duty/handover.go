package duty

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Handover 记录一次交接班：写入交接时间。
func (s *Service) Handover(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	m.HandoverAt = &now
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Handover POST /duties/:id/handover。
func (h *Handler) Handover(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Handover(c.Request.Context(), id)
	respond(c, v, err)
}
