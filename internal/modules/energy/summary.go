package energy

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// 本文件是能耗碳排的聚合与估算：newAggRow 把记录换算到归一单位并算好碳排，summarize 用纯函数
// 汇总成「按类型 / 按仓房 / 按月趋势」。这里不访问 DB、不访问外网，便于单元测试覆盖。

// KindTotal 是某一能耗类型的汇总。
type KindTotal struct {
	Kind  string  `json:"kind"`
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
	Cost  float64 `json:"cost"`
	CO2e  float64 `json:"co2e"`
}

// WarehouseAgg 是某一仓房/库区的汇总。
type WarehouseAgg struct {
	Warehouse string  `json:"warehouse"`
	Value     float64 `json:"value"`
	CO2e      float64 `json:"co2e"`
}

// TrendPoint 是按月聚合的一个点。
type TrendPoint struct {
	Period string  `json:"period"`
	Value  float64 `json:"value"`
	CO2e   float64 `json:"co2e"`
}

// Summary 是 GET /energies/summary 的返回体。
type Summary struct {
	Totals         []KindTotal    `json:"totals"`
	CO2eTotal      float64        `json:"co2eTotal"`
	ByWarehouse    []WarehouseAgg `json:"byWarehouse"`
	Trend          []TrendPoint   `json:"trend"`
	StockAmount    float64        `json:"stockAmount"`
	EnergyPerStock float64        `json:"energyPerStock"`
}

// SummaryQuery 是 summary 的查询条件。
type SummaryQuery struct {
	From      *time.Time
	To        *time.Time
	Warehouse string
}

// aggRow 是一条参与聚合的记录：用量已换算到归一单位，碳排已算好。
type aggRow struct {
	Warehouse string
	Kind      string
	Value     float64
	Cost      float64
	CO2e      float64
	Period    time.Time
}

// newAggRow 把一条记录换算单位、算碳排，并确定它在趋势里的归月时间。
func newAggRow(warehouse, kind string, value, cost float64, unit string, period time.Time) aggRow {
	v := toCanonical(kind, value, unit)
	return aggRow{Warehouse: warehouse, Kind: normKind(kind), Value: v, Cost: cost, CO2e: v * factorOf(kind), Period: period}
}

// rowToAgg 把模型记录转成聚合行：费用为空按 0，归月时间取开始日期 → 结束日期 → 创建时间。
func rowToAgg(m *Energy) aggRow {
	cost := 0.0
	if m.Cost != nil {
		cost = *m.Cost
	}
	return newAggRow(m.Warehouse, m.Kind, m.Value, cost, m.Unit, periodOf(m))
}

// periodOf 给出记录参与「按月趋势」的时间。
func periodOf(m *Energy) time.Time {
	if m.PeriodStart != nil {
		return *m.PeriodStart
	}
	if m.PeriodEnd != nil {
		return *m.PeriodEnd
	}
	return m.CreatedAt
}

// monthKey 取「YYYY-MM」。
func monthKey(t time.Time) string { return t.Format("2006-01") }

// nextMonth 返回下一个月；解析失败返回空串（调用方据此结束遍历）。
func nextMonth(m string) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

// summarize 把聚合行汇总成按类型（固定顺序）、按仓房（碳排降序）、按月（补齐空月）三张表。
// 返回的切片一定非 nil（空数据也返回空切片），前端可直接遍历。
func summarize(rows []aggRow) (totals []KindTotal, byWarehouse []WarehouseAgg, trend []TrendPoint, co2eTotal float64) {
	kindAgg := map[string]*KindTotal{}
	whAgg := map[string]*WarehouseAgg{}
	monthAgg := map[string]*TrendPoint{}
	var minMonth, maxMonth string

	for _, r := range rows {
		t, ok := kindAgg[r.Kind]
		if !ok {
			t = &KindTotal{Kind: r.Kind, Unit: canonicalUnit(r.Kind)}
			kindAgg[r.Kind] = t
		}
		t.Value += r.Value
		t.Cost += r.Cost
		t.CO2e += r.CO2e
		co2eTotal += r.CO2e

		a, ok := whAgg[r.Warehouse]
		if !ok {
			a = &WarehouseAgg{Warehouse: r.Warehouse}
			whAgg[r.Warehouse] = a
		}
		a.Value += r.Value
		a.CO2e += r.CO2e

		mk := monthKey(r.Period)
		p, ok := monthAgg[mk]
		if !ok {
			p = &TrendPoint{Period: mk}
			monthAgg[mk] = p
			if minMonth == "" || mk < minMonth {
				minMonth = mk
			}
			if mk > maxMonth {
				maxMonth = mk
			}
		}
		p.Value += r.Value
		p.CO2e += r.CO2e
	}

	totals = make([]KindTotal, 0, len(kindAgg))
	for _, k := range kindOrder {
		if t, ok := kindAgg[k]; ok {
			totals = append(totals, finishKindTotal(t))
			delete(kindAgg, k)
		}
	}
	if len(kindAgg) > 0 { // 防御：出现表外的类型也照样输出，避免静默丢数
		rest := make([]string, 0, len(kindAgg))
		for k := range kindAgg {
			rest = append(rest, k)
		}
		sort.Strings(rest)
		for _, k := range rest {
			totals = append(totals, finishKindTotal(kindAgg[k]))
		}
	}

	byWarehouse = make([]WarehouseAgg, 0, len(whAgg))
	for _, a := range whAgg {
		byWarehouse = append(byWarehouse, WarehouseAgg{Warehouse: a.Warehouse, Value: round(a.Value, 4), CO2e: round(a.CO2e, 4)})
	}
	sort.Slice(byWarehouse, func(i, j int) bool {
		if byWarehouse[i].CO2e != byWarehouse[j].CO2e {
			return byWarehouse[i].CO2e > byWarehouse[j].CO2e
		}
		return byWarehouse[i].Warehouse < byWarehouse[j].Warehouse
	})

	trend = make([]TrendPoint, 0, len(monthAgg))
	for m := minMonth; m != "" && m <= maxMonth && len(trend) < 600; m = nextMonth(m) {
		if p, ok := monthAgg[m]; ok {
			trend = append(trend, TrendPoint{Period: m, Value: round(p.Value, 4), CO2e: round(p.CO2e, 4)})
		} else {
			trend = append(trend, TrendPoint{Period: m})
		}
	}
	return totals, byWarehouse, trend, round(co2eTotal, 4)
}

