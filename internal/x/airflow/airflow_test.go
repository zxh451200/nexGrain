package airflow

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

// baseConfig 是一份典型地槽通风配置（尺寸 10×6×4 m，稻谷，中等风量）。
func baseConfig() Config {
	return Config{
		LengthM:       10,
		WidthM:        6,
		HeightM:       4,
		Grain:         "稻谷",
		Duct:          DuctFloor,
		DuctCount:     1,
		FanFlowM3H:    3000,
		FanPressurePa: 1200,
		AirTempC:      12,
		GrainTempC:    24,
		TargetTempC:   18,
		MoisturePct:   13.5,
		DurationH:     12,
	}
}

// TestSimulateBadConfig 覆盖非法配置：零 / 负尺寸、负风量、NaN 都应返回 ErrBadConfig。
func TestSimulateBadConfig(t *testing.T) {
	cases := []struct {
		name string
		mut  func(c *Config)
	}{
		{"长度为 0", func(c *Config) { c.LengthM = 0 }},
		{"宽度为负", func(c *Config) { c.WidthM = -3 }},
		{"高度为 0", func(c *Config) { c.HeightM = 0 }},
		{"长度为 NaN", func(c *Config) { c.LengthM = math.NaN() }},
		{"风量为负", func(c *Config) { c.FanFlowM3H = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := baseConfig()
			tc.mut(&cfg)
			if _, err := Simulate(cfg); !errors.Is(err, ErrBadConfig) {
				t.Fatalf("期望 ErrBadConfig，实际 err=%v", err)
			}
		})
	}
}

// TestSimulateTypical 覆盖典型地槽通风：网格、矢量、可达风量比与数值范围都应合理。
func TestSimulateTypical(t *testing.T) {
	base := baseConfig()
	res, err := Simulate(base)
	if err != nil {
		t.Fatalf("典型配置不应报错: %v", err)
	}
	if res.GridX <= 0 || res.GridY <= 0 || res.GridZ <= 0 {
		t.Fatalf("网格应全为正: %+v", res)
	}
	want := res.GridX * res.GridY * res.GridZ
	if len(res.Vectors) != want {
		t.Fatalf("矢量数 %d != GridX*GridY*GridZ=%d", len(res.Vectors), want)
	}
	if res.AchievableFlowRatio <= 0 || res.AchievableFlowRatio > 1 {
		t.Fatalf("可达风量比应落在 (0,1]，实际 %v", res.AchievableFlowRatio)
	}
	if res.AvgSpeed < 0 || res.MaxSpeed < res.AvgSpeed {
		t.Fatalf("速度应 0<=Avg<=Max: avg=%v max=%v", res.AvgSpeed, res.MaxSpeed)
	}
	if res.Efficiency < 0 || res.Efficiency > 1 {
		t.Fatalf("效率应落在 [0,1]，实际 %v", res.Efficiency)
	}
	if res.PredictedTempC < base.AirTempC {
		t.Fatalf("预测粮温不应低于进风温度: %v", res.PredictedTempC)
	}
	if res.FrontHeightM < 0 || res.FrontHeightM > base.HeightM {
		t.Fatalf("冷却前沿应落在 [0,H]，实际 %v", res.FrontHeightM)
	}
	if len(res.DeadZones) > maxDead {
		t.Fatalf("死角条目应 <=%d，实际 %d", maxDead, len(res.DeadZones))
	}
}

// TestSimulateInsufficientPressure 风机全压不足时应给出 Warning 且可达风量比 < 1。
func TestSimulateInsufficientPressure(t *testing.T) {
	cfg := baseConfig()
	cfg.FanPressurePa = 0.5 // 远低于床层阻力
	res, err := Simulate(cfg)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if res.AchievableFlowRatio >= 1 {
		t.Fatalf("全压不足时可达风量比应 <1，实际 %v", res.AchievableFlowRatio)
	}
	if !hasWarning(res.Warnings, "全压不足") {
		t.Fatalf("缺少全压不足 Warning: %v", res.Warnings)
	}
}

// TestSimulateNoCooling 进风温度不低于粮温时应给出「无法降温」Warning。
func TestSimulateNoCooling(t *testing.T) {
	cfg := baseConfig()
	cfg.AirTempC = cfg.GrainTempC + 3 // 进风比粮温还高
	res, err := Simulate(cfg)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if !hasWarning(res.Warnings, "无法降温") {
		t.Fatalf("缺少无法降温 Warning: %v", res.Warnings)
	}
	if res.CoolingHours != 0 {
		t.Fatalf("无法降温时冷却时长应为 0，实际 %v", res.CoolingHours)
	}
}

// TestSimulateDeterministic 相同输入两次结果必须完全一致（纯函数、确定性）。
func TestSimulateDeterministic(t *testing.T) {
	a, err := Simulate(baseConfig())
	if err != nil {
		t.Fatalf("首次仿真报错: %v", err)
	}
	b, err := Simulate(baseConfig())
	if err != nil {
		t.Fatalf("二次仿真报错: %v", err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("相同输入两次结果不一致")
	}
}

// TestDefaultFillsGrainProps 校验 Default 按粮种补齐物性，并保留显式给出的值。
func TestDefaultFillsGrainProps(t *testing.T) {
	got := Default(Config{Grain: "小麦"})
	if got.Porosity <= 0 || got.BulkDensity <= 0 || got.ParticleMM <= 0 {
		t.Fatalf("小麦物性未被补齐: %+v", got)
	}
	if got.Duct != DuctFloor || got.DuctCount != 1 {
		t.Fatalf("风道缺省不正确: %+v", got)
	}
	kept := Default(Config{Grain: "玉米", Porosity: 0.6})
	if kept.Porosity != 0.6 {
		t.Fatalf("显式孔隙率被覆盖: %v", kept.Porosity)
	}
}

func hasWarning(list []string, sub string) bool {
	for _, w := range list {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}
