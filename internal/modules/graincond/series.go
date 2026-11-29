package graincond

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// 历史序列的默认条数与上限。
const (
	seriesDefaultLimit = 200
	seriesMaxLimit     = 2000
)

// SeriesPoint 是序列上的一个点：采集时间（RFC3339）+ 读数。
type SeriesPoint struct {
	At    string  `json:"at"`
	Value float64 `json:"value"`
}

// SeriesGroup 是同一 metric 的点集（组内按时间升序）。
type SeriesGroup struct {
	Metric string        `json:"metric"`
	Unit   string        `json:"unit"`
	Points []SeriesPoint `json:"points"`
}

// SeriesResponse 是 GET /grainconds/series 的返回体：start/end 为返回数据的时间跨度，
// 无数据时为空串；series 始终是非 null 数组。
type SeriesResponse struct {
	Start  string        `json:"start"`
	End    string        `json:"end"`
	Series []SeriesGroup `json:"series"`
}

// SeriesQuery 是序列查询条件：warehouse / metric 过滤 + 可选时间窗 + 条数上限。
type SeriesQuery struct {
	Warehouse string
	Metric    string
	From      *time.Time
	To        *time.Time
	Limit     int
}

// Series 按 collected_at 升序取数并按 metric 分组（只读）；租户隔离由 TenantModel 自动追加。
func (s *Service) Series(ctx context.Context, q SeriesQuery) (*SeriesResponse, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = seriesDefaultLimit
	}
	db := s.db.WithContext(ctx).Model(&Graincond{}).Where("collected_at IS NOT NULL")
	if w := strings.TrimSpace(q.Warehouse); w != "" {
		db = db.Where("warehouse = ?", w)
	}
	if m := strings.TrimSpace(q.Metric); m != "" {
		db = db.Where("metric = ?", m)
	}
	if q.From != nil {
		db = db.Where("collected_at >= ?", *q.From)
	}
	if q.To != nil {
		db = db.Where("collected_at <= ?", *q.To)
	}
	var rows []Graincond
	if err := db.Order("collected_at ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	return buildSeries(rows), nil
}

// buildSeries 把按时间升序的原始记录按 metric 分组：组内保持时间升序，组按 metric 字典序输出。
// 无采集时间（collected_at 为空）的记录不进入序列。
func buildSeries(rows []Graincond) *SeriesResponse {
	groups := make(map[string]*SeriesGroup)
	metrics := make([]string, 0, 4)
	var start, end *time.Time
	for i := range rows {
		m := &rows[i]
		if m.CollectedAt == nil {
			continue
		}
		g, ok := groups[m.Metric]
		if !ok {
			g = &SeriesGroup{Metric: m.Metric, Points: make([]SeriesPoint, 0, 8)}
			groups[m.Metric] = g
			metrics = append(metrics, m.Metric)
		}
		if g.Unit == "" {
			g.Unit = m.Unit
		}
		g.Points = append(g.Points, SeriesPoint{At: m.CollectedAt.Format(time.RFC3339), Value: m.Value})
		if start == nil || m.CollectedAt.Before(*start) {
			start = m.CollectedAt
		}
		if end == nil || m.CollectedAt.After(*end) {
			end = m.CollectedAt
		}
	}
	sort.Strings(metrics)
	out := &SeriesResponse{Series: make([]SeriesGroup, 0, len(metrics))}
	for _, k := range metrics {
		out.Series = append(out.Series, *groups[k])
	}
	if start != nil {
		out.Start = start.Format(time.RFC3339)
	}
	if end != nil {
		out.End = end.Format(time.RFC3339)
	}
	return out
}

// queryTime 解析 from/to：接受 RFC3339(Nano) 与 2006-01-02 15:04:05 等；空串返回 nil。
func queryTime(raw string) (*time.Time, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	return parseTime(&v)
}

// parseLimit 解析 limit：缺省 200，必须在 1..2000，否则报错。
func parseLimit(raw string) (int, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return seriesDefaultLimit, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > seriesMaxLimit {
		return 0, fmt.Errorf("limit must be in 1..%d", seriesMaxLimit)
	}
	return n, nil
}

// Series GET /grainconds/series：仓房粮情历史序列（只读、不审计）。
// from > to 或 limit 非法 → 400。
func (h *Handler) Series(c *gin.Context) {
	from, err := queryTime(c.Query("from"))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("invalid from"))
		return
	}
	to, err := queryTime(c.Query("to"))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("invalid to"))
		return
	}
	if from != nil && to != nil && from.After(*to) {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("from must not be after to"))
		return
	}
	limit, err := parseLimit(c.Query("limit"))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	v, err := h.svc.Series(c.Request.Context(), SeriesQuery{
		Warehouse: c.Query("warehouse"),
		Metric:    c.Query("metric"),
		From:      from,
		To:        to,
		Limit:     limit,
	})
	respond(c, v, err)
}
