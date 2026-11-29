package quantity

import (
	"context"
	"math"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Compare 计算账实偏差（实测 - 账面）并判断是否疑似擅自动用：
// 偏差绝对值超过账面量的 tolerance 比例即判定异常。
func Compare(book, measured, tolerance float64) (deviation float64, abnormal bool) {
	deviation = measured - book
	if book <= 0 || tolerance < 0 {
		return deviation, false
	}
	return deviation, math.Abs(deviation)/book > tolerance
}

// Check 对一条数量监测记录做账实比对，回写偏差与状态。
func (s *Service) Check(ctx context.Context, id idgen.ID, tolerance float64) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	deviation, abnormal := Compare(m.BookQty, m.MeasuredQty, tolerance)
	m.Deviation = deviation
	if abnormal {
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

// Check POST /quantities/:id/check，请求体可选 {"tolerance":0.02}（缺省 2%）。
func (h *Handler) Check(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	tol := 0.02
	var body struct {
		Tolerance *float64 `json:"tolerance"`
	}
	if c.Request.ContentLength > 0 {
		if !response.BindJSON(c, &body) {
			return
		}
		if body.Tolerance != nil && *body.Tolerance > 0 {
			tol = *body.Tolerance
		}
	}
	v, err := h.svc.Check(c.Request.Context(), id, tol)
	respond(c, v, err)
}
