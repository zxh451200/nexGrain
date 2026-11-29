package stockio

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// 出入库 / 轮换作业单据的状态机与口径：
//   draft（草稿）--confirm--> done（已完成）
//   draft（草稿）--cancel---> canceled（已作废）
// 单据类型 kind：in 入库 / out 出库 / rotate 轮换 / transfer 倒仓（移库）。
// 只读口径接口 GET /stockios/spec 返回可枚举值与状态迁移说明。

// 单据类型取值。
const (
	KindIn       = "in"
	KindOut      = "out"
	KindRotate   = "rotate"
	KindTransfer = "transfer"
)

// 单据状态取值。
const (
	StatusDraft    = "draft"
	StatusDone     = "done"
	StatusCanceled = "canceled"
)

var validKinds = map[string]bool{KindIn: true, KindOut: true, KindRotate: true, KindTransfer: true}
var validStatuses = map[string]bool{StatusDraft: true, StatusDone: true, StatusCanceled: true}

// normalizeStatus 空值默认 draft，并校验取值合法。
func normalizeStatus(s string) (string, error) {
	if s == "" {
		return StatusDraft, nil
	}
	if !validStatuses[s] {
		return "", badReq("invalid status")
	}
	return s, nil
}

// validateKind 校验单据类型：必须为 in / out / rotate / transfer 之一。
func validateKind(k string) error {
	if !validKinds[k] {
		return badReq("invalid kind")
	}
	return nil
}

// Spec GET /stockios/spec：单据类型 / 状态与迁移口径（只读，不落库、不写审计）。
func (h *Handler) Spec(c *gin.Context) {
	response.OK(c, gin.H{
		"kinds": []gin.H{
			{"value": KindIn, "label": "入库"},
			{"value": KindOut, "label": "出库"},
			{"value": KindRotate, "label": "轮换"},
			{"value": KindTransfer, "label": "倒仓"},
		},
		"statuses": []gin.H{
			{"value": StatusDraft, "label": "草稿", "final": false},
			{"value": StatusDone, "label": "已完成", "final": true},
			{"value": StatusCanceled, "label": "已作废", "final": true},
		},
		"transitions": []gin.H{
			{"from": StatusDraft, "to": StatusDone, "action": "confirm", "label": "确认出入库"},
			{"from": StatusDraft, "to": StatusCanceled, "action": "cancel", "label": "作废"},
		},
		"locked": "仅草稿可确认 / 作废；已完成、已作废为终态，不可再迁移。",
	})
}

// transition 在草稿态执行一次迁移并落库；来源状态不符返回 400。
// 确认（-> done）时若实际发生时间为空则写当前时间。
func (s *Service) transition(ctx context.Context, id idgen.ID, from, to string) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Status != from {
		return nil, badReq("only draft can be " + to)
	}
	m.Status = to
	if to == StatusDone && m.OccurredAt == nil {
		now := time.Now()
		m.OccurredAt = &now
	}
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Confirm POST /stockios/:id/confirm：草稿 -> 已完成（写实际发生时间）。
func (h *Handler) Confirm(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.transition(c.Request.Context(), id, StatusDraft, StatusDone)
	respond(c, v, err)
}

// Cancel POST /stockios/:id/cancel：草稿 -> 已作废。
func (h *Handler) Cancel(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.transition(c.Request.Context(), id, StatusDraft, StatusCanceled)
	respond(c, v, err)
}
