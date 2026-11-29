package graincond

import (
	"context"
	"time"
)

// Sample 是一次采集到的粮情读数。
type Sample struct {
	Device    string    `json:"device"`
	Warehouse string    `json:"warehouse"`
	Metric    string    `json:"metric"`
	Value     float64   `json:"value"`
	Unit      string    `json:"unit"`
	At        time.Time `json:"at"`
}

// Collector 是粮情采集的统一抽象：P0 用模拟器，P1 换成真实协议驱动而不改上层。
type Collector interface {
	Name() string
	Collect(ctx context.Context) ([]Sample, error)
}

// Simulator 是 P0 的模拟采集器：产出确定性的示例读数，便于无真实设备时联调。
type Simulator struct{}

// Name 返回采集器标识。
func (Simulator) Name() string { return "simulator" }

// Collect 产出一组示例读数。
func (Simulator) Collect(_ context.Context) ([]Sample, error) {
	now := time.Now()
	return []Sample{
		{Device: "sim-1", Warehouse: "1号仓", Metric: "temperature", Value: 22.5, Unit: "℃", At: now},
		{Device: "sim-1", Warehouse: "1号仓", Metric: "humidity", Value: 63.0, Unit: "%", At: now},
		{Device: "sim-1", Warehouse: "1号仓", Metric: "co2", Value: 480.0, Unit: "ppm", At: now},
		{Device: "sim-1", Warehouse: "1号仓", Metric: "ph3", Value: 0.0, Unit: "ppm", At: now},
	}, nil
}
