package grainqa

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"nextgrain--git/core/database"
)

// —— 只读模型：仅映射既有业务表的必要列，用于汇总事实摘要。 ——
//
// 关键点：嵌入 database.TenantModel 后，框架的 tenantPlugin 会在查询/更新/删除时自动追加
// tenant_id 条件（见 core/database/model.go），因此跨租户读数据会被挡住；本包只读取这些模型，
// 绝不对它们做写操作。列名与 internal/modules/<表>/model.go 保持一致。

// condRow 映射 graincond（粮情读数）。
type condRow struct {
	database.TenantModel
	Name      string  `gorm:"column:name"`
	Warehouse string  `gorm:"column:warehouse"`
	Metric    string  `gorm:"column:metric"`
	Value     float64 `gorm:"column:value"`
	Unit      string  `gorm:"column:unit"`
}

func (condRow) TableName() string { return "graincond" }

// alarmRow 映射 alarm（告警）。
type alarmRow struct {
	database.TenantModel
	RuleName string `gorm:"column:rule_name"`
	Level    string `gorm:"column:level"`
	Metric   string `gorm:"column:metric"`
	Status   string `gorm:"column:status"`
}

func (alarmRow) TableName() string { return "alarm" }

// qualityRow 映射 quality（质检）。
type qualityRow struct {
	database.TenantModel
	SampleNo  string  `gorm:"column:sample_no"`
	GrainType string  `gorm:"column:grain_type"`
	Moisture  float64 `gorm:"column:moisture"`
	Grade     string  `gorm:"column:grade"`
	Result    string  `gorm:"column:result"`
}

func (qualityRow) TableName() string { return "quality" }

// stockRow 映射 stock（库存）。
type stockRow struct {
	database.TenantModel
	Warehouse string  `gorm:"column:warehouse"`
	GrainType string  `gorm:"column:grain_type"`
	Quantity  float64 `gorm:"column:quantity"`
	Unit      string  `gorm:"column:unit"`
}

func (stockRow) TableName() string { return "stock" }

// quantityRow 映射 quantity（数量核查）。
type quantityRow struct {
	database.TenantModel
	Warehouse   string  `gorm:"column:warehouse"`
	BookQty     float64 `gorm:"column:book_qty"`
	MeasuredQty float64 `gorm:"column:measured_qty"`
	Deviation   float64 `gorm:"column:deviation"`
	Status      string  `gorm:"column:status"`
}

func (quantityRow) TableName() string { return "quantity" }

// reportRow 映射 report（报表）。
type reportRow struct {
	database.TenantModel
	Title  string `gorm:"column:title"`
	Kind   string `gorm:"column:kind"`
	Period string `gorm:"column:period"`
	Status string `gorm:"column:status"`
}

func (reportRow) TableName() string { return "report" }

// 各表读取行数上限：摘要只需“最近 / 概况”，取太多没有收益还加大查询与提示词开销。
const (
	maxCondRows     = 200
	maxAlarmRows    = 200
	maxQualityRows  = 50
	maxStockRows    = 200
	maxQuantityRows = 100
	maxReportRows   = 30
)

// facts 是从各业务表读到的只读事实快照；对应切片为空表示该表无数据。
type facts struct {
	Conds    []condRow
	Alarms   []alarmRow
	Quality  []qualityRow
	Stocks   []stockRow
	Quantity []quantityRow
	Reports  []reportRow
}

// collect 汇总「上下文构建」所需的只读事实。全部走只读模型，经 tenantPlugin 自动按当前租户过滤；
// 按 id 倒序取最近若干行（雪花 id 单调递增，等价于按创建时间倒序）。任一查询失败返回错误（上层按 500 处理）；
// 表为空则返回空切片，摘要侧优雅降级为「暂无数据」。
func (s *Service) collect(ctx context.Context) (*facts, error) {
	f := &facts{}
	targets := []struct {
		dst   any
		limit int
	}{
		{&f.Conds, maxCondRows},
		{&f.Alarms, maxAlarmRows},
		{&f.Quality, maxQualityRows},
		{&f.Stocks, maxStockRows},
		{&f.Quantity, maxQuantityRows},
		{&f.Reports, maxReportRows},
	}
	for _, t := range targets {
		if err := s.db.WithContext(ctx).Order("id DESC").Limit(t.limit).Find(t.dst).Error; err != nil {
			return nil, err
		}
	}
	return f, nil
}

