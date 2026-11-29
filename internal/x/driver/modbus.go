package driver

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"time"
)

// DialFunc 建立一条到底层传输的 TCP 连接；为 nil 时调用方回退到 DialTCP。
// 三个 TCP 驱动（modbus / mqtt / rs485 串口服务器）共用此签名，便于无硬件单测注入假传输。
// 该类型与默认实现定义在 modbus.go，以避免 driver.go 引入网络依赖。
type DialFunc func(ctx context.Context, address string) (net.Conn, error)

// DialTCP 是 DialFunc 的默认实现：按 ctx 的 deadline 建连，无 deadline 时用 5s 超时。
var DialTCP DialFunc = func(ctx context.Context, address string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 5 * time.Second}
	return d.DialContext(ctx, "tcp", address)
}

// dialFor 统一处理默认 Dial 回退与读写超时设置。
func dialFor(ctx context.Context, dial DialFunc, timeout time.Duration, address string) (net.Conn, error) {
	if dial == nil {
		dial = DialTCP
	}
	conn, err := dial(ctx, address)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(deadlineFrom(ctx, timeout))
	return conn, nil
}

// deadlineFrom 取 ctx deadline；没有则用 timeout（<=0 时用 5s）从现在起算。
func deadlineFrom(ctx context.Context, timeout time.Duration) time.Time {
	if d, ok := ctx.Deadline(); ok {
		return d
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return time.Now().Add(timeout)
}

const (
	modbusTCPDefaultPort  = "502"
	modbusDefaultTimeout  = 5 * time.Second
	modbusMaxRegisters    = 125
	modbusFuncReadHolding = 0x03
	modbusFuncReadInput   = 0x04
	modbusExceptionBit    = 0x80
)

// modbusTxnCounter 生成递增事务号，便于与响应配对校验。
var modbusTxnCounter atomic.Uint32

// Modbus 是 P1 的 Modbus/TCP 驱动（GB/T 26882.2 分机、LS/T 1813 数字测温电缆等）。
//
// 测点地址串（Point.Addr）：
//
//	ip=192.168.1.10;unit=2;func=03;reg=0x0100
//
// 键说明：
//   - ip    必填，主机名或 IP；也可直接写 "host:port"。
//   - port  可选，默认 502（仅当 ip 不含端口时生效）。
//   - unit  从站/单元号，可选，默认 1。
//   - func  功能码 03 读保持寄存器 / 04 读输入寄存器，可选，默认 03。
//   - reg   寄存器起始地址，必填，支持 0x 十六进制（0x0000..0xFFFF）。
//   - len   读取寄存器个数，可选，默认 1，最多 125。
//   - signed 可选，1/true 时按二进制补码解读为有符号整数（如负温）。
//   - scale / decimals 可选，覆盖 Point 的同名换算参数。
//
// 读取流程：按 len 读 N 个寄存器，按大端拼接为一个整数，乘 Scale（默认 1）得工程量；
// 返回 Sample{Point: p.Code, Value: 工程量, Unit: p.Unit, At: now}。
// 异常响应（功能码最高位置 1）归一化为可读错误。
// 最小实现为每个测点独立建连；同一主机的连接复用留待后续优化。
type Modbus struct {
	// Dial 可注入传输；为 nil 时使用 DialTCP。
	Dial DialFunc
	// Timeout 是单次请求超时；为 0 时用 5s。
	Timeout time.Duration
}

// Name 返回驱动标识。
func (Modbus) Name() string { return "modbus" }

// Read 按测点地址串读取 Modbus/TCP 寄存器。
func (m Modbus) Read(ctx context.Context, points []Point) ([]Sample, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("%w: modbus 未提供测点，无可寻址的 ip/unit", ErrNotConfigured)
	}
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = modbusDefaultTimeout
	}
	var collected []Sample
	for _, p := range points {
		req, err := parseModbusTCPAddr(p)
		if err != nil {
			return collected, err
		}
		conn, err := dialFor(ctx, m.Dial, timeout, req.endpoint)
		if err != nil {
			return collected, fmt.Errorf("modbus: 连接 %s 失败: %w", req.endpoint, err)
		}
		regs, err := modbusReadTCP(ctx, conn, req, timeout)
		_ = conn.Close()
		if err != nil {
			return collected, err
		}
		am := ParseAddr(p.Addr)
		scale, err := AddrFloat(am, "scale", p.Scale)
		if err != nil {
			return collected, err
		}
		decimals, err := AddrInt(am, "decimals", p.Decimals)
		if err != nil {
			return collected, err
		}
		collected = append(collected, Sample{
			Point: p.Code,
			Value: applyScale(regsToValue(regs, req.signed), scale, decimals),
			Unit:  p.Unit,
			At:    time.Now(),
		})
	}
	return collected, nil
}

