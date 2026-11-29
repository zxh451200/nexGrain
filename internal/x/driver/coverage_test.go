package driver

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeAddr 是 net.Addr 的最小实现，供 fakeConn 使用。
type fakeAddr struct{ s string }

func (a fakeAddr) Network() string { return "fake" }
func (a fakeAddr) String() string  { return a.s }

// fakeConn 是可脚本化的 net.Conn：Read 从 in 缓冲读，Write 写 out 并按 responder 生成响应。
// failSeq 指定第 N 次 Write 直接失败（用于制造 SUBSCRIBE 写失败等）；writeErr 让所有写失败。
type fakeConn struct {
	in        bytes.Buffer
	out       bytes.Buffer
	responder func(req []byte, seq int) []byte
	readErr   error
	writeErr  error
	failSeq   int
	writes    int
	closed    bool
}

func (c *fakeConn) Read(b []byte) (int, error) {
	if c.readErr != nil {
		return 0, c.readErr
	}
	if c.in.Len() == 0 {
		return 0, io.EOF
	}
	return c.in.Read(b)
}

func (c *fakeConn) Write(b []byte) (int, error) {
	c.writes++
	if c.writeErr != nil {
		return 0, c.writeErr
	}
	if c.failSeq > 0 && c.writes == c.failSeq {
		return 0, errors.New("fakeConn: 写被拒绝")
	}
	c.out.Write(b)
	if c.responder != nil {
		if resp := c.responder(b, c.writes); resp != nil {
			c.in.Write(resp)
		}
	}
	return len(b), nil
}

