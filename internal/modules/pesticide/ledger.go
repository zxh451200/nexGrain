// package pesticide：药剂流转台账。每次流转（issue/return/scrap）在 Flow 的同一事务内
// 落一条 pesticide_ledger，供按药剂查询完整流转历史（入库 / 领用 / 库存 / 回收 / 废弃）。
package pesticide

import (
	"context"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/database"
	"nextgrain--git/pkg/idgen"
)

// Ledger 对应表 pesticide_ledger（业务表，非 sys_ / plg_ 前缀）。
type Ledger struct {
	database.TenantModel
	PesticideID idgen.ID  `gorm:"column:pesticide_id"`
	Name        string    `gorm:"column:name"`
	BatchNo     string    `gorm:"column:batch_no"`
	FromState   string    `gorm:"column:from_state"`
	ToState     string    `gorm:"column:to_state"`
	Action      string    `gorm:"column:action"`
	Submitter   string    `gorm:"column:submitter"`
	Reviewer    string    `gorm:"column:reviewer"`
	Approved    bool      `gorm:"column:approved"`
	OccurredAt  time.Time `gorm:"column:occurred_at"`
}

func (Ledger) TableName() string { return "pesticide_ledger" }

// LedgerView 是台账接口返回的表示（ID 一律是字符串）。
type LedgerView struct {
	ID          idgen.ID  `json:"id"`
	PesticideID idgen.ID  `json:"pesticideId"`
	Name        string    `json:"name"`
	BatchNo     string    `json:"batchNo"`
	FromState   string    `json:"fromState"`
	ToState     string    `json:"toState"`
	Action      string    `json:"action"`
	Submitter   string    `json:"submitter"`
	Reviewer    string    `json:"reviewer"`
	Approved    bool      `json:"approved"`
	OccurredAt  time.Time `json:"occurredAt"`
}

func toLedgerView(m *Ledger) LedgerView {
	return LedgerView{
		ID:          m.ID,
		PesticideID: m.PesticideID,
		Name:        m.Name,
		BatchNo:     m.BatchNo,
		FromState:   m.FromState,
		ToState:     m.ToState,
		Action:      m.Action,
		Submitter:   m.Submitter,
		Reviewer:    m.Reviewer,
		Approved:    m.Approved,
		OccurredAt:  m.OccurredAt,
	}
}

// ListLedger 按发生时间升序返回某药剂的流转台账；租户隔离由 TenantModel 自动追加。
func (s *Service) ListLedger(ctx context.Context, pesticideID idgen.ID) ([]LedgerView, error) {
	var rows []Ledger
	err := s.db.WithContext(ctx).
		Where("pesticide_id = ?", int64(pesticideID)).
		Order("occurred_at ASC, id ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]LedgerView, len(rows))
	for i := range rows {
		out[i] = toLedgerView(&rows[i])
	}
	return out, nil
}

// appendLedger 在 Flow 的事务内插入一条台账：from_state 取流转前状态，to_state 取流转后状态。
func appendLedger(ctx context.Context, tx *gorm.DB, m *Pesticide, action, next, submitter, reviewer string, approved bool) error {
	from := m.Action
	if from == "" {
		from = "in_stock"
	}
	row := Ledger{
		PesticideID: m.ID,
		Name:        m.Name,
		BatchNo:     m.BatchNo,
		FromState:   from,
		ToState:     next,
		Action:      action,
		Submitter:   submitter,
		Reviewer:    reviewer,
		Approved:    approved,
		OccurredAt:  time.Now(),
	}
	return tx.WithContext(ctx).Create(&row).Error
}