type modbusReq struct {
	endpoint string
	unit     byte
	function byte
	start    uint16
	qty      uint16
	signed   bool
}

// parseModbusTCPAddr 解析测点地址串为一次 Modbus/TCP 请求；缺 ip/reg 或字段非法时返回分类错误。
func parseModbusTCPAddr(p Point) (modbusReq, error) {
	m := ParseAddr(p.Addr)
	host := AddrString(m, "ip", "")
	if host == "" {
		return modbusReq{}, fmt.Errorf("%w: modbus 测点 %q 缺少 ip（示例 ip=192.168.1.10;unit=2;func=03;reg=0x0100）", ErrNotConfigured, p.Code)
	}
	endpoint := host
	if !strings.Contains(host, ":") {
		endpoint = net.JoinHostPort(host, AddrString(m, "port", modbusTCPDefaultPort))
	}
	unit, err := AddrByte(m, "unit", 1)
	if err != nil {
		return modbusReq{}, err
	}
	fnVal, err := AddrInt(m, "func", int(modbusFuncReadHolding))
	if err != nil {
		return modbusReq{}, err
	}
	if fnVal != modbusFuncReadHolding && fnVal != modbusFuncReadInput {
		return modbusReq{}, fmt.Errorf("%w: modbus 仅支持 func=03/04，得到 %d", ErrBadAddress, fnVal)
	}
	reg, err := AddrInt(m, "reg", -1)
	if err != nil {
		return modbusReq{}, err
	}
	if reg < 0 || reg > 0xFFFF {
		return modbusReq{}, fmt.Errorf("%w: modbus 测点 %q 需要合法 reg（0x0000..0xFFFF）", ErrBadAddress, p.Code)
	}
	qty, err := AddrInt(m, "len", 1)
	if err != nil {
		return modbusReq{}, err
	}
	if qty < 1 || qty > modbusMaxRegisters {
		return modbusReq{}, fmt.Errorf("%w: modbus len 需在 1..%d，得到 %d", ErrBadAddress, modbusMaxRegisters, qty)
	}
	return modbusReq{
		endpoint: endpoint,
		unit:     unit,
		function: byte(fnVal),
		start:    uint16(reg),
		qty:      uint16(qty),
		signed:   AddrBool(m, "signed", false),
	}, nil
}

// modbusReadTCP 发送一次读寄存器请求并读取响应，返回寄存器值列表。
func modbusReadTCP(ctx context.Context, conn net.Conn, req modbusReq, timeout time.Duration) ([]uint16, error) {
	_ = conn.SetDeadline(deadlineFrom(ctx, timeout))
	txn := uint16(modbusTxnCounter.Add(1))

	pdu := make([]byte, 0, 5)
	pdu = append(pdu, req.function)
	pdu = binary.BigEndian.AppendUint16(pdu, req.start)
	pdu = binary.BigEndian.AppendUint16(pdu, req.qty)

	frame := make([]byte, 0, 6+len(pdu))
	frame = binary.BigEndian.AppendUint16(frame, txn)
	frame = binary.BigEndian.AppendUint16(frame, 0) // Protocol ID = 0
	frame = binary.BigEndian.AppendUint16(frame, uint16(1+len(pdu)))
	frame = append(frame, req.unit)
	frame = append(frame, pdu...)

	if _, err := conn.Write(frame); err != nil {
		return nil, fmt.Errorf("modbus: 写请求失败: %w", err)
	}
	return modbusReadTCPResponse(conn, txn, req)
}

