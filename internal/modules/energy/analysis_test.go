package energy

import (
	"math"
	"testing"
	"time"
)

// 单元测试只覆盖纯函数：单位换算、碳排换算、聚合、日期范围、空数据降级。不依赖 DB、不访问外网。

const eps = 1e-6

func near(a, b float64) bool { return math.Abs(a-b) < eps }

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 8, 30, 0, 0, time.UTC) }

func TestToCanonical(t *testing.T) {
	cases := []struct {
		name  string
		kind  string
		value float64
		unit  string
		want  float64
	}{
		{"electricity 同单位", KindElectricity, 1000, "kW·h", 1000},
		{"electricity 别名 kwh", KindElectricity, 1000, "kWh", 1000},
		{"electricity 空单位", KindElectricity, 1000, "", 1000},
		{"electricity MWh 转 kW·h", KindElectricity, 1.5, "MWh", 1500},
		{"water m3 约等于 t", KindWater, 12, "m³", 12},
		{"water L 转 t", KindWater, 1000, "L", 1},
		{"gas 已按 m3", KindGas, 300, "m³", 300},
		{"steam GJ 转 t", KindSteam, 2.76, "GJ", 1},
		{"diesel t 转 L", KindDiesel, 1, "t", 1190},
		{"未知单位按原值", KindElectricity, 5, "桶", 5},
		{"未知类型按原值", "sunlight", 5, "MWh", 5},
	}
	for _, c := range cases {
		if got := toCanonical(c.kind, c.value, c.unit); !near(got, c.want) {
			t.Errorf("%s: toCanonical(%s,%v,%q)=%v want %v", c.name, c.kind, c.value, c.unit, got, c.want)
		}
	}
}

func TestFactorOfAndCo2e(t *testing.T) {
	if got := factorOf(KindElectricity); !near(got, 0.0005703) {
		t.Errorf("factorOf(electricity)=%v want 0.0005703", got)
	}
	if got := factorOf("  ELECTRICITY "); !near(got, 0.0005703) {
		t.Errorf("factorOf 应忽略大小写与空白，got %v", got)
	}
	if got := factorOf("unknown"); got != 0 {
		t.Errorf("未知类型因子应为 0，got %v", got)
	}
	if got := co2eOf(KindElectricity, 1000, "kW·h"); !near(got, 0.5703) {
		t.Errorf("co2eOf(electricity,1000)=%v want 0.5703", got)
	}
	if got := co2eOf(KindElectricity, 1.5, "MWh"); !near(got, 0.85545) {
		t.Errorf("co2eOf(electricity,1.5,MWh)=%v want 0.85545", got)
	}
	if got := co2eOf(KindGas, 10, "m³"); !near(got, 0.021622) {
		t.Errorf("co2eOf(gas,10)=%v want 0.021622", got)
	}
	if got := co2eOf(KindWater, 1000, "L"); !near(got, 0.000344) {
		t.Errorf("co2eOf(water,1000L)=%v want 0.000344", got)
	}
}

func TestKindHelpers(t *testing.T) {
	if !isKnownKind(" electricity ") || isKnownKind("steam2") {
		t.Fatal("isKnownKind 结果不符合预期")
	}
	if canonicalUnit(KindSteam) != UnitTon || canonicalUnit("x") != "" {
		t.Fatal("canonicalUnit 结果不符合预期")
	}
	if kindLabel(KindGas) != "天然气" || kindLabel("x") != "x" {
		t.Fatal("kindLabel 结果不符合预期")
	}
}

