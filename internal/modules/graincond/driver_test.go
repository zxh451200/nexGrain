package graincond

import (
	"context"
	"strings"
	"testing"
	"time"

	"nextgrain--git/internal/x/driver"
)

// fakeDriver 是内存假驱动：Read 返回预设样本，用于验证 DriverCollector 的字段映射。
type fakeDriver struct {
	name    string
	got     []driver.Point
	samples []driver.Sample
}

func (f *fakeDriver) Name() string { return f.name }

func (f *fakeDriver) Read(_ context.Context, points []driver.Point) ([]driver.Sample, error) {
	f.got = points
	return f.samples, nil
}

// TestDriverCollectorMapping 校验驱动读数到粮情采样的字段映射（含单位回退与测点透传）。
func TestDriverCollectorMapping(t *testing.T) {
	at := time.Date(2026, 10, 18, 8, 30, 0, 0, time.UTC)
	fake := &fakeDriver{
		name: "fake",
		samples: []driver.Sample{
			{Point: "sim-1", Value: 22.5, Unit: "", At: at},  // 单位为空：回退到测点单位
			{Point: "sim-1", Value: 63.0, Unit: "%", At: at}, // 驱动已给单位：以驱动为准
		},
	}
	points := []driver.Point{{Code: "sim-1", Metric: "temperature", Unit: "℃"}}
	col := DriverCollector{d: fake, points: points}

	if got := col.Name(); got != "fake" {
		t.Fatalf("Name()=%q, 期望 %q", got, "fake")
	}

	out, err := col.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect 错误: %v", err)
	}
	if len(fake.got) != len(points) || fake.got[0].Code != "sim-1" {
		t.Fatalf("驱动未收到配置的测点: %+v", fake.got)
	}
	if len(out) != 2 {
		t.Fatalf("映射后样本数=%d, 期望 2", len(out))
	}

	first := out[0]
	if first.Device != "sim-1" {
		t.Errorf("Device=%q, 期望 %q", first.Device, "sim-1")
	}
	if first.Metric != "temperature" {
		t.Errorf("Metric=%q, 期望 %q", first.Metric, "temperature")
	}
	if first.Value != 22.5 {
		t.Errorf("Value=%v, 期望 22.5", first.Value)
	}
	if first.Unit != "℃" {
		t.Errorf("Unit=%q, 期望回退为测点单位 %q", first.Unit, "℃")
	}
	if !first.At.Equal(at) {
		t.Errorf("At=%v, 期望 %v", first.At, at)
	}
	if out[1].Unit != "%" {
		t.Errorf("驱动自带单位应保留, 得到 %q", out[1].Unit)
	}
}

// TestDriverCollectorEquivalentToSimulatorFields 校验同样的读数经驱动接缝映射后，
// 与 Simulator 的字段语义一致（Device/Metric/Value/Unit/At 等价；仓号由驱动接缝不承载）。
func TestDriverCollectorEquivalentToSimulatorFields(t *testing.T) {
	at := time.Now()
	fake := &fakeDriver{
		name:    "equiv",
		samples: []driver.Sample{{Point: "sim-1", Value: 22.5, Unit: "℃", At: at}},
	}
	col := DriverCollector{d: fake, points: []driver.Point{{Code: "sim-1", Metric: "temperature", Unit: "℃"}}}

	out, err := col.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect 错误: %v", err)
	}
	sim, err := Simulator{}.Collect(context.Background())
	if err != nil {
		t.Fatalf("Simulator.Collect 错误: %v", err)
	}
	if len(out) == 0 || len(sim) == 0 {
		t.Fatal("样本为空，无法比较")
	}

	if out[0].Device != sim[0].Device {
		t.Errorf("Device=%q 与 Simulator %q 不等价", out[0].Device, sim[0].Device)
	}
	if out[0].Metric != sim[0].Metric {
		t.Errorf("Metric=%q 与 Simulator %q 不等价", out[0].Metric, sim[0].Metric)
	}
	if out[0].Value != sim[0].Value {
		t.Errorf("Value=%v 与 Simulator %v 不等价", out[0].Value, sim[0].Value)
	}
	if out[0].Unit != sim[0].Unit {
		t.Errorf("Unit=%q 与 Simulator %q 不等价", out[0].Unit, sim[0].Unit)
	}
	if out[0].At.IsZero() {
		t.Error("At 为零值时间")
	}
}

// TestNewCollectorSimulator 校验缺省与显式 "simulator" 均返回 P0 模拟器。
func TestNewCollectorSimulator(t *testing.T) {
	for _, name := range []string{"", "simulator"} {
		col, err := NewCollector(name)
		if err != nil {
			t.Fatalf("NewCollector(%q) 错误: %v", name, err)
		}
		if col.Name() != "simulator" {
			t.Fatalf("NewCollector(%q).Name()=%q, 期望 %q", name, col.Name(), "simulator")
		}
	}
}

// TestNewCollectorUnknown 校验未知采集器返回可读错误。
func TestNewCollectorUnknown(t *testing.T) {
	_, err := NewCollector("no-such-collector")
	if err == nil {
		t.Fatal("未知采集器应返回错误")
	}
	if !strings.Contains(err.Error(), "no-such-collector") {
		t.Errorf("错误信息应包含名称, 得到: %v", err)
	}
}

// TestNewCollectorRegisteredDriver 校验驱动注册表里的驱动可被选择（占位驱动开箱即可枚举）。
func TestNewCollectorRegisteredDriver(t *testing.T) {
	col, err := NewDriverCollector("modbus")
	if err != nil {
		t.Fatalf("NewDriverCollector(modbus) 错误: %v", err)
	}
	if col.Name() != "modbus" {
		t.Fatalf("Name()=%q, 期望 %q", col.Name(), "modbus")
	}
	if _, err := col.Collect(context.Background()); err == nil {
		t.Error("占位驱动应返回未实现错误")
	}
}

// TestAvailableCollectors 校验可用列表含 simulator，且覆盖驱动注册表。
func TestAvailableCollectors(t *testing.T) {
	names := AvailableCollectors()
	if len(names) == 0 || names[0] != "simulator" {
		t.Fatalf("首个采集器应为 simulator, 得到 %v", names)
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	for _, want := range driver.Names() {
		if !set[want] {
			t.Errorf("可用列表缺少驱动 %q: %v", want, names)
		}
	}
}
