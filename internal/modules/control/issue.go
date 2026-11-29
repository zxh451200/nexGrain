package control

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Issue 登记一条控制指令的下发（P0/P1 只登记与判定，绝不真正下发设备）：
// 读记录 → 安全联锁校验 → 置 status="issued"、decided_at=now，并在**同一事务**内入队一条待下发的
// 下发任务（表 control_task），避免出现「已登记但无下发任务」的孤儿指令。
func (s *Service) Issue(ctx context.Context, id idgen.ID, gassing bool) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := Interlock(m.Action, gassing); err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg(err.Error())
	}
	now := time.Now()
	m.Status = "issued"
	m.DecidedAt = &now
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		task := newTask(m)
		return tx.Create(&task).Error
	})
	if err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Issue POST /controls/:id/issue，请求体可选 {"gassing":true}：true 表示该仓当前处于熏蒸期间。
// 未处于熏蒸时（缺省）危险动作不会被联锁拦截；联锁命中时返回 400。
func (h *Handler) Issue(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		Gassing bool `json:"gassing"`
	}
	if c.Request.ContentLength > 0 {
		if !response.BindJSON(c, &body) {
			return
		}
	}
	v, err := h.svc.Issue(c.Request.Context(), id, body.Gassing)
	respond(c, v, err)
}