func TestSummarizeAggregates(t *testing.T) {
	rows := []aggRow{
		newAggRow("1号平房仓", KindElectricity, 1000, 600, "kW·h", date(2026, 1, 5)),
		newAggRow("1号平房仓", KindElectricity, 1500, 900, "kW·h", date(2026, 3, 5)),
		newAggRow("2号浅圆仓", KindGas, 200, 400, "m³", date(2026, 1, 20)),
		newAggRow("", KindWater, 5, 0, "t", date(2026, 3, 2)),
	}
	totals, byWarehouse, trend, co2eTotal := summarize(rows)

	if len(totals) != 3 || totals[0].Kind != KindElectricity || totals[1].Kind != KindWater || totals[2].Kind != KindGas {
		t.Fatalf("totals 顺序或数量不对: %+v", totals)
	}
	if !near(totals[0].Value, 2500) || !near(totals[0].Cost, 1500) || !near(totals[0].CO2e, 1.4258) {
		t.Errorf("electricity 汇总不对: %+v", totals[0])
	}
	if totals[0].Unit != UnitKWh {
		t.Errorf("electricity 单位应为 %s，got %s", UnitKWh, totals[0].Unit)
	}
	if !near(totals[1].Value, 5) || !near(totals[1].CO2e, 0.0017) {
		t.Errorf("water 汇总不对: %+v", totals[1])
	}
	if !near(totals[2].CO2e, 0.4324) {
		t.Errorf("gas 汇总不对: %+v", totals[2])
	}
	if !near(co2eTotal, 1.8599) {
		t.Errorf("co2eTotal=%v want 1.8599", co2eTotal)
	}

	if len(byWarehouse) != 3 || byWarehouse[0].Warehouse != "1号平房仓" || byWarehouse[1].Warehouse != "2号浅圆仓" || byWarehouse[2].Warehouse != "" {
		t.Fatalf("byWarehouse 顺序不对: %+v", byWarehouse)
	}
	if !near(byWarehouse[0].Value, 2500) || !near(byWarehouse[0].CO2e, 1.4258) {
		t.Errorf("byWarehouse[0] 不对: %+v", byWarehouse[0])
	}

	if len(trend) != 3 {
		t.Fatalf("trend 长度应为 3（补齐空月），got %d: %+v", len(trend), trend)
	}
	if trend[0].Period != "2026-01" || !near(trend[0].Value, 1200) || !near(trend[0].CO2e, 1.0027) {
		t.Errorf("trend[0] 不对: %+v", trend[0])
	}
	if trend[1].Period != "2026-02" || trend[1].Value != 0 || trend[1].CO2e != 0 {
		t.Errorf("trend[1] 应为空月 0: %+v", trend[1])
	}
	if trend[2].Period != "2026-03" || !near(trend[2].Value, 1505) || !near(trend[2].CO2e, 0.8572) {
		t.Errorf("trend[2] 不对: %+v", trend[2])
	}
}

func TestSummarizeEmpty(t *testing.T) {
	totals, byWarehouse, trend, co2eTotal := summarize(nil)
	if totals == nil || byWarehouse == nil || trend == nil {
		t.Fatal("空数据应返回空切片而不是 nil（前端可直接遍历）")
	}
	if len(totals) != 0 || len(byWarehouse) != 0 || len(trend) != 0 || co2eTotal != 0 {
		t.Fatalf("空数据汇总应为全空: %+v %+v %+v %v", totals, byWarehouse, trend, co2eTotal)
	}
}

func TestDayBounds(t *testing.T) {
	start, end := dayBounds(nil, nil)
	if start != nil || end != nil {
		t.Fatal("两端为空应不限范围")
	}

	from := time.Date(2026, 3, 1, 17, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 5, 9, 0, 0, 0, time.UTC)
	start, end = dayBounds(&from, &to)
	if start == nil || end == nil {
		t.Fatal("两端非空应给出边界")
	}
	if !start.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("start 应归零到当天 00:00，got %v", start)
	}
	if !end.Equal(time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("end 应取次日 00:00（闭区间），got %v", end)
	}
	inside := time.Date(2026, 3, 5, 23, 59, 0, 0, time.UTC)
	outside := time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)
	if inside.Before(*start) || !inside.Before(*end) {
		t.Error("结束日当天应被包含")
	}
	if outside.Before(*end) {
		t.Error("结束日次日不应被包含")
	}

	onlyFrom, _ := dayBounds(&from, nil)
	if onlyFrom == nil {
		t.Fatal("只给起始日期时 start 不应为空")
	}
	if _, onlyTo := dayBounds(nil, &to); onlyTo == nil {
		t.Fatal("只给结束日期时 end 不应为空")
	}
}

func TestEnergyPerStock(t *testing.T) {
	if got := energyPerStock(2400, 12000); !near(got, 0.2) {
		t.Errorf("energyPerStock(2400,12000)=%v want 0.2", got)
	}
	if got := energyPerStock(2400, 0); got != 0 {
		t.Errorf("储粮为 0 时应降级为 0，got %v", got)
	}
	if got := energyPerStock(0, 0); got != 0 {
		t.Errorf("双 0 应为 0，got %v", got)
	}
}

func TestNormalizeUnit(t *testing.T) {
	if got := normalizeUnit(" kWh "); got != UnitKWh {
		t.Errorf("normalizeUnit(kWh)=%q want %q", got, UnitKWh)
	}
	if got := normalizeUnit("m3"); got != UnitM3 {
		t.Errorf("normalizeUnit(m3)=%q want %q", got, UnitM3)
	}
	if got := normalizeUnit("吨"); got != UnitTon {
		t.Errorf("normalizeUnit(吨)=%q want %q", got, UnitTon)
	}
	if got := normalizeUnit("桶"); got != "桶" {
		t.Errorf("未知单位应原样返回，got %q", got)
	}
}