func (c *fakeConn) Close() error                     { c.closed = true; return nil }
func (c *fakeConn) LocalAddr() net.Addr              { return fakeAddr{"local"} }
func (c *fakeConn) RemoteAddr() net.Addr             { return fakeAddr{"remote"} }
func (c *fakeConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

func dialFake(fc net.Conn) DialFunc {
	return func(context.Context, string) (net.Conn, error) { return fc, nil }
}

// ---------- addr.go / crc.go 边角分支 ----------

func TestCoverAddrEdgeBranches(t *testing.T) {
	if got := ParseAddr(" =x"); len(got) != 0 {
		t.Fatalf("key 去空白后为空应被忽略，得到 %v", got)
	}
	if v, err := AddrFloat(ParseAddr(" IP = 1.5 ;; Unit=3 ;"), "ip", 0); err != nil || v != 1.5 {
		t.Fatalf("AddrFloat(ip)=%v err=%v", v, err)
	}
	if _, err := AddrFloat(ParseAddr("scale=abc"), "scale", 0); !errors.Is(err, ErrBadAddress) {
		t.Fatalf("AddrFloat 非法值应返回 ErrBadAddress，得到 %v", err)
	}
	if def := AddrBool(ParseAddr("signed=maybe"), "signed", true); !def {
		t.Fatal("AddrBool 无法识别的取值应回退 def")
	}
	if checkCRC([]byte{0x01, 0x02}) {
		t.Fatal("checkCRC 对短于 3 字节的帧应返回 false")
	}
}

// ---------- dialFor / deadlineFrom ----------

func TestCoverDeadlineFromBranches(t *testing.T) {
	dl := time.Now().Add(time.Minute)
	ctx, cancel := context.WithDeadline(context.Background(), dl)
	defer cancel()
	if got := deadlineFrom(ctx, time.Second); !got.Equal(dl) {
		t.Fatalf("有 deadline 应原样返回，得到 %v 期望 %v", got, dl)
	}
	got := deadlineFrom(context.Background(), 0)
	if got.Before(time.Now().Add(4*time.Second)) || got.After(time.Now().Add(10*time.Second)) {
		t.Fatalf("无 deadline 且 timeout<=0 应用 5s 兜底，得到 %v", got)
	}
}

func TestCoverDialForBranches(t *testing.T) {
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := dialFor(cancelCtx, nil, time.Second, "127.0.0.1:1"); err == nil {
		t.Fatal("nil Dial 回退到 DialTCP，且在已取消的 ctx 下应报错")
	}
	fc := &fakeConn{}
	got, err := dialFor(context.Background(), dialFake(fc), time.Second, "x")
	if err != nil || got != fc {
		t.Fatalf("注入 Dial 应原样返回 conn：got=%v err=%v", got, err)
	}
	if _, err := dialFor(context.Background(), func(context.Context, string) (net.Conn, error) {
		return nil, errors.New("boom")
	}, time.Second, "x"); err == nil {
		t.Fatal("注入 Dial 失败应向上返回错误")
	}
}

// ---------- 各驱动 Read 的 ctx 取消分支 ----------

func TestCoverReadCtxCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pt := Point{Code: "p1", Addr: "ip=127.0.0.1;func=03;reg=0"}
	if _, err := (Modbus{}).Read(ctx, []Point{pt}); !errors.Is(err, context.Canceled) {
		t.Fatalf("modbus 应返回 ctx 错误，得到 %v", err)
	}
	if _, err := (RS485{}).Read(ctx, []Point{pt}); !errors.Is(err, context.Canceled) {
		t.Fatalf("rs485 应返回 ctx 错误，得到 %v", err)
	}
	if _, err := (MQTT{}).Read(ctx, []Point{{Code: "p1", Addr: "t"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("mqtt 应返回 ctx 错误，得到 %v", err)
	}
	if _, err := (Serial{}).Read(ctx, []Point{{Code: "p1", Addr: "device=/dev/ttyS0"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("serial 应返回 ctx 错误，得到 %v", err)
	}
}

// ---------- Modbus ----------

// mbapHeader 组装 7 字节 MBAP 头。
func mbapHeader(txn, proto, length uint16, unit byte) []byte {
	h := make([]byte, 0, 7)
	h = binary.BigEndian.AppendUint16(h, txn)
	h = binary.BigEndian.AppendUint16(h, proto)
	h = binary.BigEndian.AppendUint16(h, length)
	h = append(h, unit)
	return h
}

func TestCoverModbusParseErrors(t *testing.T) {
	cases := []struct {
		name string
		addr string
	}{
		{"func 非数字", "ip=127.0.0.1;func=zz;reg=0"},
		{"reg 非数字", "ip=127.0.0.1;func=03;reg=zz"},
		{"len 非数字", "ip=127.0.0.1;func=03;reg=0;len=zz"},
		{"len 越界", "ip=127.0.0.1;func=03;reg=0;len=200"},
	}
	m := Modbus{Timeout: 50 * time.Millisecond}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := m.Read(context.Background(), []Point{{Code: "p1", Addr: tc.addr}}); !errors.Is(err, ErrBadAddress) {
				t.Fatalf("addr=%q 期望 ErrBadAddress，得到 %v", tc.addr, err)
			}
		})
	}
}

func TestCoverModbusDialError(t *testing.T) {
	m := Modbus{
		Dial:    func(context.Context, string) (net.Conn, error) { return nil, errors.New("boom") },
		Timeout: time.Second,
	}
	_, err := m.Read(context.Background(), []Point{{Code: "p1", Addr: "ip=127.0.0.1;func=03;reg=0"}})
	if err == nil || !strings.Contains(err.Error(), "连接") {
		t.Fatalf("连接失败应报错，得到 %v", err)
	}
}

// modbusResponder 回放一次合法读寄存器响应（原样回显事务号/单元号）。
func modbusResponder(regs []uint16) func(req []byte, _ int) []byte {
	return func(req []byte, _ int) []byte {
		if len(req) < 12 {
			return nil
		}
		pdu := encodeReadRegs(req[7], regs)
		resp := make([]byte, 0, 8+len(pdu))
		resp = append(resp, req[0], req[1], req[2], req[3])
		resp = binary.BigEndian.AppendUint16(resp, uint16(1+len(pdu)))
		resp = append(resp, req[6])
		resp = append(resp, pdu...)
		return resp
	}
}

func TestCoverModbusScaleDecimalsErrors(t *testing.T) {
	cases := []struct {
		name string
		addr string
	}{
		{"scale 非法", "ip=127.0.0.1;func=03;reg=0;scale=abc"},
		{"decimals 非法", "ip=127.0.0.1;func=03;reg=0;decimals=xx"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeConn{responder: modbusResponder([]uint16{220})}
			m := Modbus{Dial: dialFake(fc), Timeout: time.Second}
			if _, err := m.Read(context.Background(), []Point{{Code: "p1", Addr: tc.addr}}); !errors.Is(err, ErrBadAddress) {
				t.Fatalf("期望 ErrBadAddress，得到 %v", err)
			}
		})
	}
}

