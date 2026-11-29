package report

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Service 是 Report 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
type Service struct {
	db      *gorm.DB
	columns ColumnLister
}

func NewService(db *gorm.DB) *Service {
	s := &Service{db: db}
	s.columns = s.migratorColumns
	return s
}

// ColumnLister 抽象「读取某张表的列名」：默认用 GORM 迁移器（跨引擎、不写死列名），
// 便于单测注入与将来按引擎替换实现（如达梦 DM8）。
type ColumnLister func(ctx context.Context, table string) ([]string, error)

// WithColumnLister 替换列名读取实现（nil 时保持不变）。
func (s *Service) WithColumnLister(l ColumnLister) *Service {
	if l != nil {
		s.columns = l
	}
	return s
}

// migratorColumns 用 GORM 迁移器从当前连接的库读取列名（mysql/mariadb/postgres 一致，不缓存）。
func (s *Service) migratorColumns(ctx context.Context, table string) ([]string, error) {
	cts, err := s.db.WithContext(ctx).Migrator().ColumnTypes(table)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(cts))
	for _, c := range cts {
		out = append(out, c.Name())
	}
	return out, nil
}

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func toView(m *Report) View {
	return View{
		ID:          m.ID,
		Title:       m.Title,
		Kind:        m.Kind,
		Period:      m.Period,
		Status:      m.Status,
		GeneratedAt: m.GeneratedAt,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Report) error {
	m.Title = strings.TrimSpace(f.Title)
	m.Kind = strings.TrimSpace(f.Kind)
	m.Period = strings.TrimSpace(f.Period)
	m.Status = strings.TrimSpace(f.Status)
	tGeneratedAt, err := parseTime(f.GeneratedAt)
	if err != nil {
		return badReq("invalid generatedAt")
	}
	m.GeneratedAt = tGeneratedAt
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Report, error) {
	var m Report
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Report{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(title LIKE ? OR kind LIKE ? OR period LIKE ? OR status LIKE ?)", like, like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Report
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
	var m Report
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
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Report{}).Error
}
