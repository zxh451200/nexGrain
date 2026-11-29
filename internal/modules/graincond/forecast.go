package graincond

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/aimodel"
)

// 粮情趋势预测（GET /grainconds/forecast）：对历史序列做确定性线性外推，并用外推得到的
// 温 / 水 / 气预测期末霉变、虫害风险，另给结露（露点逼近）预测。只读、不落库、不下发指令；
// P0 走模拟器 / 历史数据。对齐竞品「AI 粮情预测」能力（可解释的线性趋势 + 露点模型，后续可换训练模型）。

const (
	forecastDefaultHorizon = 6
	forecastMaxHorizon     = 48
	forecastDefaultStep    = time.Hour
	forecastMaxStep        = 24 * time.Hour
	forecastMaxDays        = 36500
)

// 参与预测期末打分的 metric 取值（temperature 粮温、moisture 水分、co2 二氧化碳、humidity 仓湿）。
const (
	metricTemperature = "temperature"
	metricMoisture    = "moisture"
	metricCO2         = "co2"
	metricHumidity    = "humidity"
)

// ForecastSeries 是单条 metric 的预测结果：趋势方向、每步斜率与 horizon 个预测点。
type ForecastSeries struct {
	Metric    string                   `json:"metric"`
	Unit      string                   `json:"unit"`
	Count     int                      `json:"count"`
	Last      float64                  `json:"last"`
	Trend     string                   `json:"trend"`
	Slope     float64                  `json:"slope"`
	Predicted []aimodel.PredictedPoint `json:"predicted"`
}

// ForecastRisks 是预测期末的风险（用外推温 / 水 / 气 + 当前储藏天数打分）。
type ForecastRisks struct {
	Mold aimodel.Risk `json:"mold"`
	Pest aimodel.Risk `json:"pest"`
}

// ForecastResponse 是 GET /grainconds/forecast 的返回体；condensation 仅在同时有粮温与仓湿时有值。
type ForecastResponse struct {
	Warehouse    string           `json:"warehouse"`
	Horizon      int              `json:"horizon"`
	Step         string           `json:"step"`
	Series       []ForecastSeries `json:"series"`
	Risks        ForecastRisks    `json:"risks"`
	Condensation *aimodel.Risk    `json:"condensation"`
	Advice       []string         `json:"advice"`
}

// ForecastQuery 是预测查询条件。
type ForecastQuery struct {
	Warehouse string
	Metric    string
	Horizon   int
	Step      time.Duration
	Days      int
}

// Forecast 计算仓房粮情趋势预测（只读）：先复用历史序列取数，再逐 metric 外推并汇总风险与建议。
func (s *Service) Forecast(ctx context.Context, q ForecastQuery) (*ForecastResponse, error) {
	ser, err := s.Series(ctx, SeriesQuery{Warehouse: q.Warehouse, Metric: q.Metric, Limit: seriesMaxLimit})
	if err != nil {
		return nil, err
	}
	resp := &ForecastResponse{
		Warehouse: q.Warehouse,
		Horizon:   q.Horizon,
		Step:      q.Step.String(),
		Series:    make([]ForecastSeries, 0, len(ser.Series)),
		Advice:    make([]string, 0, 4),
	}
	predicted := make(map[string]float64, 4)
	for _, g := range ser.Series {
		samples := make([]aimodel.Sample, 0, len(g.Points))
		for _, p := range g.Points {
			at, perr := time.Parse(time.RFC3339, p.At)
			if perr != nil {
				continue
			}
			samples = append(samples, aimodel.Sample{At: at, Value: p.Value})
		}
		f := aimodel.ForecastSamples(samples, q.Horizon, q.Step)
		resp.Series = append(resp.Series, ForecastSeries{
			Metric: g.Metric, Unit: g.Unit, Count: f.Count, Last: f.Last,
			Trend: f.Trend, Slope: f.Slope, Predicted: f.Predicted,
		})
		switch {
		case len(f.Predicted) > 0:
			predicted[g.Metric] = f.Predicted[len(f.Predicted)-1].Value
		case f.Count > 0:
			predicted[g.Metric] = f.Last
		}
	}
	in := aimodel.Input{
		Temp:     predicted[metricTemperature],
		Moisture: predicted[metricMoisture],
		CO2:      predicted[metricCO2],
		Days:     q.Days,
	}
	resp.Risks = ForecastRisks{Mold: aimodel.MoldRisk(in), Pest: aimodel.PestRisk(in)}
	if temp, ok := predicted[metricTemperature]; ok {
		if rh, ok2 := predicted[metricHumidity]; ok2 {
			cr := aimodel.CondensationRisk(temp, rh)
			resp.Condensation = &cr
		}
	}
	resp.Advice = forecastAdvice(resp)
	return resp, nil
}

