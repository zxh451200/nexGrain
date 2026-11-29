package control

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Service 是 Control 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
type Service struct {
	db     *gorm.DB
	strict bool
}

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// WithStrictDispatch 开关「严格下发」。默认关闭：单条下发/重试失败返回 nil error，靠 status=failed +
// next_retry_at（断点续传）表达；开启后失败在落库（置 failed、写 last_code/last_message/next_retry_at）
// 之后额外返回 502 业务错误（error.control.dispatch_failed），便于调用方/前端直接感知。
// 批量断点续传（DispatchDue / control.dispatch 任务）不受该开关影响，始终保持「单条失败不中断整批」。
func (s *Service) WithStrictDispatch(on bool) *Service {
	s.strict = on
	return s
}

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func toView(m *Control) View {
	return View{
		ID:        m.ID,
		Name:      m.Name,
		Kind:      m.Kind,
		Warehouse: m.Warehouse,
		Action:    m.Action,
		Status:    m.Status,
		Decision:  m.Decision,
		DecidedAt: m.DecidedAt,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Control) error {
	m.Name = strings.TrimSpace(f.Name)
	m.Kind = strings.TrimSpace(f.Kind)
	m.Warehouse = strings.TrimSpace(f.Warehouse)
	m.Action = strings.TrimSpace(f.Action)
	m.Status = strings.TrimSpace(f.Status)
	m.Decision = strings.TrimSpace(f.Decision)
	tDecidedAt, err := parseTime(f.DecidedAt)
	if err != nil {
		return badReq("invalid decidedAt")
	}
	m.DecidedAt = tDecidedAt
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Control, error) {
	var m Control
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Control{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(name LIKE ? OR kind LIKE ? OR warehouse LIKE ? OR action LIKE ? OR status LIKE ? OR decision LIKE ?)", like, like, like, like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Control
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
	var m Control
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
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Control{}).Error
}
