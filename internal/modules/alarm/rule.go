package alarm

import (
	"context"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Evaluate 是阈值报警判定：value 超过 threshold 触发，返回等级建议。
func Evaluate(value, threshold float64) (bool, string) {
	if value > threshold {
		return true, "high"
	}
	return false, "normal"
}

// SetStatus 推进报警处置状态，形成处置闭环 open -> acked -> resolved。
// 只允许按序推进（同状态幂等；不允许跳级或回退），保证「处置闭环」过程在监管口径下可追溯。
func (s *Service) SetStatus(ctx context.Context, id idgen.ID, status string) (*View, error) {
	switch status {
	case "open", "acked", "resolved":
	default:
		return nil, badReq("非法的处置状态: " + status)
	}
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkTransition(m.Status, status); err != nil {
		return nil, err
	}
	m.Status = status
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// checkTransition 校验处置状态流转：同状态幂等；只允许 open -> acked -> resolved 逐级推进，
// 空状态（历史数据）视为 open。跳级（open → resolved）或回退一律拒绝。
func checkTransition(from, to string) error {
	if from == "" {
		from = "open"
	}
	if from == to {
		return nil
	}
	if (from == "open" && to == "acked") || (from == "acked" && to == "resolved") {
		return nil
	}
	return badReq("处置状态只能按 open → acked → resolved 逐级推进，当前 " + from + " 不能改为 " + to)
}

// SetStatus POST /alarms/:id/status，请求体 {"status":"acked"}。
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