// finishKindTotal 深拷贝并四舍五入一条类型汇总。
func finishKindTotal(t *KindTotal) KindTotal {
	return KindTotal{Kind: t.Kind, Unit: t.Unit, Value: round(t.Value, 4), Cost: round(t.Cost, 2), CO2e: round(t.CO2e, 4)}
}

// kindValueOf 取某类型的汇总用量（没有该类型返回 0）。
func kindValueOf(totals []KindTotal, kind string) float64 {
	for _, t := range totals {
		if t.Kind == kind {
			return t.Value
		}
	}
	return 0
}

// round 四舍五入到 digits 位小数，避免浮点误差在 JSON 里显示成 0.30000000000000004。
func round(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

// energyPerStock 计算单位储粮能耗（kW·h/t）；储粮取不到或为 0 时返回 0（数据不足按 0 处理）。
func energyPerStock(kwh, stock float64) float64 {
	if stock <= 0 {
		return 0
	}
	return round(kwh/stock, 4)
}

// dayBounds 把查询用的起止日期规整成半开区间 [start, end)：start 取 from 当天 00:00，
// end 取 to 次日 00:00；为空的一端返回 nil（不限制）。
func dayBounds(from, to *time.Time) (start, end *time.Time) {
	if from != nil {
		v := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
		start = &v
	}
	if to != nil {
		v := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, to.Location()).AddDate(0, 0, 1)
		end = &v
	}
	return start, end
}

// stockRow 只映射 stock 表的 tenant_id 与 quantity，用于「单位储粮能耗」取数；嵌入 tenant_id 让
// 租户隔离自动生效。stock 模块停用（表不存在）时取数失败，调用方降级为 0。
type stockRow struct {
	TenantID idgen.ID `gorm:"column:tenant_id"`
	Quantity float64  `gorm:"column:quantity"`
}

func (stockRow) TableName() string { return "stock" }

// Summary 按条件汇总能耗与碳排（只读，不落库）。
func (s *Service) Summary(ctx context.Context, q SummaryQuery) (*Summary, error) {
	db := s.db.WithContext(ctx).Model(&Energy{})
	if w := strings.TrimSpace(q.Warehouse); w != "" {
		db = db.Where("warehouse = ?", w)
	}
	start, end := dayBounds(q.From, q.To)
	if start != nil {
		db = db.Where("period_start >= ?", *start)
	}
	if end != nil {
		db = db.Where("period_start < ?", *end)
	}
	var rows []Energy
	if err := db.Find(&rows).Error; err != nil {
		return nil, err
	}
	agg := make([]aggRow, 0, len(rows))
	for i := range rows {
		agg = append(agg, rowToAgg(&rows[i]))
	}
	totals, byWarehouse, trend, co2eTotal := summarize(agg)

	stock, _ := s.stockAmount(ctx, q.Warehouse)
	perStock := energyPerStock(kindValueOf(totals, KindElectricity), stock)
	return &Summary{
		Totals:         totals,
		CO2eTotal:      co2eTotal,
		ByWarehouse:    byWarehouse,
		Trend:          trend,
		StockAmount:    round(stock, 3),
		EnergyPerStock: perStock,
	}, nil
}

// stockAmount 汇总库存数量（t）；warehouse 为空时统计全部，取不到（表不存在 / 无数据）返回 0、false。
func (s *Service) stockAmount(ctx context.Context, warehouse string) (float64, bool) {
	q := s.db.WithContext(ctx).Model(&stockRow{})
	if w := strings.TrimSpace(warehouse); w != "" {
		q = q.Where("warehouse = ?", w)
	}
	var total float64
	if err := q.Select("COALESCE(SUM(quantity), 0)").Scan(&total).Error; err != nil {
		return 0, false
	}
	return total, true
}

// Summary GET /energies/summary：按类型 / 仓房 / 月份汇总用量、费用与估算碳排（只读）。
func (h *Handler) Summary(c *gin.Context) {
	from, err := parseTime(optString(c.Query("from")))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("invalid from"))
		return
	}
	to, err := parseTime(optString(c.Query("to")))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("invalid to"))
		return
	}
	v, err := h.svc.Summary(c.Request.Context(), SummaryQuery{From: from, To: to, Warehouse: c.Query("warehouse")})
	respond(c, v, err)
}
