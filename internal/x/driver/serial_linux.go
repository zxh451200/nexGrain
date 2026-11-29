//go:build linux

package driver

import (
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// openSerialPort 打开串口设备并配置为 8N1 原始模式，返回一个 net.Conn 适配器。
//
// 仅用标准库 syscall 完成 termios 配置（零新增依赖）：
//   - syscall.Open(O_RDWR|O_NOCTTY|O_NONBLOCK)；
//   - TCGETS 读 termios，清 ICANON/ECHO/ISIG 等开关（等价 cfmakeraw），置 CS8 + CREAD|CLOCAL；
//   - 波特率映射 B9600/B19200/B38400/B57600/B115200（未知时回退 B9600）；
//   - Cc[VMIN]=1、Cc[VTIME]=10 → 读超时 1.0s（不生效时由 RS485 的墙钟 deadline 兜底）；
//   - TCSETS 写回。
func openSerialPort(cfg serialConfig) (net.Conn, error) {
	fd, err := syscall.Open(cfg.Endpoint, syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("serial: 打开 %s 失败: %w", cfg.Endpoint, err)
	}
	if err := configureSerial(fd, cfg); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	f := os.NewFile(uintptr(fd), cfg.Endpoint)
	if f == nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("serial: %s 无法包装为文件句柄", cfg.Endpoint)
	}
	return &serialConn{f: f, endpoint: cfg.Endpoint}, nil
}

// configureSerial 用 termios 把已打开的串口 fd 配成 8N1 原始模式（等价 cfmakeraw + 显式速率）。
func configureSerial(fd int, cfg serialConfig) error {
	var t syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&t))); errno != 0 {
		return fmt.Errorf("serial: TCGETS 失败: %w", errno)
	}

	// 原始模式：清输入处理、输出处理与本地模式开关。
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN

	// 控制模式：先清数据位/校验/停止位，再按配置置位（默认 8N1，启用接收器并忽略调制解调器控制线）。
	t.Cflag &^= syscall.CSIZE | syscall.PARENB | syscall.PARODD | syscall.CSTOPB
	t.Cflag |= syscall.CS8 | syscall.CREAD | syscall.CLOCAL
	switch cfg.Databits {
	case 5:
		t.Cflag = t.Cflag&^syscall.CSIZE | syscall.CS5
	case 6:
		t.Cflag = t.Cflag&^syscall.CSIZE | syscall.CS6
	case 7:
		t.Cflag = t.Cflag&^syscall.CSIZE | syscall.CS7
	default:
		t.Cflag = t.Cflag&^syscall.CSIZE | syscall.CS8
	}
	switch cfg.Parity {
	case "e":
		t.Cflag |= syscall.PARENB
	case "o":
		t.Cflag |= syscall.PARENB | syscall.PARODD
	}
	if cfg.Stopbits == 2 {
		t.Cflag |= syscall.CSTOPB
	}

	// 波特率：Linux 把速度位编码在 c_cflag，写入前先清速度位。
	baud := serialBaudBits(cfg.Baud)
	t.Cflag &^= serialBaudMask
	t.Cflag |= baud
	t.Ispeed = baud
	t.Ospeed = baud

	// VMIN=1、VTIME=10 → 至少读到 1 字节、读超时 1.0s（单位 0.1s）。
	t.Cc[syscall.VMIN] = 1
	t.Cc[syscall.VTIME] = 10

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCSETS), uintptr(unsafe.Pointer(&t))); errno != 0 {
		return fmt.Errorf("serial: TCSETS 失败: %w", errno)
	}
	return nil
}

// serialBaudMask 覆盖全部受支持的波特率速度位，用于写入前清零。
const serialBaudMask = syscall.B9600 | syscall.B19200 | syscall.B38400 | syscall.B57600 | syscall.B115200

// serialBaudBits 把数值波特率映射为 termios 速度位；未知值回退 B9600。
func serialBaudBits(baud int) uint32 {
	switch baud {
	case 19200:
		return syscall.B19200
	case 38400:
		return syscall.B38400
	case 57600:
		return syscall.B57600
	case 115200:
		return syscall.B115200
	default:
		return syscall.B9600
	}
}

// serialConn 把 *os.File 包成 net.Conn，供 RS485/RTU 事务复用（它用到 SetDeadline 与 Read/Write/Close）。
// 三个 deadline 方法为 no-op 并返回 nil：超时由 Cc[VTIME] 与上层的墙钟 deadline 兜底。
type serialConn struct {
	f        *os.File
	endpoint string
}

func (c *serialConn) Read(b []byte) (int, error)  { return c.f.Read(b) }
func (c *serialConn) Write(b []byte) (int, error) { return c.f.Write(b) }
func (c *serialConn) Close() error                { return c.f.Close() }
func (c *serialConn) LocalAddr() net.Addr         { return serialAddr(c.endpoint) }
func (c *serialConn) RemoteAddr() net.Addr        { return serialAddr(c.endpoint) }

func (c *serialConn) SetDeadline(time.Time) error      { return nil }
func (c *serialConn) SetReadDeadline(time.Time) error  { return nil }
func (c *serialConn) SetWriteDeadline(time.Time) error { return nil }

// serialAddr 是串口的 net.Addr 实现。
type serialAddr string

func (a serialAddr) Network() string { return "serial" }
func (a serialAddr) String() string  { return string(a) }
