package stock

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Lifecycle 是库存的储存年限与超期判断（3 年以上视为超期，需轮换）。
type Lifecycle struct {
	Years   int  `json:"years"`
	Overdue bool `json:"overdue"`
}

// Lifecycle 计算一条库存记录的储存年限与是否超期（只读，不落库）。
func (s *Service) Lifecycle(ctx context.Context, id idgen.ID) (Lifecycle, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return Lifecycle{}, err
	}
	if m.InDate == nil {
		return Lifecycle{Years: 0, Overdue: false}, nil
	}
	years := int(time.Since(*m.InDate).Hours() / (24 * 365))
	if years < 0 {
		years = 0
	}
	return Lifecycle{Years: years, Overdue: years > 3}, nil
}

// Lifecycle GET /stocks/:id/lifecycle。
func (h *Handler) Lifecycle(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Lifecycle(c.Request.Context(), id)
	respond(c, v, err)
}
