package pesticide

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/auth"
	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/pkg/idgen"
)

// Next 是药剂全生命周期的状态机：cur 是当前状态（存于 Pesticide.Action），
// in_stock --issue--> issued；issued --return--> in_stock；issued --scrap--> scrapped。
// 非法动作返回错误。
func Next(cur, action string) (string, error) {
	if cur == "" {
		cur = "in_stock"
	}
	switch action {
	case "issue":
		if cur == "in_stock" {
			return "issued", nil
		}
	case "return":
		if cur == "issued" {
			return "in_stock", nil
		}
	case "scrap":
		if cur == "issued" {
			return "scrapped", nil
		}
	}
	return "", badReq("非法的药剂流转动作: " + action)
}

// FlowDoc 是药剂流转的留痕报文，作为内容落 edoc 防篡改哈希链（197 号「电子单证防篡改 + 留痕」）。
type FlowDoc struct {
	PesticideID string `json:"pesticideId"`
	Name        string `json:"name"`
	BatchNo     string `json:"batchNo"`
	From        string `json:"from"`
	To          string `json:"to"`
	Action      string `json:"action"`
	Submitter   string `json:"submitter,omitempty"`
	Reviewer    string `json:"reviewer,omitempty"`
	Approved    bool   `json:"approved"`
}

func flowDoc(m *Pesticide, action, next, submitter, reviewer string, approved bool) ([]byte, error) {
	from := m.Action
	if from == "" {
		from = "in_stock"
	}
	return json.Marshal(FlowDoc{
		PesticideID: m.ID.String(),
		Name:        m.Name,
		BatchNo:     m.BatchNo,
		From:        from,
		To:          next,
		Action:      action,
		Submitter:   submitter,
		Reviewer:    reviewer,
		Approved:    approved,
	})
}

// Flow 推进一条药剂的流转状态；请求体可选带 reviewer 与 approved 表示关键环节双人复核：
// 一旦提供，提交人取当前登录用户，必须满足 edoc.Review.Valid()（两人不同且复核通过），否则报 badReq。
// 每次成功流转都会用 edoc.Append 落一条药剂单摘要（哈希链）留痕。
func (s *Service) Flow(ctx context.Context, id idgen.ID, action, reviewer string, approved bool) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	submitter := ""
	if cl := auth.ClaimsFromContext(ctx); cl != nil {
		submitter = cl.Username
	}
	if reviewer != "" || approved {
		if !(edoc.Review{Submitter: submitter, Reviewer: reviewer, Approved: approved}).Valid() {
			return nil, badReq("双人复核未通过：提交人与复核人须为不同账号且复核通过")
		}
	}
	next, err := Next(m.Action, action)
	if err != nil {
		return nil, err
	}
	payload, err := flowDoc(m, action, next, submitter, reviewer, approved)
	if err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, e := edoc.Append(ctx, tx, "pesticide", m.ID.String(), payload, nil); e != nil {
			return e
		}
		if e := appendLedger(ctx, tx, m, action, next, submitter, reviewer, approved); e != nil {
			return e
		}
		m.Action = next
		return tx.Save(m).Error
	}); err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Flow POST /pesticides/:id/flow，body {"action":"issue|return|scrap","reviewer":"可选","approved":可选}。
func (h *Handler) Flow(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		Action   string `json:"action" binding:"required"`
		Reviewer string `json:"reviewer"`
		Approved bool   `json:"approved"`
	}
	if !response.BindJSON(c, &body) {
		return
	}
	v, err := h.svc.Flow(c.Request.Context(), id, strings.TrimSpace(body.Action), strings.TrimSpace(body.Reviewer), body.Approved)
	respond(c, v, err)
}
