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

// TestCRC16KnownVector 校验 Modbus CRC16 标准 check value：CRC16("123456789") == 0x4B37。
func TestCRC16KnownVector(t *testing.T) {
	if got := CRC16([]byte("123456789")); got != 0x4B37 {
		t.Fatalf("CRC16(123456789)=0x%04X, 期望 0x4B37", got)
	}
}

// TestAppendCRCLowByteFirst 校验 CRC 追加顺序为低字节先发，且 checkCRC 能识别被篡改的帧。
func TestAppendCRCLowByteFirst(t *testing.T) {
	body := []byte{0x01, 0x03, 0x00, 0x00, 0x00, 0x01}
	crc := CRC16(body)
	frame := appendCRC(body)
	if len(frame) != len(body)+2 {
		t.Fatalf("帧长=%d, 期望 %d", len(frame), len(body)+2)
	}
	if frame[len(frame)-2] != byte(crc&0xFF) || frame[len(frame)-1] != byte(crc>>8) {
		t.Fatalf("CRC 字节序错误: % x（期望低字节先发 %02X %02X）", frame[len(frame)-2:], byte(crc&0xFF), byte(crc>>8))
	}
	if !checkCRC(frame) {
		t.Fatal("checkCRC 应接受自身生成的帧")
	}
	bad := append([]byte{}, frame...)
	bad[len(bad)-1] ^= 0xFF
	if checkCRC(bad) {
		t.Fatal("checkCRC 应拒绝被篡改的帧")
	}
}

// startRTUServer 起一个本地 mock Modbus/RTU 串口服务器：读请求（8 字节）回放 handler 的响应帧。
// handler 返回 nil 表示不回包（用于超时用例）。
func startRTUServer(t *testing.T, handler func(slave, fn byte, start, qty uint16) []byte) (host, port string) {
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
			go serveRTUConn(conn, handler)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", strconv.Itoa(addr.Port)
}

func serveRTUConn(conn net.Conn, handler func(slave, fn byte, start, qty uint16) []byte) {
	defer conn.Close()
	for {
		req := make([]byte, 8) // slave + func + start(2) + qty(2) + crc(2)
		if _, err := io.ReadFull(conn, req); err != nil {
			return
		}
		if !checkCRC(req) {
			return
		}
		slave := req[0]
		fn := req[1]
		start := binary.BigEndian.Uint16(req[2:4])
		qty := binary.BigEndian.Uint16(req[4:6])
		resp := handler(slave, fn, start, qty)
		if resp == nil {
			continue
		}
		if _, err := conn.Write(resp); err != nil {
			return
		}
	}
}

func TestRS485Read(t *testing.T) {
	cases := []struct {
		name      string
		handler   func(slave, fn byte, start, qty uint16) []byte
		timeout   time.Duration
		wantValue *float64
		wantErr   string
	}{
		{
			name: "normal read",
			handler: func(slave, fn byte, _, _ uint16) []byte {
				return appendCRC([]byte{slave, fn, 2, 0x00, 0xDC})
			},
			wantValue: fptr(220),
		},
		{
			name: "two registers",
			handler: func(slave, fn byte, _, _ uint16) []byte {
				return appendCRC([]byte{slave, fn, 4, 0x00, 0x01, 0x00, 0x02})
			},
			wantValue: fptr(65538),
		},
		{
			name: "exception",
			handler: func(slave, fn byte, _, _ uint16) []byte {
				return appendCRC([]byte{slave, fn | 0x80, 0x02})
			},
			wantErr: "非法数据地址",
		},
		{
			name: "bad crc",
			handler: func(slave, fn byte, _, _ uint16) []byte {
				frame := appendCRC([]byte{slave, fn, 2, 0x00, 0xDC})
				frame[len(frame)-1] ^= 0xFF
				return frame
			},
			wantErr: "CRC16",
		},
		{
			name:    "timeout",
			timeout: 150 * time.Millisecond,
			handler: func(slave, fn byte, _, _ uint16) []byte {
				return nil
			},
			wantErr: "timeout",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, port := startRTUServer(t, tc.handler)
			timeout := tc.timeout
			if timeout == 0 {
				timeout = time.Second
			}
			r := RS485{Timeout: timeout}
			p := Point{
				Code:   "TC-1",
				Metric: "temperature",
				Unit:   "℃",
				Addr:   fmt.Sprintf("device=tcp://%s:%s;slave=1;func=03;reg=0x0000", host, port),
			}
			if len(tc.wantErr) == 0 && tc.wantValue != nil && *tc.wantValue == 65538 {
				p.Addr += ";len=2"
			}
			out, err := r.Read(context.Background(), []Point{p})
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
			if out[0].Point != "TC-1" || out[0].Unit != "℃" || out[0].At.IsZero() {
				t.Errorf("样本字段错误: %+v", out[0])
			}
		})
	}
}

func TestRS485AddressErrors(t *testing.T) {
	cases := []struct {
		name string
		addr string
		want error
	}{
		{"missing device", "slave=1;func=03;reg=0x0000", ErrNotConfigured},
		{"native serial unsupported", "device=/dev/ttyS0;slave=1;reg=0x0000", ErrNotConfigured},
		{"missing reg", "device=tcp://127.0.0.1:4001;slave=1", ErrBadAddress},
		{"bad func", "device=tcp://127.0.0.1:4001;slave=1;func=06;reg=0", ErrBadAddress},
		{"slave zero", "device=tcp://127.0.0.1:4001;slave=0;reg=0", ErrBadAddress},
	}
	r := RS485{Timeout: 100 * time.Millisecond}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := r.Read(context.Background(), []Point{{Code: "p1", Addr: tc.addr}})
			if !errors.Is(err, tc.want) {
				t.Fatalf("addr=%q 期望 %v，得到 %v", tc.addr, tc.want, err)
			}
		})
	}
}

func TestRS485NoPoints(t *testing.T) {
	if _, err := (RS485{}).Read(context.Background(), nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("空测点应返回 ErrNotConfigured，得到 %v", err)
	}
}
