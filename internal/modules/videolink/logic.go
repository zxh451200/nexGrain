package videolink

import (
	"context"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Check 巡检一条视频联网对接记录：在线率低于 95% 判为 abnormal，否则 normal，并回写状态。
func (s *Service) Check(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.OnlineRate < 95 {
		m.Status = "abnormal"
	} else {
		m.Status = "normal"
	}
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Check POST /videolinks/:id/check，无请求体。
func (h *Handler) Check(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Check(c.Request.Context(), id)
	respond(c, v, err)
}
