package driver

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// startModbusTCPServer 起一个本地 mock Modbus/TCP 服务，回放由 handler 生成的 PDU。
// handler 返回 nil 表示不回包（用于超时用例）。
func startModbusTCPServer(t *testing.T, handler func(unit, fn byte, start, qty uint16) []byte) (host, port string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveModbusConn(conn, handler)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", strconv.Itoa(addr.Port)
}

func serveModbusConn(conn net.Conn, handler func(unit, fn byte, start, qty uint16) []byte) {
	defer conn.Close()
	for {
		header := make([]byte, 7)
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		length := int(binary.BigEndian.Uint16(header[4:6]))
		if length < 2 {
			return
		}
		pdu := make([]byte, length-1)
		if _, err := io.ReadFull(conn, pdu); err != nil {
			return
		}
		if len(pdu) < 5 {
			return
		}
		unit := header[6]
		fn := pdu[0]
		start := binary.BigEndian.Uint16(pdu[1:3])
		qty := binary.BigEndian.Uint16(pdu[3:5])
		respPDU := handler(unit, fn, start, qty)
		if respPDU == nil {
			continue
		}
		resp := make([]byte, 0, 8+len(respPDU))
		resp = append(resp, header[0], header[1], header[2], header[3])
		resp = binary.BigEndian.AppendUint16(resp, uint16(1+len(respPDU)))
		resp = append(resp, unit)
		resp = append(resp, respPDU...)
		if _, err := conn.Write(resp); err != nil {
			return
		}
	}
}

// encodeReadRegs 生成读寄存器正常响应 PDU：func + byteCount + 寄存器大端字节。
func encodeReadRegs(fn byte, regs []uint16) []byte {
	out := []byte{fn, byte(len(regs) * 2)}
	for _, r := range regs {
		out = binary.BigEndian.AppendUint16(out, r)
	}
	return out
}

func fptr(v float64) *float64 { return &v }

func TestModbusRead(t *testing.T) {
	cases := []struct {
		name      string
		tail      string
		scale     float64
		handler   func(unit, fn byte, start, qty uint16) []byte
		timeout   time.Duration
		wantValue *float64
		wantErr   string
	}{
		{
			name: "single register func03",
			tail: "unit=1;func=03;reg=0x0010",
			handler: func(unit, fn byte, _, _ uint16) []byte {
				return encodeReadRegs(fn, []uint16{220})
			},
			wantValue: fptr(220),
		},
		{
			name:  "multi register with scale",
			tail:  "unit=3;func=03;reg=0x0000;len=2",
			scale: 0.5,
			handler: func(unit, fn byte, _, _ uint16) []byte {
				return encodeReadRegs(fn, []uint16{0x0001, 0x0002})
			},
			wantValue: fptr(32769),
		},
		{
			name: "func04 input register",
			tail: "unit=1;func=04;reg=0x0002",
			handler: func(unit, fn byte, _, _ uint16) []byte {
				return encodeReadRegs(fn, []uint16{480})
			},
			wantValue: fptr(480),
		},
		{
			name: "signed int16",
			tail: "unit=1;func=03;reg=0x0000;signed=1",
			handler: func(unit, fn byte, _, _ uint16) []byte {
				return encodeReadRegs(fn, []uint16{0xFFF6}) // -10
			},
			wantValue: fptr(-10),
		},
		{
			name: "exception 0x83",
			tail: "unit=1;func=03;reg=0x0100",
			handler: func(unit, fn byte, _, _ uint16) []byte {
				return []byte{fn | 0x80, 0x02} // 非法数据地址
			},
			wantErr: "非法数据地址",
		},
		{
			name:    "timeout",
			tail:    "unit=1;func=03;reg=0x0000",
			timeout: 150 * time.Millisecond,
			handler: func(unit, fn byte, _, _ uint16) []byte {
				return nil
			},
			wantErr: "timeout",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, port := startModbusTCPServer(t, tc.handler)
			timeout := tc.timeout
			if timeout == 0 {
				timeout = time.Second
			}
			m := Modbus{Timeout: timeout}
			p := Point{
				Code:   "TC-1",
				Metric: "temperature",
				Unit:   "℃",
				Addr:   fmt.Sprintf("ip=%s;port=%s;%s", host, port, tc.tail),
				Scale:  tc.scale,
			}
			out, err := m.Read(context.Background(), []Point{p})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("期望错误含 %q，得到 %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Read 错误: %v", err)
			}
			if len(out) != 1 {
				t.Fatalf("样本数=%d, 期望 1", len(out))
			}
			if out[0].Value != *tc.wantValue {
				t.Errorf("Value=%v, 期望 %v", out[0].Value, *tc.wantValue)
			}
			if out[0].Point != "TC-1" || out[0].Unit != "℃" {
				t.Errorf("样本字段错误: %+v", out[0])
			}
			if out[0].At.IsZero() {
				t.Error("At 为零值时间")
			}
		})
	}
}

