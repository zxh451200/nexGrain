package graincond

import (
	"context"
	"fmt"

	"nextgrain--git/internal/x/driver"
)

// DriverCollector 把 internal/x/driver 的协议驱动接缝适配为 graincond 的 Collector：
// P1 的真实驱动（Modbus/MQTT/RS485 等）实现 driver.Driver，这里负责读取测点并映射为粮情采样；
// P0 默认仍走 Simulator，行为不变。
type DriverCollector struct {
	d      driver.Driver
	points []driver.Point
}

// Name 返回底层驱动的标识，作为采集器名。
func (c DriverCollector) Name() string { return c.d.Name() }

// Collect 读取配置的测点并把驱动读数映射为粮情采样，字段语义与 Simulator 保持一致：
//   - Device    ← 驱动读数所属测点编码（Sample.Point），标识设备/测点；
//   - Metric    ← 按测点编码在配置的 points 中解析出的指标；解析不到时回退为测点编码；
//   - Value     ← 驱动读数 Sample.Value；
//   - Unit      ← 驱动读数 Sample.Unit，为空时回退为测点配置的单位；
//   - At        ← 驱动读数 Sample.At；
//   - Warehouse ← 驱动接缝不携带仓号，留空，由上层按需补全。
func (c DriverCollector) Collect(ctx context.Context) ([]Sample, error) {
	raw, err := c.d.Read(ctx, c.points)
	if err != nil {
		return nil, err
	}
	// 测点编码 → 测点配置，用于补齐指标与单位。
	byCode := make(map[string]driver.Point, len(c.points))
	for _, p := range c.points {
		byCode[p.Code] = p
	}
	out := make([]Sample, 0, len(raw))
	for _, s := range raw {
		metric := s.Point
		unit := s.Unit
		if p, ok := byCode[s.Point]; ok {
			if p.Metric != "" {
				metric = p.Metric
			}
			if unit == "" {
				unit = p.Unit
			}
		}
		out = append(out, Sample{
			Device: s.Point,
			Metric: metric,
			Value:  s.Value,
			Unit:   unit,
			At:     s.At,
		})
	}
	return out, nil
}

// NewDriverCollectorWithPoints 按名字从驱动注册表取驱动并携带测点包装为 Collector；未知名称返回可读错误。
// points 一般来自「设备点表」（表 device_point，见 internal/x/point 与 docs-biz/05-点表模板.md）。
func NewDriverCollectorWithPoints(name string, points []driver.Point) (Collector, error) {
	d, ok := driver.Get(name)
	if !ok {
		return nil, fmt.Errorf("graincond: 未知采集器 %q（可用驱动：%v）", name, driver.Names())
	}
	return DriverCollector{d: d, points: points}, nil
}

// NewDriverCollector 与 NewDriverCollectorWithPoints 相同，但不带测点（保留旧调用方式）。
func NewDriverCollector(name string) (Collector, error) {
	return NewDriverCollectorWithPoints(name, nil)
}

// NewCollector 按名字选择采集器：name 为空或 "simulator" 时返回 P0 的 Simulator，
// 否则走驱动注册表（P1，不带测点）。不传名字时仍是 Simulator，保证 P0 默认行为不变。
func NewCollector(name string) (Collector, error) { return NewCollectorWithPoints(name, nil) }

// NewCollectorWithPoints 与 NewCollector 相同，但把点表（启用测点）一并交给驱动（P1 真机接入）。
func NewCollectorWithPoints(name string, points []driver.Point) (Collector, error) {
	if name == "" || name == "simulator" {
		return Simulator{}, nil
	}
	return NewDriverCollectorWithPoints(name, points)
}

// AvailableCollectors 返回可用采集器名列表：P0 的 simulator 加驱动注册表里的全部驱动。
func AvailableCollectors() []string {
	return append([]string{"simulator"}, driver.Names()...)
}
