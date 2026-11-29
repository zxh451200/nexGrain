package graincond

import (
	"context"
	"testing"
	"time"
)

// TestSimulatorName 校验模拟采集器的标识。
func TestSimulatorName(t *testing.T) {
	var col Collector = Simulator{}
	if got := col.Name(); got != "simulator" {
		t.Fatalf("Simulator.Name()=%q, 期望 %q", got, "simulator")
	}
}

// TestSimulatorCollect 校验采集产出：不为空、点数合理、字段齐全、无 panic。
func TestSimulatorCollect(t *testing.T) {
	var col Collector = Simulator{}

	samples, err := col.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect 返回错误: %v", err)
	}
	if len(samples) == 0 {
		t.Fatal("Collect 返回空样本")
	}
	if len(samples) > 100 {
		t.Fatalf("样本点数不合理: %d", len(samples))
	}

	seenMetric := make(map[string]bool)
	for i, s := range samples {
		if s.Device == "" {
			t.Errorf("第 %d 条样本 Device 为空", i)
		}
		if s.Warehouse == "" {
			t.Errorf("第 %d 条样本 Warehouse 为空", i)
		}
		if s.Metric == "" {
			t.Errorf("第 %d 条样本 Metric 为空", i)
		}
		if s.Unit == "" {
			t.Errorf("第 %d 条样本 Unit 为空", i)
		}
		if s.At.IsZero() {
			t.Errorf("第 %d 条样本 At 为零值时间", i)
		}
		seenMetric[s.Metric] = true
	}

	for _, m := range []string{"temperature", "humidity", "co2", "ph3"} {
		if !seenMetric[m] {
			t.Errorf("缺少指标 %q 的样本", m)
		}
	}
}

// TestSimulatorCollectRepeatable 重复采集应稳定产出、时间单调不倒退，且不 panic。
func TestSimulatorCollectRepeatable(t *testing.T) {
	col := Simulator{}

	first, err := col.Collect(context.Background())
	if err != nil {
		t.Fatalf("首次采集错误: %v", err)
	}
	time.Sleep(2 * time.Millisecond)
	second, err := col.Collect(context.Background())
	if err != nil {
		t.Fatalf("二次采集错误: %v", err)
	}
	if len(first) != len(second) {
		t.Fatalf("两次采集点数不一致: %d vs %d", len(first), len(second))
	}
	if second[0].At.Before(first[0].At) {
		t.Errorf("二次采集时间早于首次: %v < %v", second[0].At, first[0].At)
	}
}
