package driver

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

type mqttPub struct {
	topic   string
	payload string
}

// mqttMockServer 起一个本地 mock MQTT broker，接受一条连接并把连接交给 script；
// script 的返回值经 errc 回传，供测试断言协议结构。
func mqttMockServer(t *testing.T, script func(net.Conn) error) (broker string, errc chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	errc = make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errc <- err
			return
		}
		defer conn.Close()
		errc <- script(conn)
	}()
	return ln.Addr().String(), errc
}

// mqttScript 回放最小握手：校验 CONNECT/SUBSCRIBE 结构 -> CONNACK -> SUBACK -> (干扰)PINGRESP -> PUBLISH。
func mqttScript(pubs []mqttPub) func(net.Conn) error {
	return func(conn net.Conn) error {
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

		header, payload, err := readMQTTPacket(conn)
		if err != nil {
			return fmt.Errorf("读 CONNECT: %w", err)
		}
		if header != 0x10 {
			return fmt.Errorf("期望 CONNECT(0x10)，得到 0x%02X", header)
		}
		r := bytes.NewReader(payload)
		proto, err := readMQTTString(r)
		if err != nil {
			return fmt.Errorf("读协议名: %w", err)
		}
		if proto != "MQTT" {
			return fmt.Errorf("协议名=%q，期望 MQTT", proto)
		}
		level, err := r.ReadByte()
		if err != nil {
			return err
		}
		if level != mqttProtocolLevel {
			return fmt.Errorf("协议级别=%d，期望 %d", level, mqttProtocolLevel)
		}
		flags, err := r.ReadByte()
		if err != nil {
			return err
		}
		if flags&0x02 == 0 {
			return fmt.Errorf("期望 Clean Session 位已置，flags=0x%02X", flags)
		}
		var keep uint16
		if err := binary.Read(r, binary.BigEndian, &keep); err != nil {
			return err
		}
		clientID, err := readMQTTString(r)
		if err != nil {
			return err
		}
		if clientID == "" {
			return errors.New("ClientID 为空")
		}
		if err := writeMQTTPacket(conn, 0x20, []byte{0x00, 0x00}); err != nil {
			return err
		}

		header, payload, err = readMQTTPacket(conn)
		if err != nil {
			return fmt.Errorf("读 SUBSCRIBE: %w", err)
		}
		if header != 0x82 {
			return fmt.Errorf("期望 SUBSCRIBE(0x82)，得到 0x%02X", header)
		}
		r = bytes.NewReader(payload)
		var packetID uint16
		if err := binary.Read(r, binary.BigEndian, &packetID); err != nil {
			return err
		}
		var topics []string
		for r.Len() > 0 {
			topic, err := readMQTTString(r)
			if err != nil {
				return err
			}
			qos, err := r.ReadByte()
			if err != nil {
				return err
			}
			if qos != 0x00 {
				return fmt.Errorf("topic %q 请求 QoS=%d，期望 0", topic, qos)
			}
			topics = append(topics, topic)
		}
		if len(topics) == 0 {
			return errors.New("SUBSCRIBE 未包含 topic")
		}
		suback := []byte{byte(packetID >> 8), byte(packetID)}
		for range topics {
			suback = append(suback, 0x00)
		}
		if err := writeMQTTPacket(conn, 0x90, suback); err != nil {
			return err
		}
		// 干扰控制报文：客户端应跳过 PINGRESP。
		if err := writeMQTTPacket(conn, 0xD0, nil); err != nil {
			return err
		}
		for _, p := range pubs {
			var body bytes.Buffer
			writeMQTTString(&body, p.topic)
			body.WriteString(p.payload)
			if err := writeMQTTPacket(conn, 0x30, body.Bytes()); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestMQTTReadNumeric(t *testing.T) {
	pubs := []mqttPub{
		{topic: "qc/grain/1/temperature", payload: "22.5"},
		{topic: "qc/grain/1/humidity", payload: "63"},
	}
	broker, errc := mqttMockServer(t, mqttScript(pubs))
	m := MQTT{Timeout: 2 * time.Second}
	// broker 通过地址串指定，验证 topic=...;broker=... 写法。
	points := []Point{
		{Code: "TC-1", Metric: "temperature", Unit: "℃", Addr: "topic=qc/grain/1/temperature;broker=" + broker},
		{Code: "TH-1", Metric: "humidity", Unit: "%", Addr: "topic=qc/grain/1/humidity;broker=" + broker},
	}
	out, err := m.Read(context.Background(), points)
	if err != nil {
		t.Fatalf("Read 错误: %v", err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("mock broker 校验失败: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("样本数=%d, 期望 2：%+v", len(out), out)
	}
	byPoint := map[string]Sample{}
	for _, s := range out {
		byPoint[s.Point] = s
	}
	if got := byPoint["TC-1"]; got.Value != 22.5 || got.Unit != "℃" {
		t.Errorf("TC-1=%+v，期望 22.5 ℃", got)
	}
	if got := byPoint["TH-1"]; got.Value != 63 || got.Unit != "%" {
		t.Errorf("TH-1=%+v，期望 63 %%", got)
	}
}

func TestMQTTReadJSON(t *testing.T) {
	ts := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC).Unix()
	payload := fmt.Sprintf(`{"value":63.5,"unit":"%%RH","ts":%d}`, ts)
	broker, errc := mqttMockServer(t, mqttScript([]mqttPub{{topic: "qc/grain/1/humidity", payload: payload}}))
	m := MQTT{Broker: broker, Timeout: 2 * time.Second}
	points := []Point{{Code: "TH-1", Metric: "humidity", Unit: "%", Addr: "qc/grain/1/humidity"}}
	out, err := m.Read(context.Background(), points)
	if err != nil {
		t.Fatalf("Read 错误: %v", err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("mock broker 校验失败: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("样本数=%d, 期望 1", len(out))
	}
	if out[0].Value != 63.5 {
		t.Errorf("Value=%v, 期望 63.5", out[0].Value)
	}
	if out[0].Unit != "%RH" {
		t.Errorf("Unit=%q, 期望 payload 单位 %%RH", out[0].Unit)
	}
	if out[0].At.Unix() != ts {
		t.Errorf("At=%v, 期望 unix %d", out[0].At, ts)
	}
}

// TestMQTTReadPartial 校验个别 topic 未上行时不阻塞整体：超时后返回已收集样本 + 可读错误。
func TestMQTTReadPartial(t *testing.T) {
	script := func(conn net.Conn) error {
		err := mqttScript([]mqttPub{{topic: "qc/grain/1/temperature", payload: "22.5"}})(conn)
		if err != nil {
			return err
		}
		time.Sleep(400 * time.Millisecond)
		return nil
	}
	broker, errc := mqttMockServer(t, script)
	m := MQTT{Broker: broker, Timeout: 200 * time.Millisecond}
	points := []Point{
		{Code: "TC-1", Unit: "℃", Addr: "qc/grain/1/temperature"},
		{Code: "TH-1", Unit: "%", Addr: "qc/grain/1/humidity"},
	}
	out, err := m.Read(context.Background(), points)
	if err == nil {
		t.Fatal("未收齐全部 topic 时应返回错误")
	}
	if len(out) != 1 || out[0].Point != "TC-1" {
		t.Fatalf("应返回已收集的 1 条样本，得到 %+v（err=%v）", out, err)
	}
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("mock broker 校验失败: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("mock broker 未结束")
	}
}

func TestMQTTConfigErrors(t *testing.T) {
	cases := []struct {
		name   string
		broker string
		addr   string
		want   error
	}{
		{"missing broker", "", "qc/grain/1/temperature", ErrNotConfigured},
		{"missing topic", "127.0.0.1:1883", "", ErrBadAddress},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := MQTT{Broker: tc.broker, Timeout: 100 * time.Millisecond}
			_, err := m.Read(context.Background(), []Point{{Code: "p1", Addr: tc.addr}})
			if !errors.Is(err, tc.want) {
				t.Fatalf("期望 %v，得到 %v", tc.want, err)
			}
		})
	}
	if _, err := (MQTT{}).Read(context.Background(), nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("空测点应返回 ErrNotConfigured，得到 %v", err)
	}
}
