package calib

import (
	"context"

	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Due 是一条检测记录的到期判断（只读，不落库）。
type Due struct {
	HasDue bool `json:"hasDue"`

	DaysLeft int `json:"daysLeft"`

	Overdue bool `json:"overdue"`
}

// Due 计算距下次到期天数与是否逾期（只读，不落库）。
func (s *Service) Due(ctx context.Context, id idgen.ID) (Due, error) {

	m, err := s.get(ctx, id)

	if err != nil {

		return Due{}, err

	}

	if m.NextDue == nil {

		return Due{HasDue: false}, nil

	}

	daysLeft := int(time.Until(*m.NextDue).Hours() / 24)

	return Due{HasDue: true, DaysLeft: daysLeft, Overdue: time.Now().After(*m.NextDue)}, nil
}

// Due GET /calibs/:id/due。
func (h *Handler) Due(c *gin.Context) {

	id, ok := paramID(c)

	if !ok {

		return

	}

	v, err := h.svc.Due(c.Request.Context(), id)

	respond(c, v, err)
}
