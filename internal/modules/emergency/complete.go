package emergency

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Complete 登记一次演练 / 培训完成：写入完成时间。
func (s *Service) Complete(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	m.ActualAt = &now
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Complete POST /emergencies/:id/complete。
func (h *Handler) Complete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Complete(c.Request.Context(), id)
	respond(c, v, err)
}
