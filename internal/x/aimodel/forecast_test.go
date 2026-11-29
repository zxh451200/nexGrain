package aimodel

import (
	"math"
	"testing"
	"time"
)

func TestTrendDirections(t *testing.T) {
	if d, s := Trend(nil); d != TrendFlat || s != 0 {
		t.Fatalf("nil 应平稳: %s %v", d, s)
	}
	if d, _ := Trend([]float64{5}); d != TrendFlat {
		t.Fatalf("单点应平稳: %s", d)
	}
	if d, s := Trend([]float64{1, 2, 3, 4}); d != TrendRising || s <= 0 {
		t.Fatalf("上升: %s %v", d, s)
	}
	if d, s := Trend([]float64{4, 3, 2, 1}); d != TrendFalling || s >= 0 {
		t.Fatalf("下降: %s %v", d, s)
	}
	if d, s := Trend([]float64{3, 3, 3}); d != TrendFlat || s != 0 {
		t.Fatalf("持平: %s %v", d, s)
	}
	if d, _ := Trend([]float64{math.NaN(), math.NaN()}); d != TrendFlat {
		t.Fatalf("NaN 应归零后平稳: %s", d)
	}
}

func TestForecastSamplesEmptyAndSingle(t *testing.T) {
	empty := ForecastSamples(nil, 3, time.Hour)
	if empty.Count != 0 || empty.Predicted == nil || len(empty.Predicted) != 0 {
		t.Fatalf("空样本: %+v", empty)
	}

	t0 := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	single := ForecastSamples([]Sample{{At: t0, Value: 7}}, 2, time.Hour)
	if single.Count != 1 || single.Trend != TrendFlat || single.Last != 7 {
		t.Fatalf("单点统计: %+v", single)
	}
	if len(single.Predicted) != 2 {
		t.Fatalf("单点预测点数: %d", len(single.Predicted))
	}
	if single.Predicted[0].Value != 7 || single.Predicted[1].Value != 7 {
		t.Fatalf("单点预测值应等于样本值: %+v", single.Predicted)
	}
	if !single.Predicted[0].At.Equal(t0.Add(time.Hour)) || !single.Predicted[1].At.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("单点预测时间: %+v", single.Predicted)
	}
}

func TestForecastSamplesRising(t *testing.T) {
	t0 := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	samples := make([]Sample, 0, 4)
	for i, v := range []float64{20, 21, 22, 23} {
		samples = append(samples, Sample{At: t0.Add(time.Duration(i) * time.Hour), Value: v})
	}
	f := ForecastSamples(samples, 2, time.Hour)
	if f.Count != 4 || f.Trend != TrendRising || f.Slope != 1 {
		t.Fatalf("统计: %+v", f)
	}
	if f.Last != 23 {
		t.Fatalf("末值: %v", f.Last)
	}
	if len(f.Predicted) != 2 || f.Predicted[0].Value != 24 || f.Predicted[1].Value != 25 {
		t.Fatalf("预测点: %+v", f.Predicted)
	}
}

func TestForecastSamplesHorizonAndStepEdges(t *testing.T) {
	t0 := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	samples := []Sample{{At: t0, Value: 1}, {At: t0.Add(time.Hour), Value: 2}}

	zero := ForecastSamples(samples, 0, time.Hour)
	if zero.Count != 2 || len(zero.Predicted) != 0 || zero.Last != 2 {
		t.Fatalf("horizon=0: %+v", zero)
	}
	neg := ForecastSamples(samples, -3, time.Hour)
	if len(neg.Predicted) != 0 {
		t.Fatalf("horizon<0 应无预测点: %+v", neg.Predicted)
	}
	def := ForecastSamples(samples, 1, 0)
	if len(def.Predicted) != 1 || !def.Predicted[0].At.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("step<=0 应回退 1h: %+v", def.Predicted)
	}
	nan := ForecastSamples([]Sample{{At: t0, Value: math.NaN()}, {At: t0.Add(time.Hour), Value: 4}}, 1, time.Hour)
	if nan.Last != 4 || len(nan.Predicted) != 1 || math.IsNaN(nan.Predicted[0].Value) {
		t.Fatalf("NaN 输入应被归零且不传播: %+v", nan)
	}
}

func TestDewPoint(t *testing.T) {
	if dp := DewPoint(20, 100); dp != 20 {
		t.Fatalf("饱和应等于气温: %v", dp)
	}
	if dp := DewPoint(22.5, 63); dp != 15.1 {
		t.Fatalf("常规露点: %v", dp)
	}
	if dp := DewPoint(20, 0); math.IsNaN(dp) || dp >= 20 {
		t.Fatalf("极干露点应显著低于气温: %v", dp)
	}
	if dp := DewPoint(math.NaN(), math.NaN()); math.IsNaN(dp) {
		t.Fatalf("NaN 输入不应产生 NaN: %v", dp)
	}
	if dp := DewPoint(-237.7, 50); dp != -237.7 {
		t.Fatalf("退化除零应回退气温: %v", dp)
	}
	if dp := DewPoint(30, 200); dp != 30 {
		t.Fatalf("rh>100 按饱和处理: %v", dp)
	}
}

func TestCondensationRisk(t *testing.T) {
	dry := CondensationRisk(20, 40)
	if dry.Level != LevelLow || dry.Score != 0 {
		t.Fatalf("干燥应低风险: %+v", dry)
	}
	none := CondensationRisk(20, 0)
	if none.Level != LevelLow || len(none.Factors) != 0 {
		t.Fatalf("未采集仓湿应低风险: %+v", none)
	}
	humid := CondensationRisk(22.5, 90)
	if humid.Level != LevelHigh || len(humid.Factors) == 0 {
		t.Fatalf("高仓湿应高风险且有因子: %+v", humid)
	}
	sat := CondensationRisk(20, 100)
	if sat.Level != LevelCritical || sat.Score != 100 {
		t.Fatalf("饱和应临界: %+v", sat)
	}
}
