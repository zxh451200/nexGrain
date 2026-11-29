package airflow

import (
	"errors"
	"math"
	"testing"
)

// 本文件只新增测试、不改生产代码，补齐 airflow 可覆盖的临界分支：
//   - Kozeny-Carman 渗透率 dp^2 下溢为 0 时的兜底（perm -> 1e-12）；
//   - 极端 / 非有限输入的健壮性（NaN / +/-Inf / 超大 / 越界），任何输入都不应 panic。
//
// 说明：airflow.Simulate 里有三处工程上不可达的防御分支（radial 钳位、总单元数上限、
// 低速死角），其不可达性见下方注释，故本包语句覆盖率上限受其约束。

// TestSimulatePermeabilityFallback 覆盖渗透率兜底分支：等效粒径极小 -> dp^2 下溢为 0，
// perm 归零，公式回退到 1e-12，避免除零；结果仍为有限正值。
func TestSimulatePermeabilityFallback(t *testing.T) {
	cfg := baseConfig()
	cfg.ParticleMM = 1e-170 // dp=1e-173 m，dp^2 下溢为 0

	res, err := Simulate(cfg)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if math.IsNaN(res.PressureDropPa) || math.IsInf(res.PressureDropPa, 0) || res.PressureDropPa <= 0 {
		t.Fatalf("床层阻力应为有限正值，实际 %v", res.PressureDropPa)
	}
	if res.AchievableFlowRatio <= 0 || res.AchievableFlowRatio > 1 {
		t.Fatalf("可达风量比应落在 (0,1]，实际 %v", res.AchievableFlowRatio)
	}
	if res.AvgSpeed < 0 || res.MaxSpeed < res.AvgSpeed {
		t.Fatalf("速度应满足 0<=Avg<=Max: avg=%v max=%v", res.AvgSpeed, res.MaxSpeed)
	}
}

// TestSimulateExtremeInputsNoPanic 覆盖极端 / 非有限输入的健壮性：
// 每个用例要么返回 ErrBadConfig，要么给出内部一致的有限结果，绝不 panic。
func TestSimulateExtremeInputsNoPanic(t *testing.T) {
	cases := []struct {
		name string
		mut  func(c *Config)
	}{
		{"风量为 NaN", func(c *Config) { c.FanFlowM3H = math.NaN() }},
		{"风量为 +Inf", func(c *Config) { c.FanFlowM3H = math.Inf(1) }},
		{"风量为极大", func(c *Config) { c.FanFlowM3H = 1e300 }},
		{"长度为 +Inf", func(c *Config) { c.LengthM = math.Inf(1) }},
		{"全压为 +Inf", func(c *Config) { c.FanPressurePa = math.Inf(1) }},
		{"全压为负", func(c *Config) { c.FanPressurePa = -500 }},
		{"粒径极小", func(c *Config) { c.ParticleMM = 1e-170 }},
		{"粒径极大", func(c *Config) { c.ParticleMM = 1e300 }},
		{"超长粮层", func(c *Config) { c.HeightM = 1e6 }},
		{"超薄粮层", func(c *Config) { c.HeightM = 0.01 }},
		{"目标温度 NaN", func(c *Config) { c.TargetTempC = math.NaN() }},
		{"进风高于粮温极多", func(c *Config) { c.AirTempC = 80; c.GrainTempC = 5 }},
		{"时长极长", func(c *Config) { c.DurationH = 1e6 }},
		{"时长为负", func(c *Config) { c.DurationH = -5 }},
		{"未知风道", func(c *Config) { c.Duct = DuctKind("spiral") }},
		{"孔隙率越界", func(c *Config) { c.Porosity = 5 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := baseConfig()
			tc.mut(&cfg)

			res, err := Simulate(cfg) // 不应 panic
			if err != nil {
				if !errors.Is(err, ErrBadConfig) {
					t.Fatalf("仅允许 ErrBadConfig，实际 err=%v", err)
				}
				return
			}
			if got := res.GridX * res.GridY * res.GridZ; got != len(res.Vectors) {
				t.Fatalf("矢量数 %d != GridX*GridY*GridZ=%d", len(res.Vectors), got)
			}
			if len(res.DeadZones) > maxDead {
				t.Fatalf("死角条目应 <=%d，实际 %d", maxDead, len(res.DeadZones))
			}
			if res.Efficiency < 0 || res.Efficiency > 1 {
				t.Fatalf("气流效率应落在 [0,1]，实际 %v", res.Efficiency)
			}
		})
	}
}
