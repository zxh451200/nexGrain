package driver

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
)

// TestParseSerialAddr 校验串口地址串解析：正常取值、缺省回退（9600/8/n/1），以及分类错误。
func TestParseSerialAddr(t *testing.T) {
	cfg, err := parseSerialAddr(Point{Code: "p1", Addr: "device=/dev/ttyS0;baud=9600;databits=8;parity=n;stopbits=1;slave=1;func=03;reg=0x0000"})
	if err != nil {
		t.Fatalf("parseSerialAddr 正常串错误: %v", err)
	}
	if cfg.Endpoint != "/dev/ttyS0" {
		t.Errorf("Endpoint=%q, 期望 /dev/ttyS0", cfg.Endpoint)
	}
	if cfg.Baud != 9600 || cfg.Databits != 8 || cfg.Parity != "n" || cfg.Stopbits != 1 {
		t.Errorf("解析结果=%+v, 期望 baud=9600 databits=8 parity=n stopbits=1", cfg)
	}

	def, err := parseSerialAddr(Point{Code: "p2", Addr: "device=/dev/ttyUSB0;reg=0x0001"})
	if err != nil {
		t.Fatalf("parseSerialAddr 缺省串错误: %v", err)
	}
	if def.Baud != 9600 || def.Databits != 8 || def.Parity != "n" || def.Stopbits != 1 {
		t.Errorf("缺省回退=%+v, 期望 baud=9600 databits=8 parity=n stopbits=1", def)
	}

	even, err := parseSerialAddr(Point{Code: "p3", Addr: "device=/dev/ttyS0;parity=even;stopbits=2;baud=115200"})
	if err != nil {
		t.Fatalf("parseSerialAddr 偶校验串错误: %v", err)
	}
	if even.Parity != "e" || even.Stopbits != 2 || even.Baud != 115200 {
		t.Errorf("归一化=%+v, 期望 parity=e stopbits=2 baud=115200", even)
	}

	cases := []struct {
		name string
		addr string
		want error
	}{
		{"missing device", "slave=1;func=03;reg=0x0000", ErrNotConfigured},
		{"empty device", "device=;reg=0x0000", ErrNotConfigured},
		{"not a device path", "device=tcp://192.168.1.20:4001;reg=0x0000", ErrNotConfigured},
		{"unsupported baud", "device=/dev/ttyS0;baud=12345", ErrBadAddress},
		{"non-numeric baud", "device=/dev/ttyS0;baud=fast", ErrBadAddress},
		{"bad databits", "device=/dev/ttyS0;databits=9", ErrBadAddress},
		{"bad parity", "device=/dev/ttyS0;parity=x", ErrBadAddress},
		{"bad stopbits", "device=/dev/ttyS0;stopbits=3", ErrBadAddress},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseSerialAddr(Point{Code: "px", Addr: tc.addr}); !errors.Is(err, tc.want) {
				t.Fatalf("parseSerialAddr(%q) 期望 %v, 得到 %v", tc.addr, tc.want, err)
			}
		})
	}
}

// TestTranslateSerialAddr 校验改写后 device=tcp://serial，其余键（含 slave/func/reg/len/signed）原样保留，
// 且能被 RS485 地址解析器接受（证明可复用现成 RTU 事务）。
func TestTranslateSerialAddr(t *testing.T) {
	in := "device=/dev/ttyS0;baud=9600;slave=2;func=04;reg=0x0010;len=2;signed=1"
	got := translateSerialAddr(in)
	if !strings.Contains(got, "device=tcp://serial") {
		t.Fatalf("改写结果=%q, 期望含 device=tcp://serial", got)
	}
	if strings.Contains(got, "/dev/ttyS0") {
		t.Fatalf("改写结果=%q, 不应再含原设备路径", got)
	}
	m := ParseAddr(got)
	if m["device"] != "tcp://serial" {
		t.Errorf("device=%q, 期望 tcp://serial", m["device"])
	}
	for k, want := range map[string]string{"baud": "9600", "slave": "2", "func": "04", "reg": "0x0010", "len": "2", "signed": "1"} {
		if m[k] != want {
			t.Errorf("改写信 %s=%q, 期望 %q（其余键须原样保留）", k, m[k], want)
		}
	}
	if _, err := parseRS485Addr(Point{Code: "x", Addr: got}); err != nil {
		t.Fatalf("改写后的地址应可被 rs485 解析: %v", err)
	}
}

// TestSerialRegistry 校验 serial 驱动已自注册、可被 Get 命中并出现在 Names 中。
func TestSerialRegistry(t *testing.T) {
	d, ok := Get("serial")
	if !ok {
		t.Fatal("serial 驱动未注册")
	}
	if d.Name() != "serial" {
		t.Fatalf("Get(serial).Name()=%q, 期望 serial", d.Name())
	}
	if !contains(Names(), "serial") {
		t.Fatalf("Names() 缺少 serial: %v", Names())
	}
}

// TestSerialReadEmptyPoints 校验无测点时返回 ErrNotConfigured（跨平台，且不 panic）。
func TestSerialReadEmptyPoints(t *testing.T) {
	if _, err := (Serial{}).Read(context.Background(), nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("空测点期望 ErrNotConfigured, 得到 %v", err)
	}
}

// TestSerialReadNotImplementedOnNonLinux 校验非 linux 平台下 Read 返回 ErrNotImplemented（不 panic）。
func TestSerialReadNotImplementedOnNonLinux(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("linux 走真实串口实现")
	}
	samples, err := Serial{}.Read(context.Background(), []Point{{Code: "x", Addr: "device=/dev/ttyS0"}})
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("非 linux 期望 ErrNotImplemented, 得到 %v", err)
	}
	if samples != nil {
		t.Fatalf("出错时应返回 nil 样本, 得到 %v", samples)
	}
}

// TestOpenSerialPortMissingPath 校验 linux 下打开不存在的设备路径返回错误且不 panic。
func TestOpenSerialPortMissingPath(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("仅 linux 校验原生串口打开")
	}
	conn, err := openSerialPort(serialConfig{Endpoint: "/dev/tty-nexgrain-nonexistent", Baud: 9600, Databits: 8, Parity: "n", Stopbits: 1})
	if err == nil {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatal("打开不存在的设备路径应返回错误")
	}
	if conn != nil {
		t.Fatal("出错时应返回 nil conn")
	}
}
