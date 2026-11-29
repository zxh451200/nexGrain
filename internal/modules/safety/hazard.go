// package safety：隐患排查明细台账。每个安全事项（safety）下可登记多条隐患，
// 沿「登记 → 整改 → 验收 → 闭环」的状态机推进，供按事项查询完整隐患排查台账。
package safety

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/database"
	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// 隐患状态机的四个状态：登记待整改 → 已整改 → 已验收 → 已闭环。
const (
	hazardOpen      = "open"      // 待整改
	hazardRectified = "rectified" // 已整改
	hazardVerified  = "verified"  // 已验收
	hazardClosed    = "closed"    // 已闭环
)

// hazardNext 是状态机的合法单步流转：open→rectified→verified→closed；终态 closed 无后继。
var hazardNext = map[string]string{
	hazardOpen:      hazardRectified,
	hazardRectified: hazardVerified,
	hazardVerified:  hazardClosed,
}

// Hazard 对应表 safety_hazard（隐患排查明细；业务表，非 sys_ / plg_ 前缀）。
type Hazard struct {
	database.TenantModel
	SafetyID    idgen.ID   `gorm:"column:safety_id"`
	Title       string     `gorm:"column:title"`
	HazardType  string     `gorm:"column:hazard_type"`
	Level       string     `gorm:"column:level"`
	Location    string     `gorm:"column:location"`
	Description string     `gorm:"column:description"`
	Measure     string     `gorm:"column:measure"`
	Owner       string     `gorm:"column:owner"`
	DueAt       *time.Time `gorm:"column:due_at"`
	Status      string     `gorm:"column:status"`
	FoundAt     time.Time  `gorm:"column:found_at"`
}

func (Hazard) TableName() string { return "safety_hazard" }

// HazardView 是隐患台账接口返回的表示（ID 一律是字符串）。
type HazardView struct {
	ID          idgen.ID   `json:"id"`
	SafetyID    idgen.ID   `json:"safetyId"`
	Title       string     `json:"title"`
	HazardType  string     `json:"hazardType"`
	Level       string     `json:"level"`
	Location    string     `json:"location"`
	Description string     `json:"description"`
	Measure     string     `json:"measure"`
	Owner       string     `json:"owner"`
	DueAt       *time.Time `json:"dueAt"`
	Status      string     `json:"status"`
	FoundAt     time.Time  `json:"foundAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// HazardForm 是隐患登记的请求体；status 由状态机推进，不接受直接写入。
type HazardForm struct {
	Title       string  `json:"title" binding:"required,max=255"`
	HazardType  string  `json:"hazardType" binding:"max=255"`
	Level       string  `json:"level" binding:"max=255"`
	Location    string  `json:"location" binding:"max=255"`
	Description string  `json:"description"`
	Measure     string  `json:"measure"`
	Owner       string  `json:"owner" binding:"max=255"`
	DueAt       *string `json:"dueAt"`
	FoundAt     *string `json:"foundAt"`
}

func toHazardView(m *Hazard) HazardView {
	return HazardView{
		ID:          m.ID,
		SafetyID:    m.SafetyID,
		Title:       m.Title,
		HazardType:  m.HazardType,
		Level:       m.Level,
		Location:    m.Location,
		Description: m.Description,
		Measure:     m.Measure,
		Owner:       m.Owner,
		DueAt:       m.DueAt,
		Status:      m.Status,
		FoundAt:     m.FoundAt,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

// getHazard 取某事项下的一条隐患（同时校验 safety_id，越权 / 不存在一律 404）。
func (s *Service) getHazard(ctx context.Context, safetyID, hazardID idgen.ID) (*Hazard, error) {
	var m Hazard
	err := s.db.WithContext(ctx).
		Where("id = ? AND safety_id = ?", int64(hazardID), int64(safetyID)).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// ListHazards 返回某安全事项下的隐患明细，按发现时间 / id 升序（台账习惯：早的在前）。
func (s *Service) ListHazards(ctx context.Context, safetyID idgen.ID) ([]HazardView, error) {
	var rows []Hazard
	err := s.db.WithContext(ctx).
		Where("safety_id = ?", int64(safetyID)).
		Order("found_at ASC, id ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]HazardView, len(rows))
	for i := range rows {
		out[i] = toHazardView(&rows[i])
	}
	return out, nil
}

// CreateHazard 登记一条隐患：初始状态 open，发现时间缺省取当前时间。
func (s *Service) CreateHazard(ctx context.Context, safetyID idgen.ID, f HazardForm) (*HazardView, error) {
	title := strings.TrimSpace(f.Title)
	if title == "" {
		return nil, badReq("隐患标题不能为空")
	}
	due, err := parseTime(f.DueAt)
	if err != nil {
		return nil, badReq("整改期限格式不正确")
	}
	found := time.Now()
	if t, err := parseTime(f.FoundAt); err != nil {
		return nil, badReq("发现时间格式不正确")
	} else if t != nil {
		found = *t
	}
	m := Hazard{
		SafetyID:    safetyID,
		Title:       title,
		HazardType:  strings.TrimSpace(f.HazardType),
		Level:       strings.TrimSpace(f.Level),
		Location:    strings.TrimSpace(f.Location),
		Description: strings.TrimSpace(f.Description),
		Measure:     strings.TrimSpace(f.Measure),
		Owner:       strings.TrimSpace(f.Owner),
		DueAt:       due,
		Status:      hazardOpen,
		FoundAt:     found,
	}
	if err := s.db.WithContext(ctx).Create(&m).Error; err != nil {
		return nil, err
	}
	v := toHazardView(&m)
	return &v, nil
}

// SetHazardStatus 推进隐患状态：只允许状态机的单步流转（open→rectified→verified→closed）；
// 目标状态与当前一致时幂等返回；其它流转一律 400。
func (s *Service) SetHazardStatus(ctx context.Context, safetyID, hazardID idgen.ID, status string) (*HazardView, error) {
	status = strings.TrimSpace(status)
	m, err := s.getHazard(ctx, safetyID, hazardID)
	if err != nil {
		return nil, err
	}
	if m.Status == status {
		v := toHazardView(m)
		return &v, nil
	}
	if next, ok := hazardNext[m.Status]; !ok || next != status {
		return nil, badReq("非法的隐患状态流转")
	}
	m.Status = status
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toHazardView(m)
	return &v, nil
}
