package stockio

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Service 是 Stockio 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func toView(m *Stockio) View {
	return View{
		ID:           m.ID,
		Warehouse:    m.Warehouse,
		Variety:      m.Variety,
		Kind:         m.Kind,
		Qty:          m.Qty,
		Unit:         m.Unit,
		DocNo:        m.DocNo,
		Counterparty: m.Counterparty,
		PlanAt:       m.PlanAt,
		OccurredAt:   m.OccurredAt,
		Status:       m.Status,
		Operator:     m.Operator,
		Remark:       m.Remark,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Stockio) error {
	m.Warehouse = strings.TrimSpace(f.Warehouse)
	m.Variety = strings.TrimSpace(f.Variety)
	m.Kind = strings.TrimSpace(f.Kind)
	m.Qty = f.Qty
	m.Unit = strings.TrimSpace(f.Unit)
	m.DocNo = strings.TrimSpace(f.DocNo)
	m.Counterparty = strings.TrimSpace(f.Counterparty)
	tPlanAt, err := parseTime(f.PlanAt)
	if err != nil {
		return badReq("invalid planAt")
	}
	m.PlanAt = tPlanAt
	tOccurredAt, err := parseTime(f.OccurredAt)
	if err != nil {
		return badReq("invalid occurredAt")
	}
	m.OccurredAt = tOccurredAt
	if err := validateKind(m.Kind); err != nil {
		return err
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		normalized, err := normalizeStatus(st)
		if err != nil {
			return err
		}
		m.Status = normalized
	} else if m.Status == "" {
		m.Status = StatusDraft
	}
	m.Operator = strings.TrimSpace(f.Operator)
	m.Remark = f.Remark
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Stockio, error) {
	var m Stockio
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Stockio{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(warehouse LIKE ? OR variety LIKE ? OR kind LIKE ? OR unit LIKE ? OR doc_no LIKE ? OR counterparty LIKE ? OR status LIKE ? OR operator LIKE ?)", like, like, like, like, like, like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Stockio
	err := base.Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]View, len(rows))
	for i := range rows {
		out[i] = toView(&rows[i])
	}
	return out, total, nil
}

// Get 返回详情。
func (s *Service) Get(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Save 新增（id 为 0）或修改。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form) (*View, error) {
	var m Stockio
	if id != 0 {
		cur, err := s.get(ctx, id)
		if err != nil {
			return nil, err
		}
		m = *cur
	}
	if err := f.apply(&m); err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	} else if err := db.Save(&m).Error; err != nil {
		return nil, err
	}
	v := toView(&m)
	return &v, nil
}

// Delete 删除（不存在的 ID 忽略）。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Stockio{}).Error
}
