package driver

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

// Serial 是 P1 的「原生串口」驱动：直接打开 Linux 串口设备（如 /dev/ttyS0、/dev/ttyUSB0），
// 复用 RS485 的 Modbus/RTU 组帧、CRC16 与解码逻辑，仅把传输层换成串口文件描述符。
//
// 零新增依赖：Linux 用 syscall 直接做 termios（8N1 + 原始模式）配置（见 serial_linux.go）；
// 其它平台返回 ErrNotImplemented（见 serial_other.go，现场目标平台为麒麟 V10，即 Linux）。
//
// 测点地址串（Point.Addr）：
//
//	device=/dev/ttyS0;baud=9600;databits=8;parity=n;stopbits=1;slave=1;func=03;reg=0x0000;len=1
//
// 键说明：
//   - device   必填，串口设备路径（须形如 /dev/...）；缺失或不是设备路径返回 ErrNotConfigured。
//   - baud     可选，仅支持 9600/19200/38400/57600/115200，默认 9600；非法值返回 ErrBadAddress。
//   - databits 可选，数据位 5..8，默认 8；越界返回 ErrBadAddress。
//   - parity   可选，校验位 n/none（无）、e/even（偶）、o/odd（奇），默认 n；非法值返回 ErrBadAddress。
//   - stopbits 可选，停止位 1/2，默认 1；非法值返回 ErrBadAddress。
//   - slave/func/reg/len/signed/scale/decimals 语义同 RS485 驱动（见 rs485.go）。
//
// 实现方式：按 Point 打开串口得到 net.Conn，再把该 Point 的 device 段改写为 device=tcp://serial，
// 交给 RS485{Dial: 返回该 conn} 跑一次现成的 RTU 事务（组帧/CRC/解码/换算），读完后关闭串口。
// 这样 rs485.go 一行都不用改，串口只是 RS485 的一个「本地 endpoint」。
type Serial struct {
	// Timeout 是单次请求超时；为 0 时由 RS485 回退到其默认值（5s）。
	Timeout time.Duration
}

// Name 返回驱动标识。
func (Serial) Name() string { return "serial" }

// Read 对每个测点打开串口设备，复用 RS485/RTU 事务读取寄存器并返回工程量样本。
// 未提供测点或地址缺失返回分类错误，绝不 panic。
func (s Serial) Read(ctx context.Context, points []Point) ([]Sample, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("%w: serial 未提供测点，无可寻址的 device", ErrNotConfigured)
	}
	var collected []Sample
	for _, p := range points {
		cfg, err := parseSerialAddr(p)
		if err != nil {
			return collected, err
		}
		conn, err := openSerialPort(cfg)
		if err != nil {
			return collected, fmt.Errorf("serial: 打开串口 %s 失败: %w", cfg.Endpoint, err)
		}
		// 把 device=<原值> 改写为 device=tcp://serial，其余键原样保留，复用 RS485 的 RTU 事务。
		translated := p
		translated.Addr = translateSerialAddr(p.Addr)
		rtu := RS485{
			Dial:    func(context.Context, string) (net.Conn, error) { return conn, nil },
			Timeout: s.Timeout,
		}
		samples, readErr := rtu.Read(ctx, []Point{translated})
		_ = conn.Close()
		if readErr != nil {
			return collected, readErr
		}
		collected = append(collected, samples...)
	}
	return collected, nil
}

// serialConfig 是一次原生串口采集所需的链路参数（由测点地址串解析得到）。
type serialConfig struct {
	Endpoint string // 串口设备路径，如 /dev/ttyS0
	Baud     int    // 波特率
	Databits int    // 数据位
	Parity   string // 校验位：n/e/o
	Stopbits int    // 停止位
}

// serialBauds 是支持的波特率集合（与 serial_linux.go 的 Bxxx 映射一致）。
var serialBauds = map[int]bool{9600: true, 19200: true, 38400: true, 57600: true, 115200: true}

// parseSerialAddr 解析测点地址串为串口链路参数：缺 device / 非设备路径返回 ErrNotConfigured，
// baud/databits/parity/stopbits 非法返回 ErrBadAddress。
func parseSerialAddr(p Point) (serialConfig, error) {
	m := ParseAddr(p.Addr)
	device := AddrString(m, "device", "")
	if device == "" {
		return serialConfig{}, fmt.Errorf("%w: serial 测点 %q 缺少 device（示例 device=/dev/ttyS0;baud=9600;slave=1;func=03;reg=0x0000）", ErrNotConfigured, p.Code)
	}
	if !strings.HasPrefix(device, "/dev/") {
		return serialConfig{}, fmt.Errorf("%w: serial 测点 %q 的 device=%q 不是串口设备路径（应形如 /dev/ttyS0）", ErrNotConfigured, p.Code, device)
	}
	baud, err := AddrInt(m, "baud", 9600)
	if err != nil {
		return serialConfig{}, err
	}
	if !serialBauds[baud] {
		return serialConfig{}, fmt.Errorf("%w: serial 波特率 baud=%d 不支持（仅 9600/19200/38400/57600/115200）", ErrBadAddress, baud)
	}
	databits, err := AddrInt(m, "databits", 8)
	if err != nil {
		return serialConfig{}, err
	}
	if databits < 5 || databits > 8 {
		return serialConfig{}, fmt.Errorf("%w: serial 数据位 databits=%d 非法（仅 5..8）", ErrBadAddress, databits)
	}
	parity := strings.ToLower(AddrString(m, "parity", "n"))
	switch parity {
	case "n", "none":
		parity = "n"
	case "e", "even":
		parity = "e"
	case "o", "odd":
		parity = "o"
	default:
		return serialConfig{}, fmt.Errorf("%w: serial 校验位 parity=%q 非法（仅 n/e/o）", ErrBadAddress, parity)
	}
	stopbits, err := AddrInt(m, "stopbits", 1)
	if err != nil {
		return serialConfig{}, err
	}
	if stopbits != 1 && stopbits != 2 {
		return serialConfig{}, fmt.Errorf("%w: serial 停止位 stopbits=%d 非法（仅 1 或 2）", ErrBadAddress, stopbits)
	}
	return serialConfig{Endpoint: device, Baud: baud, Databits: databits, Parity: parity, Stopbits: stopbits}, nil
}

// translateSerialAddr 把地址串里的 device=<原值> 段改写为 device=tcp://serial，其余段原样保留：
// 交给 RS485 驱动时它只当做一个普通串口服务器 endpoint，从而复用现成的 RTU 组帧/CRC/解码。
func translateSerialAddr(addr string) string {
	segs := strings.Split(addr, ";")
	for i, seg := range segs {
		trimmed := strings.TrimSpace(seg)
		j := strings.IndexByte(trimmed, '=')
		if j <= 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(trimmed[:j]), "device") {
			segs[i] = "device=tcp://serial"
		}
	}
	return strings.Join(segs, ";")
}

// 自注册，使注册表开箱即可枚举到 serial 驱动（零值即可用）。
func init() {
	_ = Register(Serial{})
}