// forecastAdvice 依据预测风险与趋势生成中文处置建议（确定性、面向保管员，可直接落到作业单）。
func forecastAdvice(resp *ForecastResponse) []string {
	out := make([]string, 0, 4)
	switch {
	case resp.Risks.Mold.Level == aimodel.LevelCritical || resp.Risks.Pest.Level == aimodel.LevelCritical:
		out = append(out, "预测期末风险已达严重级：建议立即通风降温、排查虫情并启动处置流程（必要时熏蒸），并留痕。")
	case resp.Risks.Mold.Level == aimodel.LevelHigh || resp.Risks.Pest.Level == aimodel.LevelHigh:
		out = append(out, "预测期末风险偏高：建议加强通风、加密测温测气频次并复核水分。")
	case resp.Risks.Mold.Level == aimodel.LevelMedium || resp.Risks.Pest.Level == aimodel.LevelMedium:
		out = append(out, "预测期末存在中等风险：建议按周期巡仓，跟踪温湿度与 CO2 变化趋势。")
	}
	if resp.Condensation != nil && (resp.Condensation.Level == aimodel.LevelHigh || resp.Condensation.Level == aimodel.LevelCritical) {
		out = append(out, "存在结露风险：建议降低仓湿 / 提高粮温至露点以上，避免粮面结露引发霉变。")
	}
	for _, s := range resp.Series {
		if s.Trend == aimodel.TrendRising {
			out = append(out, fmt.Sprintf("指标 %s 呈上升趋势（每步 %+.4f），请重点关注。", s.Metric, s.Slope))
		}
	}
	if len(out) == 0 {
		out = append(out, "预测期末各维度正常：保持现有保管措施，按周期巡仓即可。")
	}
	return out
}

func parseHorizon(raw string) (int, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return forecastDefaultHorizon, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > forecastMaxHorizon {
		return 0, fmt.Errorf("horizon must be in 1..%d", forecastMaxHorizon)
	}
	return n, nil
}

func parseStep(raw string) (time.Duration, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return forecastDefaultStep, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 || d > forecastMaxStep {
		return 0, fmt.Errorf("step must be a duration in (0, %s]", forecastMaxStep)
	}
	return d, nil
}

func parseDays(raw string) (int, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > forecastMaxDays {
		return 0, fmt.Errorf("days must be in 0..%d", forecastMaxDays)
	}
	return n, nil
}

// Forecast GET /grainconds/forecast：仓房粮情趋势预测（只读、不审计）。
// horizon / step / days 非法 → 400。
func (h *Handler) Forecast(c *gin.Context) {
	horizon, err := parseHorizon(c.Query("horizon"))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	step, err := parseStep(c.Query("step"))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	days, err := parseDays(c.Query("days"))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	v, err := h.svc.Forecast(c.Request.Context(), ForecastQuery{
		Warehouse: c.Query("warehouse"),
		Metric:    c.Query("metric"),
		Horizon:   horizon,
		Step:      step,
		Days:      days,
	})
	respond(c, v, err)
}
