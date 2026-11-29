package driver

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	rs485DefaultTimeout = 5 * time.Second
	rs485DefaultPort    = "4001"
)

// RS485 是 P1 的 Modbus/RTU 驱动（GB/T 26882.2 分机、LS/T 1813 数字测温电缆等）。
//
// 链路：现场 RS485 总线通常经「串口服务器/网关」转成 TCP，本驱动走该 TCP 通道
// （零依赖可实现）。原生 /dev/ttyS* 需要 termios 波特率/校验位配置，本驱动【明确不做】：
// 需由框架方在 P1 提供串口能力或引入串口依赖（本仓库禁止新增 Go 依赖），届时再补。
//
// 测点地址串（Point.Addr）：
//
//	device=tcp://192.168.1.20:4001;slave=1;func=03;reg=0x0000
//
// 键说明：
//   - device 必填（或改用 host+port），形如 tcp://host:port；非 tcp:// 视为原生串口，返回 ErrNotConfigured。
//   - host/port  当未提供 device 时的替代写法，port 默认 4001。
//   - slave  从站地址，可选，默认 1。
//   - func   功能码 03 读保持寄存器 / 04 读输入寄存器，可选，默认 03。
//   - reg    寄存器起始地址，必填，支持 0x 十六进制。
//   - len    读取寄存器个数，可选，默认 1，最多 125。
//   - signed 可选，1/true 时按二进制补码解读为有符号整数。
//   - scale / decimals 可选，覆盖 Point 的同名换算参数。
//
// 帧格式：slave + func + start(2) + qty(2) + CRC16（低字节先发）；响应同样带 CRC16 校验。
// 返回 Sample{Point: p.Code, Value: 工程量, Unit: p.Unit, At: now}。
type RS485 struct {
	// Dial 可注入传输；为 nil 时使用 DialTCP。
	Dial DialFunc
	// Timeout 是单次请求超时；为 0 时用 5s。
	Timeout time.Duration
}

// Name 返回驱动标识。
func (RS485) Name() string { return "rs485" }