// 事实摘要的最大长度（字符），避免提示词素材过长。
const maxFactsRunes = 1200

// buildFacts 把事实快照汇总成一段紧凑的中文摘要，并返回给出结论的数据来源短标签。
// 纯函数：不访问数据库、不依赖当前时间，便于表驱动测试。所有表都为空时返回「暂无数据」。
func buildFacts(f *facts) (string, []string) {
	if f == nil {
		return "暂无数据", []string{}
	}
	parts := make([]string, 0, 6)
	sources := make([]string, 0, 6)
	if s := summarizeConds(f.Conds); s != "" {
		parts = append(parts, s)
		sources = append(sources, "粮情读数")
	}
	if s := summarizeAlarms(f.Alarms); s != "" {
		parts = append(parts, s)
		sources = append(sources, "告警")
	}
	if s := summarizeQuality(f.Quality); s != "" {
		parts = append(parts, s)
		sources = append(sources, "质检")
	}
	if s := summarizeStock(f.Stocks); s != "" {
		parts = append(parts, s)
		sources = append(sources, "库存")
	}
	if s := summarizeQuantity(f.Quantity); s != "" {
		parts = append(parts, s)
		sources = append(sources, "数量核查")
	}
	if s := summarizeReports(f.Reports); s != "" {
		parts = append(parts, s)
		sources = append(sources, "报表")
	}
	if len(parts) == 0 {
		return "暂无数据", []string{}
	}
	return truncate(strings.Join(parts, "；"), maxFactsRunes), sources
}

// metricLabels 把采集侧的内部指标编码转成中文名（与 graincond 采集器的 metric 取值一致）。
var metricLabels = map[string]string{"temperature": "粮温", "humidity": "仓湿", "co2": "CO2", "ph3": "磷化氢"}

func metricLabel(metric string) string {
	if l, ok := metricLabels[metric]; ok {
		return l
	}
	if strings.TrimSpace(metric) == "" {
		return "读数"
	}
	return metric
}

// metricUnit 返回单位；库里的单位为空时按指标给默认值。
func metricUnit(metric, unit string) string {
	if strings.TrimSpace(unit) != "" {
		return unit
	}
	switch metric {
	case "temperature":
		return "℃"
	case "humidity":
		return "%"
	case "co2", "ph3":
		return "ppm"
	}
	return ""
}

// condMetricOrder 是摘要里指标出现的固定顺序，保证同一批数据输出稳定。
var condMetricOrder = []string{"temperature", "humidity", "co2", "ph3"}

func metricRank(metric string) int {
	for i, m := range condMetricOrder {
		if m == metric {
			return i
		}
	}
	return len(condMetricOrder)
}

// numFmt 去掉多余的尾随零（22.50 -> 22.5）。
func numFmt(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// maxCondWarehouses 是摘要里最多列出的仓数，超出的只报数量。
const maxCondWarehouses = 6

// condVal 是某个仓某个指标最近一次读数。
type condVal struct {
	label string
	unit  string
	value float64
}

func summarizeConds(rows []condRow) string {
	if len(rows) == 0 {
		return ""
	}
	// rows 已按 id 倒序：同一 (仓, 指标) 第一条即最近一次读数。
	byWh := map[string]map[string]condVal{}
	order := make([]string, 0, 4)
	for _, r := range rows {
		wh := strings.TrimSpace(r.Warehouse)
		if wh == "" {
			wh = "未标注仓"
		}
		if byWh[wh] == nil {
			byWh[wh] = map[string]condVal{}
			order = append(order, wh)
		}
		if _, seen := byWh[wh][r.Metric]; seen {
			continue
		}
		byWh[wh][r.Metric] = condVal{label: metricLabel(r.Metric), unit: metricUnit(r.Metric, r.Unit), value: r.Value}
	}
	sort.Strings(order)
	items := make([]string, 0, len(order))
	for i, wh := range order {
		if i >= maxCondWarehouses {
			items = append(items, fmt.Sprintf("等 %d 个仓", len(order)))
			break
		}
		items = append(items, wh+" "+formatMetrics(byWh[wh]))
	}
	return "粮情：" + strings.Join(items, "，")
}

// formatMetrics 按固定指标顺序拼出「粮温 22.5℃ / 仓湿 63%」。
func formatMetrics(m map[string]condVal) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, rj := metricRank(keys[i]), metricRank(keys[j])
		if ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := m[k]
		parts = append(parts, v.label+" "+numFmt(v.value)+v.unit)
	}
	return strings.Join(parts, " / ")
}