func TestCoverModbusReadTCPResponseBranches(t *testing.T) {
	req := modbusReq{function: 0x03, unit: 1, qty: 1}
	txn := uint16(0x1234)
	cases := []struct {
		name string
		in   []byte
	}{
		{"读响应头失败", nil},
		{"事务号不匹配", append(mbapHeader(0x9999, 0, 2, 1), 0x03)},
		{"协议号非零", append(mbapHeader(txn, 1, 2, 1), 0x03)},
		{"从站号不匹配", append(mbapHeader(txn, 0, 2, 9), 0x03)},
		{"长度非法", mbapHeader(txn, 0, 1, 1)},
		{"读响应 PDU 失败", mbapHeader(txn, 0, 5, 1)},
		{"异常缺少错误码", append(mbapHeader(txn, 0, 2, 1), 0x83)},
		{"功能码不匹配", append(mbapHeader(txn, 0, 5, 1), 0x04, 0x02, 0x00, 0x01)},
		{"缺少字节计数", append(mbapHeader(txn, 0, 2, 1), 0x03)},
		{"字节数不匹配", append(mbapHeader(txn, 0, 5, 1), 0x03, 0x04, 0x00, 0x01)},
		{"响应数据不足", append(mbapHeader(txn, 0, 3, 1), 0x03, 0x02)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeConn{}
			fc.in.Write(tc.in)
			if _, err := modbusReadTCPResponse(fc, txn, req); err == nil {
				t.Fatalf("用例 %q 期望报错", tc.name)
			}
		})
	}

	fc := &fakeConn{}
	fc.in.Write(append(mbapHeader(txn, 0, 5, 1), 0x03, 0x02, 0x00, 0xDC))
	regs, err := modbusReadTCPResponse(fc, txn, req)
	if err != nil || len(regs) != 1 || regs[0] != 220 {
		t.Fatalf("正常响应应解出 220：regs=%v err=%v", regs, err)
	}
}

func TestCoverModbusWriteErrorAndUnknownException(t *testing.T) {
	fc := &fakeConn{writeErr: errors.New("boom")}
	if _, err := modbusReadTCP(context.Background(), fc, modbusReq{function: 0x03, unit: 1, qty: 1}, time.Second); err == nil {
		t.Fatal("写请求失败应报错")
	}
	if err := modbusException(0x03, 0x99); err == nil || !strings.Contains(err.Error(), "未知异常") {
		t.Fatalf("未知异常码应给出可读错误，得到 %v", err)
	}
}

// ---------- RS485 ----------

func TestCoverRS485DialAndScaleErrors(t *testing.T) {
	pt := Point{Code: "p1", Addr: "device=tcp://127.0.0.1:4001;func=03;reg=0"}
	r := RS485{Dial: func(context.Context, string) (net.Conn, error) { return nil, errors.New("boom") }, Timeout: time.Second}
	if _, err := r.Read(context.Background(), []Point{pt}); err == nil || !strings.Contains(err.Error(), "连接") {
		t.Fatalf("连接失败应报错，得到 %v", err)
	}

	cases := []struct {
		name string
		addr string
	}{
		{"scale 非法", "device=tcp://127.0.0.1:4001;func=03;reg=0;scale=abc"},
		{"decimals 非法", "device=tcp://127.0.0.1:4001;func=03;reg=0;decimals=xx"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeConn{}
			fc.in.Write(appendCRC([]byte{1, 0x03, 2, 0x00, 0xDC}))
			rr := RS485{Dial: dialFake(fc), Timeout: time.Second}
			if _, err := rr.Read(context.Background(), []Point{{Code: "p1", Addr: tc.addr}}); !errors.Is(err, ErrBadAddress) {
				t.Fatalf("期望 ErrBadAddress，得到 %v", err)
			}
		})
	}
}

