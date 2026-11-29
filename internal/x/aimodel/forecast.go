package aimodel

import (
	"fmt"
	"math"
	"time"
)

// 本文件在「当前状态打分」之上补一层「趋势外推预测」：对粮情历史序列做确定性最小二乘外推，
// 并用外推得到的温 / 水 / 气预测期末霉变、虫害风险，另给结露（露点逼近）预测。
// 全部为纯函数：不依赖数据库 / 框架，相同输入必然得到相同输出，缺省字段按 0 处理，任何输入都不 panic。
//
// 对齐行业竞品「AI 粮情预测（霉变 / 发热 / 结露）」能力：本包用可解释的线性趋势 + 露点模型做
// P0 干跑预测；后续可替换为训练模型而不改接口（接缝先行、实现分级）。

// 趋势方向取值（不返回中文，便于前端 / 接口稳定比较）。
const (
	TrendRising  = "rising"
	TrendFalling = "falling"
	TrendFlat    = "flat"
)

// trendEpsilon 是判定「平稳」的每步斜率阈值（|slope| ≤ ε 视为 flat）。
const trendEpsilon = 1e-9

// Sample 是时间序列上的一个样本点。
type Sample struct {
	At    time.Time
	Value float64
}

// PredictedPoint 是外推得到的一个预测点（时间 + 预测读数）。
type PredictedPoint struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// Forecast 是单条序列的外推结果：样本数、末值、趋势方向与每步斜率、以及 horizon 个预测点。
type Forecast struct {
	Count     int              `json:"count"`
	Last      float64          `json:"last"`
	Trend     string           `json:"trend"`
	Slope     float64          `json:"slope"`
	Predicted []PredictedPoint `json:"predicted"`
}

// sanitizeVal 把 NaN 归零（保证确定性、不 panic）；其余值原样返回。
func sanitizeVal(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return v
}

// round4 保留四位小数，避免斜率出现冗长尾数（确定性：同一输入结果稳定）。
func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// Trend 用最小二乘线性回归拟合 values（x = 序号 0..n-1），返回趋势方向与每步斜率（可为负）。
// 少于 2 个点、或横轴退化时视为平稳（返回 flat, 0）。
func Trend(values []float64) (string, float64) {
	if len(values) < 2 {
		return TrendFlat, 0
	}
	n := float64(len(values))
	var sumX, sumY, sumXY, sumXX float64
	for i, v := range values {
		x := float64(i)
		y := sanitizeVal(v)
		sumX += x
		sumY += y
		sumXY += x * y
		sumXX += x * x
	}
	den := n*sumXX - sumX*sumX
	if den == 0 {
		return TrendFlat, 0
	}
	slope := (n*sumXY - sumX*sumY) / den
	switch {
	case slope > trendEpsilon:
		return TrendRising, slope
	case slope < -trendEpsilon:
		return TrendFalling, slope
	default:
		return TrendFlat, 0
	}
}

// ForecastSamples 对带时间的样本做线性外推：按序号拟合直线，预测点时间 = 末点时间 + k*step（k=1..horizon）。
//
// 语义：样本为空返回空结果（predicted 恒为非 null 数组）；只有 1 个样本视为平稳、预测值等于该样本值；
// horizon ≤ 0 时只回填统计量、不产出预测点；step ≤ 0 时按 1 小时处理。数值一律经 NaN 归零与一位小数归整。
func ForecastSamples(samples []Sample, horizon int, step time.Duration) Forecast {
	f := Forecast{Predicted: make([]PredictedPoint, 0)}
	if len(samples) == 0 {
		return f
	}
	if step <= 0 {
		step = time.Hour
	}
	n := len(samples)
	values := make([]float64, n)
	for i := range samples {
		values[i] = sanitizeVal(samples[i].Value)
	}
	dir, slope := Trend(values)
	var sumX, sumY float64
	for i, y := range values {
		sumX += float64(i)
		sumY += y
	}
	meanX := sumX / float64(n)
	meanY := sumY / float64(n)
	intercept := meanY - slope*meanX
	lastAt := samples[n-1].At
	if horizon < 0 {
		horizon = 0
	}
	for k := 1; k <= horizon; k++ {
		x := float64(n - 1 + k)
		f.Predicted = append(f.Predicted, PredictedPoint{
			At:    lastAt.Add(time.Duration(k) * step),
			Value: round1(sanitizeVal(intercept + slope*x)),
		})
	}
	f.Count = n
	f.Last = round1(values[n-1])
	f.Trend = dir
	f.Slope = round4(slope)
	return f
}

// DewPoint 用 Magnus 公式计算露点温度（单位 ℃）。rhPercent 裁剪到 (0,100]：≤0 视为极干、>100 视为饱和。
// 任意输入不 panic：NaN 归零，退化的除零分支直接回退到粮温本身并保留一位小数。
func DewPoint(tempC, rhPercent float64) float64 {
	t := sanitizeVal(tempC)
	rh := sanitizeVal(rhPercent)
	if rh <= 0 {
		rh = 1
	}
	if rh > 100 {
		rh = 100
	}
	const a, b = 17.27, 237.7
	if b+t == 0 {
		return round1(t)
	}
	alpha := a*t/(b+t) + math.Log(rh/100.0)
	den := a - alpha
	if den == 0 {
		return round1(t)
	}
	return round1(b * alpha / den)
}

// CondensationRisk 预测结露风险：以粮温近似仓内近粮面温度，露点由粮温 + 仓湿推算；
// 粮温与露点越接近（温差 margin 越小）越易结露。温差 ≥4℃ 记满分安全，温差 ≤0 记满分危险；
// 线性归一 score = (4 - margin) / 4 * 100，再映射等级（与 MoldRisk / PestRisk 同口径）。
// 仓湿 ≤0（未采集）视为不可能结露，直接返回 low。
func CondensationRisk(grainTempC, rhPercent float64) Risk {
	if sanitizeVal(rhPercent) <= 0 {
		return Risk{Score: 0, Level: LevelLow, Factors: make([]string, 0)}
	}
	dp := DewPoint(grainTempC, rhPercent)
	margin := round1(sanitizeVal(grainTempC) - dp)
	score := clampScore((4.0 - margin) / 4.0 * 100.0)
	factors := make([]string, 0, 2)
	if rhPercent >= 85 {
		factors = append(factors, fmt.Sprintf("仓湿 %.0f%% ≥ 85%% 空气接近饱和", rhPercent))
	}
	if margin <= 2 {
		factors = append(factors, fmt.Sprintf("粮温与露点仅差 %.1f℃（露点 %.1f℃）易结露", margin, dp))
	}
	return Risk{Score: round1(score), Level: levelFor(score), Factors: factors}
}
