// Package driver 定义设备协议驱动的接缝（seam）：上一层的 graincond Collector 通过本包的
// 注册表选择协议驱动，从而不改动上层 UI/业务；P0 默认仍走 Simulator。
//
// P1 起本包提供三个最小可用的真实驱动（仅标准库，零新增依赖）：
//   - modbus：Modbus/TCP（MBAP + PDU），支持功能码 03 读保持寄存器 / 04 读输入寄存器；
//   - rs485： Modbus/RTU（含 CRC16），经串口服务器/网关的 TCP 通道（原生串口未实现，见 rs485.go）；
//   - mqtt：  MQTT 3.1.1 最小客户端（CONNECT / SUBSCRIBE QoS0 / 循环读 PUBLISH）。
//
// 三个驱动均可用零值注册并被枚举；未配置地址或地址非法时 Read 返回可读的分类错误
// （ErrNotConfigured / ErrBadAddress），绝不 panic。传输层可注入（DialFunc，见 modbus.go），
// 便于无硬件单测；默认实现为 net.DialTimeout("tcp", ...)。
package driver

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync"
	"time"
)

// ErrNotImplemented 表示该驱动尚未实现真实读取（P1 预留；三个驱动的真实实现落地后保留，
// 供其它扩展点或未来协议复用）。
var ErrNotImplemented = errors.New("driver: not implemented")

// ErrDuplicate 表示注册了同名驱动。
var ErrDuplicate = errors.New("driver: duplicate name")

// ErrNotConfigured 表示驱动缺少必要的连接配置（如未提供 ip / device / broker），无法发起采集。
var ErrNotConfigured = errors.New("driver: not configured")

// ErrBadAddress 表示测点地址串无法解析或字段取值非法（如缺 reg、func 越界）。
var ErrBadAddress = errors.New("driver: bad address")

// Sample 是一次针对某个测点的读数。
type Sample struct {
	Point string
	Value float64
	Unit  string
	At    time.Time
}

// Point 描述一个待采集的测点：编码、指标、单位与寻址/换算参数。
type Point struct {
	Code   string
	Metric string
	Unit   string
	// Addr 是协议内寻址串（见 docs-biz/05-点表模板.md §4），由各驱动按自身语法解析；
	// 例如 modbus "ip=192.168.1.10;unit=2;func=03;reg=0x0100"，mqtt 为纯 topic。
	Addr string
	// Scale 是原始读数到工程量的乘数；为零值时按 1 处理（不缩放）。
	Scale float64
	// Decimals 是换算后保留的小数位数；为 0 时不做取整。
	Decimals int
}

// Driver 是设备协议驱动的统一抽象：P1 的真实驱动（Modbus/MQTT/RS485 等）实现本接口，
// 由上层在 graincond 的 Collector 处接入，从而不改动上层 UI/业务。
type Driver interface {
	// Name 返回驱动唯一标识，用于注册表查找。
	Name() string
	// Read 读取给定测点的当前读数。
	Read(ctx context.Context, points []Point) ([]Sample, error)
}

// 注册表：进程内、线程安全。业务驱动在自己包的 init() 里 Register 即可被发现。
var (
	mu       sync.RWMutex
	registry = make(map[string]Driver)
)

// Register 注册一个驱动；重名返回 ErrDuplicate。
func Register(d Driver) error {
	if d == nil {
		return errors.New("driver: nil driver")
	}
	name := d.Name()
	if name == "" {
		return errors.New("driver: empty name")
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := registry[name]; dup {
		return ErrDuplicate
	}
	registry[name] = d
	return nil
}

// Get 按名字查找驱动。
func Get(name string) (Driver, bool) {
	mu.RLock()
	defer mu.RUnlock()
	d, ok := registry[name]
	return d, ok
}

// Names 返回全部已注册驱动的名字，按字典序排序，便于稳定展示与比较。
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// applyScale 把原始读数按 Scale（默认 1）缩放到工程量，并按 Decimals（默认 0，不取整）四舍五入。
func applyScale(raw, scale float64, decimals int) float64 {
	if scale == 0 {
		scale = 1
	}
	v := raw * scale
	if decimals > 0 {
		f := math.Pow10(decimals)
		v = math.Round(v*f) / f
	}
	return v
}