// Read 按测点地址串经串口服务器 TCP 通道读取 Modbus/RTU 寄存器。
func (r RS485) Read(ctx context.Context, points []Point) ([]Sample, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("%w: rs485 未提供测点，无可寻址的 device", ErrNotConfigured)
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = rs485DefaultTimeout
	}
	var collected []Sample
	for _, p := range points {
		req, err := parseRS485Addr(p)
		if err != nil {
			return collected, err
		}
		conn, err := dialFor(ctx, r.Dial, timeout, req.endpoint)
		if err != nil {
			return collected, fmt.Errorf("rs485: 连接 %s 失败: %w", req.endpoint, err)
		}
		regs, err := rs485ReadRTU(ctx, conn, req, timeout)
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

type rs485Req struct {
	endpoint string
	slave    byte
	function byte
	start    uint16
	qty      uint16
	signed   bool
}

// parseRS485Addr 解析测点地址串为一次 Modbus/RTU 请求；缺 device/reg 或字段非法时返回分类错误。
func parseRS485Addr(p Point) (rs485Req, error) {
	m := ParseAddr(p.Addr)
	endpoint := ""
	if device := AddrString(m, "device", ""); device != "" {
		if !strings.HasPrefix(device, "tcp://") {
			return rs485Req{}, fmt.Errorf("%w: rs485 原生串口 %q 暂不支持（需框架方在 P1 提供串口能力或引入串口依赖），现场请用串口服务器 device=tcp://host:port", ErrNotConfigured, device)
		}
		endpoint = strings.TrimPrefix(device, "tcp://")
	} else if host := AddrString(m, "host", ""); host != "" {
		endpoint = host
		if !strings.Contains(host, ":") {
			endpoint = net.JoinHostPort(host, AddrString(m, "port", rs485DefaultPort))
		}
	}
	if endpoint == "" {
		return rs485Req{}, fmt.Errorf("%w: rs485 测点 %q 缺少 device（示例 device=tcp://192.168.1.20:4001;slave=1;func=03;reg=0x0000）", ErrNotConfigured, p.Code)
	}
	slave, err := AddrByte(m, "slave", 1)
	if err != nil {
		return rs485Req{}, err
	}
	if slave == 0 {
		return rs485Req{}, fmt.Errorf("%w: rs485 slave 不能为 0", ErrBadAddress)
	}
	fnVal, err := AddrInt(m, "func", int(modbusFuncReadHolding))
	if err != nil {
		return rs485Req{}, err
	}
	if fnVal != modbusFuncReadHolding && fnVal != modbusFuncReadInput {
		return rs485Req{}, fmt.Errorf("%w: rs485 仅支持 func=03/04，得到 %d", ErrBadAddress, fnVal)
	}
	reg, err := AddrInt(m, "reg", -1)
	if err != nil {
		return rs485Req{}, err
	}
	if reg < 0 || reg > 0xFFFF {
		return rs485Req{}, fmt.Errorf("%w: rs485 测点 %q 需要合法 reg（0x0000..0xFFFF）", ErrBadAddress, p.Code)
	}
	qty, err := AddrInt(m, "len", 1)
	if err != nil {
		return rs485Req{}, err
	}
	if qty < 1 || qty > modbusMaxRegisters {
		return rs485Req{}, fmt.Errorf("%w: rs485 len 需在 1..%d，得到 %d", ErrBadAddress, modbusMaxRegisters, qty)
	}
	return rs485Req{
		endpoint: endpoint,
		slave:    slave,
		function: byte(fnVal),
		start:    uint16(reg),
		qty:      uint16(qty),
		signed:   AddrBool(m, "signed", false),
	}, nil
}

// rs485ReadRTU 发送一次 RTU 读寄存器请求并读取响应，返回寄存器值列表。
func rs485ReadRTU(ctx context.Context, conn net.Conn, req rs485Req, timeout time.Duration) ([]uint16, error) {
	_ = conn.SetDeadline(deadlineFrom(ctx, timeout))

	reqBody := []byte{req.slave, req.function}
	reqBody = binary.BigEndian.AppendUint16(reqBody, req.start)
	reqBody = binary.BigEndian.AppendUint16(reqBody, req.qty)
	if _, err := conn.Write(appendCRC(reqBody)); err != nil {
		return nil, fmt.Errorf("rs485: 写请求失败: %w", err)
	}

	head := make([]byte, 2) // slave + func
	if _, err := io.ReadFull(conn, head); err != nil {
		return nil, fmt.Errorf("rs485: 读响应失败: %w", err)
	}
	if head[0] != req.slave {
		return nil, fmt.Errorf("rs485: 从站地址不匹配（期望 %d 得到 %d）", req.slave, head[0])
	}

	if head[1]&modbusExceptionBit != 0 {
		rest := make([]byte, 3) // 异常码 + CRC(2)
		if _, err := io.ReadFull(conn, rest); err != nil {
			return nil, fmt.Errorf("rs485: 读异常响应失败: %w", err)
		}
		frame := append(append([]byte{}, head...), rest...)
		if !checkCRC(frame) {
			return nil, fmt.Errorf("rs485: CRC16 校验失败（异常响应帧）")
		}
		return nil, modbusException(req.function, rest[0])
	}

	if head[1] != req.function {
		return nil, fmt.Errorf("rs485: 功能码不匹配（期望 0x%02X 得到 0x%02X）", req.function, head[1])
	}

	count := make([]byte, 1)
	if _, err := io.ReadFull(conn, count); err != nil {
		return nil, fmt.Errorf("rs485: 读字节计数失败: %w", err)
	}
	byteCount := int(count[0])
	if byteCount != int(req.qty)*2 {
		return nil, fmt.Errorf("rs485: 字节数不匹配（期望 %d 得到 %d）", req.qty*2, byteCount)
	}
	data := make([]byte, byteCount)
	if _, err := io.ReadFull(conn, data); err != nil {
		return nil, fmt.Errorf("rs485: 读寄存器数据失败: %w", err)
	}
	crcBytes := make([]byte, 2)
	if _, err := io.ReadFull(conn, crcBytes); err != nil {
		return nil, fmt.Errorf("rs485: 读 CRC 失败: %w", err)
	}
	frame := make([]byte, 0, 3+byteCount+2)
	frame = append(frame, head...)
	frame = append(frame, count...)
	frame = append(frame, data...)
	frame = append(frame, crcBytes...)
	if !checkCRC(frame) {
		return nil, fmt.Errorf("rs485: CRC16 校验失败")
	}
	regs := make([]uint16, 0, req.qty)
	for i := 0; i+1 < len(data); i += 2 {
		regs = append(regs, binary.BigEndian.Uint16(data[i:i+2]))
	}
	return regs, nil
}

// 自注册，使注册表开箱即可枚举到 rs485 驱动（零值即可用）。
func init() {
	_ = Register(RS485{})
}