func TestCoverRS485ParseBranches(t *testing.T) {
	host, err := parseRS485Addr(Point{Code: "p1", Addr: "host=127.0.0.1;slave=1;func=03;reg=0"})
	if err != nil || host.endpoint != "127.0.0.1:4001" {
		t.Fatalf("host 无端口应补默认 4001：endpoint=%q err=%v", host.endpoint, err)
	}

	cases := []struct {
		name string
		addr string
	}{
		{"slave 非数字", "device=tcp://127.0.0.1:4001;slave=abc;reg=0"},
		{"func 非数字", "device=tcp://127.0.0.1:4001;func=zz;reg=0"},
		{"reg 非数字", "device=tcp://127.0.0.1:4001;func=03;reg=zz"},
		{"len 非数字", "device=tcp://127.0.0.1:4001;func=03;reg=0;len=zz"},
		{"len 越界", "device=tcp://127.0.0.1:4001;func=03;reg=0;len=0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseRS485Addr(Point{Code: "p1", Addr: tc.addr}); !errors.Is(err, ErrBadAddress) {
				t.Fatalf("addr=%q 期望 ErrBadAddress，得到 %v", tc.addr, err)
			}
		})
	}
}

func TestCoverRS485ReadRTUBranches(t *testing.T) {
	req := rs485Req{slave: 1, function: 0x03, qty: 1}
	cases := []struct {
		name string
		in   []byte
	}{
		{"读响应失败", nil},
		{"从站地址不匹配", []byte{9, 0x03}},
		{"异常响应读取失败", []byte{1, 0x83}},
		{"异常响应 CRC 失败", []byte{1, 0x83, 0x02, 0x00, 0x00}},
		{"功能码不匹配", []byte{1, 0x04, 2, 0x00, 0xDC, 0x00, 0x00}},
		{"读字节计数失败", []byte{1, 0x03}},
		{"字节数不匹配", []byte{1, 0x03, 0x04, 0x00}},
		{"读寄存器数据失败", []byte{1, 0x03, 0x02, 0x00}},
		{"读 CRC 失败", []byte{1, 0x03, 0x02, 0x00, 0xDC}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeConn{}
			fc.in.Write(tc.in)
			if _, err := rs485ReadRTU(context.Background(), fc, req, time.Second); err == nil {
				t.Fatalf("用例 %q 期望报错", tc.name)
			}
		})
	}

	fc := &fakeConn{writeErr: errors.New("boom")}
	if _, err := rs485ReadRTU(context.Background(), fc, req, time.Second); err == nil {
		t.Fatal("写请求失败应报错")
	}

	ok := &fakeConn{}
	ok.in.Write(appendCRC([]byte{1, 0x03, 2, 0x00, 0xDC}))
	regs, err := rs485ReadRTU(context.Background(), ok, req, time.Second)
	if err != nil || len(regs) != 1 || regs[0] != 220 {
		t.Fatalf("正常响应应解出 220：regs=%v err=%v", regs, err)
	}
}

// ---------- serial ----------

