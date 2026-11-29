package workflow

import (
	"context"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Engine 是审批引擎抽象：只负责根据当前状态与动作决定下一个状态。
// P0 用内置状态机 StateEngine；后续可替换为嵌入式 BPMN 引擎（lib-bpmn-engine / GFlow）而不改上层。
type Engine interface {
	Next(current, action string) (string, error)
}

// StateEngine 是 P0 的内置审批状态机：draft -> pending -> approved / rejected。
type StateEngine struct{}

// Next 计算下一状态；非法动作返回错误。
func (StateEngine) Next(current, action string) (string, error) {
	if current == "" {
		current = "draft"
	}
	switch action {
	case "submit":
		if current == "draft" {
			return "pending", nil
		}
	case "approve":
		if current == "pending" {
			return "approved", nil
		}
	case "reject":
		if current == "pending" {
			return "rejected", nil
		}
	case "withdraw":
		if current == "pending" {
			return "draft", nil
		}
	}
	return "", badReq("非法的审批动作: " + action)
}

// Transition 推进一条审批实例的状态。
func (s *Service) Transition(ctx context.Context, id idgen.ID, action string) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	next, err := StateEngine{}.Next(m.Status, action)
	if err != nil {
		return nil, err
	}
	m.Status = next
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

func (h *Handler) doAction(c *gin.Context, action string) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Transition(c.Request.Context(), id, action)
	respond(c, v, err)
}

// Submit POST /workflows/:id/submit。
func (h *Handler) Submit(c *gin.Context) { h.doAction(c, "submit") }

// Approve POST /workflows/:id/approve。
func (h *Handler) Approve(c *gin.Context) { h.doAction(c, "approve") }

// Reject POST /workflows/:id/reject。
func (h *Handler) Reject(c *gin.Context) { h.doAction(c, "reject") }
