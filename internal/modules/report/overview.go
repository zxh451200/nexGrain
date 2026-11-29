package report

import (
	"context"
	"database/sql"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/pkg/idgen"
)

// Overview 是 GET /reports/overview 的返回体（字段名固定，供移动端直接消费）。
type Overview struct {
	Warehouses    int64            `json:"warehouses"`
	Devices       int64            `json:"devices"`
	OnlineDevices int64            `json:"onlineDevices"`
	AlarmsToday   int64            `json:"alarmsToday"`
	AlarmsByLevel map[string]int64 `json:"alarmsByLevel"`
	StockTotal    float64          `json:"stockTotal"`
	AvgGrainTemp  *float64         `json:"avgGrainTemp"`
}

// overviewLevels 是报警等级白名单：移动端概览固定按 low/medium/high/critical 四档展示。
var overviewLevels = []string{"low", "medium", "high", "critical"}

// deviceStatusOnline 是设备在线状态取值，与 docs-biz/01 的 /devices/:id/status 口径一致（online/offline）。
const deviceStatusOnline = "online"

// overviewTempMetricWhere 是「温度类指标」的启发式判定：metric 含 "temp"（不区分大小写）或含中文 "温度"。
// 表内无独立温度标识列，无法确定更精确口径时取此最保守写法。
const overviewTempMetricWhere = "(LOWER(metric) LIKE '%temp%' OR metric LIKE '%温度%')"

// 聚合用的轻量模型：嵌入 tenant_id 让租户隔离插件（core/database）自动追加 WHERE tenant_id = ?；
// 只声明用到的列，避免把其它模块的整表模型引入 report 包造成跨模块耦合。

type overviewBaseRow struct {
	TenantID idgen.ID `gorm:"column:tenant_id"`
}

func (overviewBaseRow) TableName() string { return "base" }

type overviewDeviceRow struct {
	TenantID idgen.ID `gorm:"column:tenant_id"`
	Status   string   `gorm:"column:status"`
}

func (overviewDeviceRow) TableName() string { return "device" }

type overviewAlarmRow struct {
	TenantID  idgen.ID  `gorm:"column:tenant_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
	Level     string    `gorm:"column:level"`
}

func (overviewAlarmRow) TableName() string { return "alarm" }

type overviewStockRow struct {
	TenantID idgen.ID `gorm:"column:tenant_id"`
	Quantity float64  `gorm:"column:quantity"`
}

func (overviewStockRow) TableName() string { return "stock" }

type overviewGraincondRow struct {
	TenantID idgen.ID `gorm:"column:tenant_id"`
	Metric   string   `gorm:"column:metric"`
	Value    float64  `gorm:"column:value"`
}

func (overviewGraincondRow) TableName() string { return "graincond" }

// overviewLevelCount 是报警按 level 分组查询的一行。
type overviewLevelCount struct {
	Level string `gorm:"column:level"`
	Cnt   int64  `gorm:"column:cnt"`
}

// Overview 只读聚合移动端首页指标：仓房数 / 设备数 / 在线设备 / 今日报警 / 报警分级 / 在库数量 / 平均粮温。
// 任一子查询失败都整体返回错误，不静默返回零值。
func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	// 1) 仓房数：以 base（库房档案）为计数口径——本批无独立「仓房」表，取最保守口径。
	var warehouses int64
	if err := s.db.WithContext(ctx).Model(&overviewBaseRow{}).Count(&warehouses).Error; err != nil {
		return nil, err
	}
	// 2) 设备总数与在线设备数（status = online）。
	var devices, onlineDevices int64
	if err := s.db.WithContext(ctx).Model(&overviewDeviceRow{}).Count(&devices).Error; err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Model(&overviewDeviceRow{}).
		Where("status = ?", deviceStatusOnline).Count(&onlineDevices).Error; err != nil {
		return nil, err
	}
	// 3) 今日报警数 + 按等级分布。「今日」按 UTC 日历日 [00:00, 次日 00:00) 计算，
	//    与写入使用的 UTC 时钟（database.Open 的 NowFunc）保持一致。
	start, end := overviewTodayBounds(time.Now())
	var alarmsToday int64
	if err := s.db.WithContext(ctx).Model(&overviewAlarmRow{}).
		Where("created_at >= ? AND created_at < ?", start, end).Count(&alarmsToday).Error; err != nil {
		return nil, err
	}
	byLevel := make(map[string]int64, len(overviewLevels))
	for _, l := range overviewLevels {
		byLevel[l] = 0
	}
	var levelRows []overviewLevelCount
	if err := s.db.WithContext(ctx).Model(&overviewAlarmRow{}).
		Select("level, COUNT(*) AS cnt").
		Where("created_at >= ? AND created_at < ?", start, end).
		Group("level").Scan(&levelRows).Error; err != nil {
		return nil, err
	}
	// 只统计 level 恰好命中白名单四档的报警；其它取值（如 danger/watch）不臆造映射。
	for _, r := range levelRows {
		if _, ok := byLevel[r.Level]; ok {
			byLevel[r.Level] = r.Cnt
		}
	}
	// 4) 在库数量合计（stock.quantity）。
	var stockTotal float64
	if err := s.db.WithContext(ctx).Model(&overviewStockRow{}).
		Select("COALESCE(SUM(quantity), 0)").Scan(&stockTotal).Error; err != nil {
		return nil, err
	}
	// 5) 平均粮温：对温度类 metric 取 AVG，无命中（NULL）返回 null。
	var avgRow struct {
		Avg sql.NullFloat64 `gorm:"column:avg"`
	}
	if err := s.db.WithContext(ctx).Model(&overviewGraincondRow{}).
		Select("AVG(value) AS avg").Where(overviewTempMetricWhere).Scan(&avgRow).Error; err != nil {
		return nil, err
	}
	var avgGrainTemp *float64
	if avgRow.Avg.Valid {
		v := avgRow.Avg.Float64
		avgGrainTemp = &v
	}
	return &Overview{
		Warehouses:    warehouses,
		Devices:       devices,
		OnlineDevices: onlineDevices,
		AlarmsToday:   alarmsToday,
		AlarmsByLevel: byLevel,
		StockTotal:    stockTotal,
		AvgGrainTemp:  avgGrainTemp,
	}, nil
}

// overviewTodayBounds 返回 now 所在 UTC 日历日的半开区间 [00:00, 次日 00:00)。
func overviewTodayBounds(now time.Time) (time.Time, time.Time) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 0, 1)
}

// Overview GET /reports/overview：移动端概览聚合（只读、不审计）。
func (h *Handler) Overview(c *gin.Context) {
	v, err := h.svc.Overview(c.Request.Context())
	respond(c, v, err)
}
