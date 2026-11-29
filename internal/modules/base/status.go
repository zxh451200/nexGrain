package base

import (
	"context"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// SetStatus 启用 / 停用库房：仅接受 enabled 或 disabled。
func (s *Service) SetStatus(ctx context.Context, id idgen.ID, status string) (*View, error) {
	switch status {
	case "enabled", "disabled":
	default:
		return nil, badReq("非法的库房状态: " + status)
	}
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	m.Status = status
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// SetStatus POST /bases/:id/status，请求体 {"status":"enabled"}。
func (h *Handler) SetStatus(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status" binding:"required"`
	}
	if !response.BindJSON(c, &body) {
		return
	}
	v, err := h.svc.SetStatus(c.Request.Context(), id, body.Status)
	respond(c, v, err)
}
