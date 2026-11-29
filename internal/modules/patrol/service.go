package patrol

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// Service 是巡仓任务的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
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

func toView(m *Patrol) View {
	return View{
		ID:          m.ID,
		Warehouse:   m.Warehouse,
		Route:       m.Route,
		Assignee:    m.Assignee,
		Status:      m.Status,
		ScheduledAt: m.ScheduledAt,
		StartedAt:   m.StartedAt,
		FinishedAt:  m.FinishedAt,
		Findings:    m.Findings,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

func toItemView(m *PatrolItem) ItemView {
	return ItemView{
		ID:        m.ID,
		PatrolID:  m.PatrolID,
		Point:     m.Point,
		Item:      m.Item,
		Result:    m.Result,
		Remark:    m.Remark,
		Images:    rawJSON(m.Images),
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Patrol) error {
	m.Warehouse = strings.TrimSpace(f.Warehouse)
	m.Route = strings.TrimSpace(f.Route)
	m.Assignee = strings.TrimSpace(f.Assignee)
	scheduledAt, err := parseTime(f.ScheduledAt)
	if err != nil {
		return badReq("invalid scheduledAt")
	}
	m.ScheduledAt = scheduledAt
	return nil
}

// modelOf 把上报 / 完成明细的请求体规整成模型（挂到给定任务下）。
func (f ItemForm) modelOf(patrolID idgen.ID) PatrolItem {
	return PatrolItem{
		PatrolID: patrolID,
		Point:    strings.TrimSpace(f.Point),
		Item:     strings.TrimSpace(f.Item),
		Result:   strings.TrimSpace(f.Result),
		Remark:   strings.TrimSpace(f.Remark),
		Images:   jsonText(f.Images),
	}
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Patrol, error) {
	var m Patrol
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与状态筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Patrol{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(warehouse LIKE ? OR route LIKE ? OR assignee LIKE ? OR status LIKE ?)", like, like, like, like)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		base = base.Where("status = ?", st)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Patrol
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

// Save 新增（id 为 0）或修改；新增默认置为待执行（pending）。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form) (*View, error) {
	var m Patrol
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
	if id == 0 && !IsValidStatus(m.Status) {
		m.Status = StatusPending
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
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Patrol{}).Error
}

// Start 开始巡仓：pending / in_progress 时置为 in_progress 并写 started_at；已完成的任务不允许再开始。
func (s *Service) Start(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Status == StatusDone {
		return nil, badReq("状态不允许该操作")
	}
	now := time.Now()
	m.Status = StatusInProgress
	m.StartedAt = &now
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Finish 完成巡仓：pending / in_progress 时置为 done、写 finished_at 与结论，并把随行的检查项落 patrol_item；
// 已完成的任务不允许重复完成。
func (s *Service) Finish(ctx context.Context, id idgen.ID, f FinishForm) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Status == StatusDone {
		return nil, badReq("状态不允许该操作")
	}
	now := time.Now()
	m.Status = StatusDone
	m.FinishedAt = &now
	m.Findings = strings.TrimSpace(f.Findings)

	items := make([]PatrolItem, 0, len(f.Items))
	for _, it := range f.Items {
		items = append(items, it.modelOf(m.ID))
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		for i := range items {
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Report 异常上报：落一条 patrol_item，不改任务状态。
func (s *Service) Report(ctx context.Context, id idgen.ID, f ItemForm) (*ItemView, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	it := f.modelOf(m.ID)
	if err := s.db.WithContext(ctx).Create(&it).Error; err != nil {
		return nil, err
	}
	v := toItemView(&it)
	return &v, nil
}

// Items 返回某任务下的检查项明细（按写入顺序）；任务不存在时 404。
func (s *Service) Items(ctx context.Context, id idgen.ID) ([]ItemView, error) {
	if _, err := s.get(ctx, id); err != nil {
		return nil, err
	}
	var rows []PatrolItem
	if err := s.db.WithContext(ctx).Where("patrol_id = ?", int64(id)).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ItemView, len(rows))
	for i := range rows {
		out[i] = toItemView(&rows[i])
	}
	return out, nil
}