func TestCoverSerialBranches(t *testing.T) {
	// 无测点地址（缺 device）→ parseSerialAddr 报错，Read 返回。
	if _, err := (Serial{}).Read(context.Background(), []Point{{Code: "x", Addr: "slave=1"}}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("缺 device 应返回 ErrNotConfigured，得到 %v", err)
	}
	// Read 打开串口失败（非 linux）→ 返回可读错误。
	if _, err := (Serial{}).Read(context.Background(), []Point{{Code: "x", Addr: "device=/dev/ttyS0;reg=0"}}); err == nil {
		t.Fatal("非 linux 打开串口应失败")
	}

	// parseSerialAddr 其余取值分支。
	if _, err := parseSerialAddr(Point{Code: "x", Addr: "device=/dev/ttyS0;databits=xx"}); !errors.Is(err, ErrBadAddress) {
		t.Fatalf("databits 非数字应返回 ErrBadAddress，得到 %v", err)
	}
	if cfg, err := parseSerialAddr(Point{Code: "x", Addr: "device=/dev/ttyS0;parity=odd"}); err != nil || cfg.Parity != "o" {
		t.Fatalf("parity=odd 应归一为 o：cfg=%+v err=%v", cfg, err)
	}
	if _, err := parseSerialAddr(Point{Code: "x", Addr: "device=/dev/ttyS0;stopbits=xx"}); !errors.Is(err, ErrBadAddress) {
		t.Fatalf("stopbits 非数字应返回 ErrBadAddress，得到 %v", err)
	}

	// translateSerialAddr：无 '=' 的段应被跳过，device 段被改写。
	got := translateSerialAddr("junk;device=/dev/ttyS0;reg=0")
	if !strings.Contains(got, "junk;") || !strings.Contains(got, "device=tcp://serial") {
		t.Fatalf("改写结果不符：%q", got)
	}
}

// ---------- MQTT ----------

func mqttConnack(code byte) []byte { return []byte{0x20, 0x02, 0x00, code} }

func mqttPublishPacket(topic, payload string) []byte {
	var body bytes.Buffer
	writeMQTTString(&body, topic)
	body.WriteString(payload)
	var pkt bytes.Buffer
	_ = writeMQTTPacket(&pkt, 0x30, body.Bytes())
	return pkt.Bytes()
}

func TestCoverMQTTReadBranches(t *testing.T) {
	// broker 冲突：两个测点各带不同 broker。
	m := MQTT{Timeout: 100 * time.Millisecond}
	pts := []Point{
		{Code: "a", Addr: "topic=t1;broker=127.0.0.1:1"},
		{Code: "b", Addr: "topic=t2;broker=127.0.0.1:2"},
	}
	if _, err := m.Read(context.Background(), pts); !errors.Is(err, ErrBadAddress) {
		t.Fatalf("broker 冲突应返回 ErrBadAddress，得到 %v", err)
	}

	// 连接失败 + 默认超时（Timeout=0）。
	m2 := MQTT{
		Broker:  "127.0.0.1:1883",
		Timeout: 0,
		Dial:    func(context.Context, string) (net.Conn, error) { return nil, errors.New("boom") },
	}
	if _, err := m2.Read(context.Background(), []Point{{Code: "a", Addr: "t"}}); err == nil || !strings.Contains(err.Error(), "连接 broker") {
		t.Fatalf("连接失败应报错，得到 %v", err)
	}

	// mqttConnect 失败（无 CONNACK）。
	m3 := MQTT{Broker: "x", Timeout: 100 * time.Millisecond, Dial: dialFake(&fakeConn{})}
	if _, err := m3.Read(context.Background(), []Point{{Code: "a", Addr: "t"}}); err == nil {
		t.Fatal("缺少 CONNACK 应报错")
	}

	// mqttConnect 成功后 SUBSCRIBE 写失败。
	subFail := &fakeConn{failSeq: 2, responder: func(_ []byte, seq int) []byte {
		if seq == 1 {
			return mqttConnack(0x00)
		}
		return nil
	}}
	m4 := MQTT{Broker: "x", Timeout: 100 * time.Millisecond, Dial: dialFake(subFail)}
	if _, err := m4.Read(context.Background(), []Point{{Code: "a", Addr: "t"}}); err == nil || !strings.Contains(err.Error(), "SUBSCRIBE") {
		t.Fatalf("SUBSCRIBE 写失败应报错，得到 %v", err)
	}

	// 读循环：先遇到未知 topic（跳过），再 EOF 报错。
	loop := &fakeConn{responder: func(_ []byte, seq int) []byte {
		switch seq {
		case 1:
			return mqttConnack(0x00)
		case 2:
			return mqttPublishPacket("other/topic", "1")
		}
		return nil
	}}
	m5 := MQTT{Broker: "x", Timeout: 100 * time.Millisecond, Dial: dialFake(loop)}
	out, err := m5.Read(context.Background(), []Point{{Code: "a", Addr: "t"}})
	if err == nil || !strings.Contains(err.Error(), "读报文失败") {
		t.Fatalf("未知 topic 后 EOF 应报读报文失败，得到 out=%v err=%v", out, err)
	}
}

