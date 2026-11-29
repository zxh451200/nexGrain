package energy

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Service 是能耗记录的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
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

func toView(m *Energy) View {
	return View{
		ID:          m.ID,
		Warehouse:   m.Warehouse,
		Meter:       m.Meter,
		Kind:        m.Kind,
		Value:       m.Value,
		Unit:        m.Unit,
		PeriodStart: m.PeriodStart,
		PeriodEnd:   m.PeriodEnd,
		Cost:        m.Cost,
		Remark:      m.Remark,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

// apply 把请求体写到模型上：归一能耗类型、默认单位取该类型的归一单位、校验日期先后。
func (f Form) apply(m *Energy) error {
	kind := normKind(f.Kind)
	if !isKnownKind(kind) {
		return badReq("invalid kind")
	}
	m.Warehouse = strings.TrimSpace(f.Warehouse)
	m.Meter = strings.TrimSpace(f.Meter)
	m.Kind = kind
	m.Value = f.Value
	unit := strings.TrimSpace(f.Unit)
	if unit == "" {
		unit = canonicalUnit(kind)
	}
	m.Unit = unit
	start, err := parseTime(f.PeriodStart)
	if err != nil {
		return badReq("invalid periodStart")
	}
	end, err := parseTime(f.PeriodEnd)
	if err != nil {
		return badReq("invalid periodEnd")
	}
	if start != nil && end != nil && end.Before(*start) {
		return badReq("periodEnd must not be before periodStart")
	}
	m.PeriodStart = start
	m.PeriodEnd = end
	m.Cost = f.Cost
	m.Remark = strings.TrimSpace(f.Remark)
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Energy, error) {
	var m Energy
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// listQuery 按关键字 + 类型 / 仓房 / 日期范围构造查询（每批重新构造，避免条件叠加）。
func (s *Service) listQuery(ctx context.Context, q ListQuery) *gorm.DB {
	base := s.db.WithContext(ctx).Model(&Energy{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(warehouse LIKE ? OR meter LIKE ? OR remark LIKE ?)", like, like, like)
	}
	if k := normKind(q.Kind); k != "" {
		base = base.Where("kind = ?", k)
	}
	if w := strings.TrimSpace(q.Warehouse); w != "" {
		base = base.Where("warehouse = ?", w)
	}
	start, end := dayBounds(q.From, q.To)
	if start != nil {
		base = base.Where("period_start >= ?", *start)
	}
	if end != nil {
		base = base.Where("period_start < ?", *end)
	}
	return base
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.listQuery(ctx, q).Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Energy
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
	var m Energy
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
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Energy{}).Error
}
