package kb

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/aigate"
	"nextgrain--git/pkg/idgen"
)

// Service 是 Kb 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
type Service struct {
	db *gorm.DB
	ai *aigate.Gateway // AI 网关；CRUD 不需要，装配时（Register）注入
}

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// newServiceWithAI 供装配与测试：一次把 DB 与 AI 网关接好。
func newServiceWithAI(db *gorm.DB, ai *aigate.Gateway) *Service { return &Service{db: db, ai: ai} }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func toView(m *Kb) View {
	return View{
		ID:        m.ID,
		Title:     m.Title,
		Category:  m.Category,
		Content:   m.Content,
		Tags:      m.Tags,
		Status:    m.Status,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Kb) error {
	m.Title = strings.TrimSpace(f.Title)
	m.Category = strings.TrimSpace(f.Category)
	m.Content = f.Content
	m.Tags = strings.TrimSpace(f.Tags)
	m.Status = strings.TrimSpace(f.Status)
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Kb, error) {
	var m Kb
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Kb{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(title LIKE ? OR category LIKE ? OR tags LIKE ? OR status LIKE ?)", like, like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Kb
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

// Save 新增（id 为 0）或修改；成功后就地重建该文档的检索片段。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form) (*View, error) {
	var m Kb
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
	if err := s.rebuildChunks(ctx, m.ID, m.Content); err != nil {
		return nil, err
	}
	v := toView(&m)
	return &v, nil
}

// Delete 删除（不存在的 ID 忽略），并清理这些文档的检索片段。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID) error {
	if len(ids) == 0 {
		return nil
	}
	db := s.db.WithContext(ctx)
	if err := db.Where("doc_id IN ?", ids64(ids)).Delete(&KbChunk{}).Error; err != nil {
		return err
	}
	return db.Where("id IN ?", ids64(ids)).Delete(&Kb{}).Error
}

// Status 返回 AI 开关 / 模型与文档、片段数量（GET /kb/status）。
func (s *Service) Status(ctx context.Context) (Status, error) {
	st := Status{}
	if s.ai != nil {
		info := s.ai.Status(ctx)
		st.Enabled = info.Enabled
		st.Model = info.Model
	}
	db := s.db.WithContext(ctx)
	if err := db.Model(&Kb{}).Count(&st.Docs).Error; err != nil {
		return st, err
	}
	if err := db.Model(&KbChunk{}).Count(&st.Chunks).Error; err != nil {
		return st, err
	}
	return st, nil
}