func TestCoverMQTTCollectedDedup(t *testing.T) {
	targets := []mqttTarget{
		{point: Point{Code: "a"}, topic: "t"},
		{point: Point{Code: "b"}, topic: "t"},
	}
	collected := map[string]Sample{"t": {Point: "a", Value: 1}}
	out := mqttCollected(targets, collected)
	if len(out) != 1 {
		t.Fatalf("同名 topic 应去重，得到 %+v", out)
	}
}

func TestCoverMQTTConnectBranches(t *testing.T) {
	// 写 CONNECT 失败。
	if err := mqttConnect(&fakeConn{writeErr: errors.New("boom")}, "id"); err == nil {
		t.Fatal("写 CONNECT 失败应报错")
	}
	// 读 CONNACK 失败。
	if err := mqttConnect(&fakeConn{}, "id"); err == nil {
		t.Fatal("读 CONNACK 失败应报错")
	}
	// 非 CONNACK 报文。
	bad := &fakeConn{responder: func(_ []byte, _ int) []byte { return []byte{0x30, 0x00} }}
	if err := mqttConnect(bad, "id"); err == nil {
		t.Fatal("非 CONNACK 应报错")
	}
	// CONNACK 长度非法。
	short := &fakeConn{responder: func(_ []byte, _ int) []byte { return []byte{0x20, 0x01, 0x00} }}
	if err := mqttConnect(short, "id"); err == nil {
		t.Fatal("CONNACK 过短应报错")
	}
	// 连接被拒绝（返回码非 0）。
	reject := &fakeConn{responder: func(_ []byte, _ int) []byte { return mqttConnack(0x05) }}
	if err := mqttConnect(reject, "id"); err == nil || !strings.Contains(err.Error(), "拒绝") {
		t.Fatalf("拒绝码应报错，得到 %v", err)
	}
}

func TestCoverMQTTSubscribeWriteError(t *testing.T) {
	if err := mqttSubscribe(&fakeConn{writeErr: errors.New("boom")}, 1, []string{"t"}); err == nil {
		t.Fatal("写 SUBSCRIBE 失败应报错")
	}
}

func TestCoverParseMQTTPublishBranches(t *testing.T) {
	if _, _, err := parseMQTTPublish(0x30, []byte{0x00}); err == nil {
		t.Fatal("topic 长度不足应报错")
	}
	// qos>0 但缺少 packet id。
	if _, _, err := parseMQTTPublish(0x32, []byte{0x00, 0x01, 'a'}); err == nil {
		t.Fatal("qos>0 缺 packet id 应报错")
	}
	topic, data, err := parseMQTTPublish(0x30, append([]byte{0x00, 0x02}, []byte("ok")...))
	if err != nil || topic != "ok" || len(data) != 0 {
		t.Fatalf("正常 PUBLISH 解析失败：topic=%q data=%v err=%v", topic, data, err)
	}
}

