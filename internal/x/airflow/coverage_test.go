package airflow

import (
	"math"
	"testing"
)

// TestDefaultUnknownGrainFallback 覆盖未知粮种回退到默认物性的分支。
func TestDefaultUnknownGrainFallback(t *testing.T) {
	got := Default(Config{Grain: "藜麦"})
	if got.Porosity != defaultGrainProps.porosity ||
		got.BulkDensity != defaultGrainProps.bulkDensity ||
		got.ParticleMM != defaultGrainProps.particleMM {
		t.Fatalf("未知粮种应回退默认物性，得到 %+v", got)
	}
	if got.Duct != DuctFloor || got.DuctCount != 1 {
		t.Fatalf("未知粮种仍应补齐风道缺省，得到 %+v", got)
	}
}

// TestSimulateZeroFanPressure 覆盖「全压为零」与「无有效气流」两个 Warning 分支。
func TestSimulateZeroFanPressure(t *testing.T) {
	cfg := baseConfig()
	cfg.FanPressurePa = 0 // <=0 走 ratio=0 分支，随后 flowM3S 归零
	res, err := Simulate(cfg)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if res.AchievableFlowRatio != 0 {
		t.Fatalf("全压为零时可达风量比应为 0，实际 %v", res.AchievableFlowRatio)
	}
	if !hasWarning(res.Warnings, "全压不足") {
		t.Fatalf("缺少全压不足 Warning: %v", res.Warnings)
	}
	if !hasWarning(res.Warnings, "无有效气流") {
		t.Fatalf("缺少无有效气流 Warning: %v", res.Warnings)
	}
	if res.CoolingHours != 0 {
		t.Fatalf("无有效气流时冷却时长应为 0，实际 %v", res.CoolingHours)
	}
}

// TestDuctFieldBranches 直接覆盖三种风道形式（含垂直管中心退化）与未知形式回退。
func TestDuctFieldBranches(t *testing.T) {
	w, ux, uy, uz := ductField(DuctSurface, 0.5, 0.2, 0.1, 0.1)
	if uz != -1 || ux != 0 || uy != 0 || w <= 0 {
		t.Fatalf("surface 方向应为 -Z：w=%v ux=%v uy=%v uz=%v", w, ux, uy, uz)
	}

	w, ux, uy, uz = ductField(DuctVertical, 0.3, 0, 0, 0) // 位于管轴中心 r<1e-9
	if uz != 1 || ux != 0 || uy != 0 || w <= 0 {
		t.Fatalf("vertical 中心应向上：w=%v ux=%v uy=%v uz=%v", w, ux, uy, uz)
	}

	w, ux, uy, uz = ductField(DuctVertical, 0.3, 0.4, 0.3, 0.4) // 非中心：沿径向
	if uz != 0 || ux <= 0 || uy <= 0 || w <= 0 {
		t.Fatalf("vertical 非中心应沿径向：w=%v ux=%v uy=%v uz=%v", w, ux, uy, uz)
	}

	if _, _, _, uz = ductField(DuctFloor, 0.2, 0.3, 0, 0); uz != 1 {
		t.Fatalf("floor 方向应为 +Z，得到 %v", uz)
	}
	if _, _, _, uz = ductField(DuctKind("unknown"), 0.2, 0.3, 0, 0); uz != 1 {
		t.Fatalf("未知形式应回退 floor(+Z)，得到 %v", uz)
	}
}

// TestClampHelpers 覆盖 clampW / clamp / clampInt / round 的边角分支。
func TestClampHelpers(t *testing.T) {
	if got := clampW(-0.5); got != 0 {
		t.Fatalf("clampW(-0.5)=%v，期望 0", got)
	}
	if got := clampW(0.5); got != 0.5 {
		t.Fatalf("clampW(0.5)=%v，期望 0.5", got)
	}

	if got := clamp(math.NaN(), 1, 2); got != 1 {
		t.Fatalf("clamp(NaN,1,2)=%v，期望 lo=1", got)
	}
	if got := clamp(5, 1, 2); got != 2 {
		t.Fatalf("clamp(5,1,2)=%v，期望 hi=2", got)
	}
	if got := clamp(1.5, 1, 2); got != 1.5 {
		t.Fatalf("clamp(1.5,1,2)=%v，期望 1.5", got)
	}

	if got := clampInt(0, 3, 8); got != 3 {
		t.Fatalf("clampInt(0,3,8)=%v，期望 lo=3", got)
	}
	if got := clampInt(9, 3, 8); got != 8 {
		t.Fatalf("clampInt(9,3,8)=%v，期望 hi=8", got)
	}
	if got := clampInt(5, 3, 8); got != 5 {
		t.Fatalf("clampInt(5,3,8)=%v，期望 5", got)
	}

	if got := round(math.NaN(), 2); got != 0 {
		t.Fatalf("round(NaN,2)=%v，期望 0", got)
	}
	if got := round(math.Inf(1), 2); got != 0 {
		t.Fatalf("round(+Inf,2)=%v，期望 0", got)
	}
	if got := round(1.23456, 4); got != 1.2346 {
		t.Fatalf("round(1.23456,4)=%v，期望 1.2346", got)
	}
}