// TestModbusRequestFrame 校验客户端发出的 MBAP + PDU 字节结构。
func TestModbusRequestFrame(t *testing.T) {
	frameCh := make(chan []byte, 1)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 12) // MBAP(7) + PDU(5)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		frameCh <- buf
		_ = writeModbusResp(conn, buf, encodeReadRegs(0x03, []uint16{220}))
	}()

	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	m := Modbus{Timeout: time.Second}
	p := Point{Code: "TC-1", Unit: "℃", Addr: fmt.Sprintf("ip=127.0.0.1;port=%s;unit=2;func=03;reg=0x0100", port)}
	if _, err := m.Read(context.Background(), []Point{p}); err != nil {
		t.Fatalf("Read 错误: %v", err)
	}

	select {
	case frame := <-frameCh:
		if proto := binary.BigEndian.Uint16(frame[2:4]); proto != 0 {
			t.Errorf("ProtocolID=%d, 期望 0", proto)
		}
		if length := binary.BigEndian.Uint16(frame[4:6]); length != 6 {
			t.Errorf("MBAP Length=%d, 期望 6", length)
		}
		if frame[6] != 2 {
			t.Errorf("UnitID=%d, 期望 2", frame[6])
		}
		if frame[7] != 0x03 {
			t.Errorf("功能码=0x%02X, 期望 0x03", frame[7])
		}
		if reg := binary.BigEndian.Uint16(frame[8:10]); reg != 0x0100 {
			t.Errorf("起始寄存器=0x%04X, 期望 0x0100", reg)
		}
		if qty := binary.BigEndian.Uint16(frame[10:12]); qty != 1 {
			t.Errorf("寄存器数=%d, 期望 1", qty)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未收到请求帧")
	}
}

func writeModbusResp(conn net.Conn, req []byte, pdu []byte) error {
	resp := make([]byte, 0, 8+len(pdu))
	resp = append(resp, req[0], req[1], req[2], req[3])
	resp = binary.BigEndian.AppendUint16(resp, uint16(1+len(pdu)))
	resp = append(resp, req[6])
	resp = append(resp, pdu...)
	_, err := conn.Write(resp)
	return err
}

func TestModbusAddressErrors(t *testing.T) {
	cases := []struct {
		name string
		addr string
		want error
	}{
		{"missing ip", "", ErrNotConfigured},
		{"missing reg", "ip=127.0.0.1;unit=1", ErrBadAddress},
		{"bad func", "ip=127.0.0.1;func=05;reg=0", ErrBadAddress},
		{"bad unit", "ip=127.0.0.1;unit=999;reg=0", ErrBadAddress},
		{"bad reg", "ip=127.0.0.1;reg=0x1FFFF", ErrBadAddress},
	}
	m := Modbus{Timeout: 100 * time.Millisecond}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := m.Read(context.Background(), []Point{{Code: "p1", Addr: tc.addr}})
			if !errors.Is(err, tc.want) {
				t.Fatalf("addr=%q 期望 %v，得到 %v", tc.addr, tc.want, err)
			}
		})
	}
}

func TestModbusNoPoints(t *testing.T) {
	if _, err := (Modbus{}).Read(context.Background(), nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("空测点应返回 ErrNotConfigured，得到 %v", err)
	}
}