// modbusReadTCPResponse 读取并校验 MBAP + PDU 响应。
func modbusReadTCPResponse(conn net.Conn, txn uint16, req modbusReq) ([]uint16, error) {
	header := make([]byte, 7) // MBAP：TransactionID(2) + ProtocolID(2) + Length(2) + UnitID(1)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, fmt.Errorf("modbus: 读响应头失败: %w", err)
	}
	if got := binary.BigEndian.Uint16(header[0:2]); got != txn {
		return nil, fmt.Errorf("modbus: 事务号不匹配（期望 %d 得到 %d）", txn, got)
	}
	if proto := binary.BigEndian.Uint16(header[2:4]); proto != 0 {
		return nil, fmt.Errorf("modbus: 协议号非零（%d）", proto)
	}
	length := int(binary.BigEndian.Uint16(header[4:6]))
	unit := header[6]
	if unit != req.unit {
		return nil, fmt.Errorf("modbus: 从站号不匹配（期望 %d 得到 %d）", req.unit, unit)
	}
	if length < 2 {
		return nil, fmt.Errorf("modbus: 响应长度非法（%d）", length)
	}
	pdu := make([]byte, length-1)
	if _, err := io.ReadFull(conn, pdu); err != nil {
		return nil, fmt.Errorf("modbus: 读响应 PDU 失败: %w", err)
	}
	if pdu[0]&modbusExceptionBit != 0 {
		if len(pdu) < 2 {
			return nil, fmt.Errorf("modbus: 异常响应缺少错误码")
		}
		return nil, modbusException(req.function, pdu[1])
	}
	if pdu[0] != req.function {
		return nil, fmt.Errorf("modbus: 功能码不匹配（期望 0x%02X 得到 0x%02X）", req.function, pdu[0])
	}
	if len(pdu) < 2 {
		return nil, fmt.Errorf("modbus: 响应缺少字节计数")
	}
	byteCount := int(pdu[1])
	if byteCount != int(req.qty)*2 {
		return nil, fmt.Errorf("modbus: 字节数不匹配（期望 %d 得到 %d）", req.qty*2, byteCount)
	}
	if len(pdu) < 2+byteCount {
		return nil, fmt.Errorf("modbus: 响应数据不足（需要 %d 字节，得到 %d）", 2+byteCount, len(pdu))
	}
	data := pdu[2 : 2+byteCount]
	regs := make([]uint16, 0, req.qty)
	for i := 0; i+1 < len(data); i += 2 {
		regs = append(regs, binary.BigEndian.Uint16(data[i:i+2]))
	}
	return regs, nil
}

// regsToValue 按大端把 N 个寄存器拼成一个整数；signed 时按二进制补码解读为有符号数。
func regsToValue(regs []uint16, signed bool) float64 {
	var acc uint64
	for _, r := range regs {
		acc = acc<<16 | uint64(r)
	}
	bits := uint(16 * len(regs))
	if signed && bits > 0 && bits < 64 {
		mask := uint64(1)<<bits - 1
		if acc&(uint64(1)<<(bits-1)) != 0 {
			acc |= ^mask
		}
		return float64(int64(acc))
	}
	return float64(acc)
}

// modbusExceptionText 把 Modbus 异常码翻译为可读中文。
var modbusExceptionText = map[byte]string{
	0x01: "非法功能",
	0x02: "非法数据地址",
	0x03: "非法数据值",
	0x04: "从站设备故障",
	0x05: "确认（长事务进行中）",
	0x06: "从站设备忙",
	0x08: "存储奇偶校验错",
	0x0A: "网关路径不可用",
	0x0B: "网关目标设备无响应",
}

// modbusException 把异常响应（功能码最高位置 1 + 错误码）归一化为可读错误。
func modbusException(function, code byte) error {
	text, ok := modbusExceptionText[code]
	if !ok {
		text = "未知异常"
	}
	return fmt.Errorf("modbus: 从站异常响应（功能码 0x%02X）：%s（0x%02X）", function|modbusExceptionBit, text, code)
}

// 自注册，使注册表开箱即可枚举到 modbus 驱动（零值即可用）。
func init() {
	_ = Register(Modbus{})
}