// closedAlarmStatuses 是视为已处置闭环的告警状态；其余（含空值）算未闭环。
var closedAlarmStatuses = map[string]bool{"resolved": true, "closed": true, "done": true}

// severeAlarmLevels 是视为「严重」的告警等级（覆盖阈值报警与规则引擎两套取值）。
var severeAlarmLevels = map[string]bool{"high": true, "danger": true, "critical": true, "severe": true}

func summarizeAlarms(rows []alarmRow) string {
	if len(rows) == 0 {
		return ""
	}
	open, severe := 0, 0
	for _, r := range rows {
		if closedAlarmStatuses[strings.ToLower(strings.TrimSpace(r.Status))] {
			continue
		}
		open++
		if severeAlarmLevels[strings.ToLower(strings.TrimSpace(r.Level))] {
			severe++
		}
	}
	if open == 0 {
		return fmt.Sprintf("告警：近 %d 条记录均已闭环", len(rows))
	}
	return fmt.Sprintf("未闭环告警 %d 条（其中严重 %d 条）", open, severe)
}

// isUnqualified 判断质检结论是否为不合格：兼容中文字面与常见英文码。
func isUnqualified(result string) bool {
	r := strings.ToLower(strings.TrimSpace(result))
	if r == "" {
		return false
	}
	if strings.Contains(r, "不合格") || strings.Contains(r, "unqualified") {
		return true
	}
	switch r {
	case "fail", "failed", "ng", "reject", "rejected", "bad":
		return true
	}
	return false
}

func summarizeQuality(rows []qualityRow) string {
	if len(rows) == 0 {
		return ""
	}
	bad := 0
	for _, r := range rows {
		if isUnqualified(r.Result) {
			bad++
		}
	}
	if bad == 0 {
		return fmt.Sprintf("最近质检 %d 批，均合格", len(rows))
	}
	return fmt.Sprintf("最近质检 %d 批，不合格 %d 批", len(rows), bad)
}

func summarizeStock(rows []stockRow) string {
	if len(rows) == 0 {
		return ""
	}
	type agg struct {
		qty  float64
		unit string
	}
	byType := map[string]*agg{}
	order := make([]string, 0, 4)
	for _, r := range rows {
		t := strings.TrimSpace(r.GrainType)
		if t == "" {
			t = "未标注品种"
		}
		if byType[t] == nil {
			byType[t] = &agg{unit: strings.TrimSpace(r.Unit)}
			order = append(order, t)
		}
		byType[t].qty += r.Quantity
	}
	total := 0.0
	for _, a := range byType {
		total += a.qty
	}
	sort.Slice(order, func(i, j int) bool {
		qi, qj := byType[order[i]].qty, byType[order[j]].qty
		if qi != qj {
			return qi > qj
		}
		return order[i] < order[j]
	})
	items := make([]string, 0, 3)
	for i, t := range order {
		if i >= 3 {
			break
		}
		items = append(items, t+" "+numFmt(byType[t].qty)+byType[t].unit)
	}
	return fmt.Sprintf("库存合计 %s（%s）", numFmt(total), strings.Join(items, "、"))
}

func summarizeQuantity(rows []quantityRow) string {
	if len(rows) == 0 {
		return ""
	}
	maxDev := 0.0
	for _, r := range rows {
		if d := math.Abs(r.Deviation); d > maxDev {
			maxDev = d
		}
	}
	return fmt.Sprintf("数量核查 %d 条，最大偏差 %s", len(rows), numFmt(maxDev))
}

func summarizeReports(rows []reportRow) string {
	if len(rows) == 0 {
		return ""
	}
	latest := strings.TrimSpace(rows[0].Title) // rows 按 id 倒序：第一条最新
	if latest == "" {
		latest = strings.TrimSpace(rows[0].Kind)
	}
	if latest == "" {
		return fmt.Sprintf("报表 %d 份", len(rows))
	}
	return fmt.Sprintf("报表 %d 份（最近：%s）", len(rows), latest)
}