func TestCoverMQTTPayloadAndHelpers(t *testing.T) {
	now := time.Unix(1700000000, 0)
	p := Point{Code: "c", Unit: "U", Scale: 2, Decimals: 1}

	if s, ok := mqttParsePayload(p, []byte("  "), now); ok || s.Point != "c" {
		t.Fatalf("空 payload 应 ok=false，得到 %+v %v", s, ok)
	}
	if _, ok := mqttParsePayload(p, []byte("{bad"), now); ok {
		t.Fatal("非法 JSON 应 ok=false")
	}
	if _, ok := mqttParsePayload(p, []byte(`{"nope":1}`), now); ok {
		t.Fatal("缺 value 字段应 ok=false")
	}
	if _, ok := mqttParsePayload(p, []byte("abc"), now); ok {
		t.Fatal("非数字文本应 ok=false")
	}
	s, ok := mqttParsePayload(p, []byte(`{"value":"3.5","unit":"kg","ts":1700000000}`), now)
	if !ok || s.Value != 7 || s.Unit != "kg" || s.At.Unix() != 1700000000 {
		t.Fatalf("字符串数值 JSON 解析不符：%+v ok=%v", s, ok)
	}

	// mqttNumberField 各分支。
	if v, ok := mqttNumberField(map[string]any{"value": float64(1.5)}, "value"); !ok || v != 1.5 {
		t.Fatalf("float64 分支失败：%v %v", v, ok)
	}
	if v, ok := mqttNumberField(map[string]any{"value": json.Number("2.5")}, "value"); !ok || v != 2.5 {
		t.Fatalf("json.Number 分支失败：%v %v", v, ok)
	}
	if v, ok := mqttNumberField(map[string]any{"value": "3.5"}, "value"); !ok || v != 3.5 {
		t.Fatalf("string 分支失败：%v %v", v, ok)
	}
	if _, ok := mqttNumberField(map[string]any{"value": true}, "value"); ok {
		t.Fatal("未知类型应 ok=false")
	}

	// mqttTimestamp 各分支。
	if ts, ok := mqttTimestamp(map[string]any{"ts": float64(10)}); !ok || ts.Unix() != 10 {
		t.Fatalf("unix 秒分支失败：%v %v", ts, ok)
	}
	if ts, ok := mqttTimestamp(map[string]any{"time": "2026-10-18T08:00:00Z"}); !ok || ts.Year() != 2026 {
		t.Fatalf("RFC3339 分支失败：%v %v", ts, ok)
	}
	if ts, ok := mqttTimestamp(map[string]any{"timestamp": "1700000000"}); !ok || ts.Unix() != 1700000000 {
		t.Fatalf("数字字符串分支失败：%v %v", ts, ok)
	}
	if _, ok := mqttTimestamp(map[string]any{"other": 1}); ok {
		t.Fatal("无时间戳键应 ok=false")
	}
}

func TestCoverMQTTPacketCodec(t *testing.T) {
	if _, _, err := readMQTTPacket(bytes.NewReader([]byte{0x30})); err == nil {
		t.Fatal("剩余长度读取失败应报错")
	}
	if _, _, err := readMQTTPacket(bytes.NewReader([]byte{0x30, 0x05, 0x01})); err == nil {
		t.Fatal("报文内容不足应报错")
	}
	if _, err := readMQTTRemaining(bytes.NewReader(nil)); err == nil {
		t.Fatal("剩余长度无字节应报错")
	}
	if v, err := readMQTTRemaining(bytes.NewReader([]byte{0x80, 0x01})); err != nil || v != 128 {
		t.Fatalf("变长剩余长度解析失败：v=%d err=%v", v, err)
	}
	if _, err := readMQTTRemaining(bytes.NewReader([]byte{0xFF, 0xFF, 0xFF, 0xFF})); err == nil {
		t.Fatal("超过 4 字节应报错")
	}
	if got := encodeMQTTRemaining(200); len(got) != 2 {
		t.Fatalf("200 应编码为 2 字节：%v", got)
	}
	if _, err := readMQTTString(bytes.NewReader(nil)); err == nil {
		t.Fatal("长度读取失败应报错")
	}
	if _, err := readMQTTString(bytes.NewReader([]byte{0x00, 0x05})); err == nil {
		t.Fatal("内容不足应报错")
	}
}
