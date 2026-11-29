package driver

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	mqttDefaultTimeout  = 5 * time.Second
	mqttProtocolLevel   = 0x04 // MQTT 3.1.1
	mqttKeepAlive       = 60   // 秒；本最小客户端不实现 PINGREQ（见包内说明）
	mqttPacketConnect   = 0x10
	mqttPacketConnack   = 0x20
	mqttPacketPublish   = 0x30
	mqttPacketSubscribe = 0x82
	mqttMaxRemaining    = 268435455
)

// MQTT 是 P1 的 MQTT 3.1.1 最小客户端驱动（GB/T 26882.2 分机、LS/T 1813 数字测温电缆等）。
//
// 测点地址串（Point.Addr）：
//   - 纯 topic：qc/grain/1/temperature
//   - 或带 broker：topic=qc/grain/1/temperature;broker=192.168.1.30:1883
//
// broker 取值优先级：地址串 broker= > 本结构 Broker 字段；都没有则返回 ErrNotConfigured。
// （地址串不含 '=' 时整串即 topic。）
//
// 行为：建连后发送 CONNECT（clean session）与一次 SUBSCRIBE（全部 topic，QoS0），
// 然后循环读 PUBLISH，跳过 SUBACK/PINGRESP 等控制报文；每收到一个 topic 的消息即记录。
// payload 解析：纯数字字符串（如 "12.5"）或 JSON（取 "value" 字段，可选 "unit"、
// 可选时间戳 ts/time/timestamp，支持 unix 秒或 RFC3339）。
// 返回 Sample{Point: p.Code, Value: 工程量, Unit: (payload.unit 或 p.Unit), At: (payload 时间戳或 now)}。
//
// 超时语义：Read 受 ctx/Timeout 约束；若整体超时前未收到全部 topic 的消息，则【返回已收集到的样本 +
// 可读错误】（未订阅到的 topic 不阻塞整体，也不无限等待）。
//
// 已知限制（P1 待补）：不实现 PINGREQ/自动重连/QoS1-2/遗嘱；长连接保活由上层重连策略兜底。
type MQTT struct {
	// Broker 是 broker 地址（host:port），如 127.0.0.1:1883。
	Broker string
	// Dial 可注入传输；为 nil 时使用 DialTCP。
	Dial DialFunc
	// Timeout 是整体读超时；为 0 时用 5s。
	Timeout time.Duration
	// ClientID 是 MQTT 客户端标识；为空时自动生成。
	ClientID string
}

// Name 返回驱动标识。
func (MQTT) Name() string { return "mqtt" }

// Read 订阅若干 topic 并读取一帧 PUBLISH 作为各测点读数。
func (m MQTT) Read(ctx context.Context, points []Point) ([]Sample, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("%w: mqtt 未提供测点，无可订阅的 topic", ErrNotConfigured)
	}
	broker := m.Broker
	targets := make([]mqttTarget, 0, len(points))
	for _, p := range points {
		mp := ParseAddr(p.Addr)
		if b := AddrString(mp, "broker", ""); b != "" {
			if broker != "" && broker != b {
				return nil, fmt.Errorf("%w: mqtt 测点 %q 的 broker=%q 与已解析的 %q 冲突（一个连接只能连一个 broker）", ErrBadAddress, p.Code, b, broker)
			}
			broker = b
		}
		topic := p.Addr
		if len(mp) > 0 {
			topic = AddrString(mp, "topic", "")
		}
		topic = strings.TrimSpace(topic)
		if topic == "" {
			return nil, fmt.Errorf("%w: mqtt 测点 %q 缺少 topic（形如 qc/grain/1/temperature 或 topic=...;broker=host:port）", ErrBadAddress, p.Code)
		}
		targets = append(targets, mqttTarget{point: p, topic: topic})
	}
	if strings.TrimSpace(broker) == "" {
		return nil, fmt.Errorf("%w: mqtt 未配置 broker（在驱动 Broker 字段或地址串 broker=host:port 指定）", ErrNotConfigured)
	}

	timeout := m.Timeout
	if timeout <= 0 {
		timeout = mqttDefaultTimeout
	}
	conn, err := dialFor(ctx, m.Dial, timeout, broker)
	if err != nil {
		return nil, fmt.Errorf("mqtt: 连接 broker %s 失败: %w", broker, err)
	}
	defer conn.Close()

	clientID := m.ClientID
	if clientID == "" {
		clientID = fmt.Sprintf("nextgrain-%d", time.Now().UnixNano())
	}
	if err := mqttConnect(conn, clientID); err != nil {
		return nil, err
	}
	topics := make([]string, 0, len(targets))
	seen := map[string]bool{}
	for _, t := range targets {
		if !seen[t.topic] {
			seen[t.topic] = true
			topics = append(topics, t.topic)
		}
	}
	if err := mqttSubscribe(conn, 1, topics); err != nil {
		return nil, err
	}

	deadline := deadlineFrom(ctx, timeout)
	collected := map[string]Sample{}
	for len(collected) < len(topics) {
		_ = conn.SetReadDeadline(deadline)
		header, payload, err := readMQTTPacket(conn)
		if err != nil {
			if isNetTimeout(err) || ctx.Err() != nil {
				break
			}
			return mqttCollected(targets, collected), fmt.Errorf("mqtt: 读报文失败: %w", err)
		}
		if header>>4 != mqttPacketPublish>>4 {
			continue // 跳过 SUBACK / PINGRESP 等控制报文
		}
		topic, data, perr := parseMQTTPublish(header, payload)
		if perr != nil || !seen[topic] {
			continue
		}
		for _, t := range targets {
			if t.topic != topic {
				continue
			}
			if s, ok := mqttParsePayload(t.point, data, time.Now()); ok {
				collected[topic] = s
			}
		}
	}
	out := mqttCollected(targets, collected)
	if len(collected) < len(topics) {
		return out, fmt.Errorf("mqtt: 超时前仅收到 %d/%d 个 topic 的消息（未到的 topic 不阻塞整体，返回已收集读数，请检查设备上行或增大 Timeout）", len(collected), len(topics))
	}
	return out, nil
}

type mqttTarget struct {
	point Point
	topic string
}

// mqttCollected 按测点顺序输出已收集样本，按 topic 去重。
func mqttCollected(targets []mqttTarget, collected map[string]Sample) []Sample {
	out := make([]Sample, 0, len(collected))
	seen := map[string]bool{}
	for _, t := range targets {
		if seen[t.topic] {
			continue
		}
		if s, ok := collected[t.topic]; ok {
			seen[t.topic] = true
			out = append(out, s)
		}
	}
	return out
}

// isNetTimeout 判断错误是否为网络超时（含 net.Conn 的 deadline 超时）。
func isNetTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// mqttConnect 发送 CONNECT（clean session）并校验 CONNACK。
func mqttConnect(conn net.Conn, clientID string) error {
	var vh bytes.Buffer
	writeMQTTString(&vh, "MQTT")
	vh.WriteByte(mqttProtocolLevel)
	vh.WriteByte(0x02) // Connect Flags：Clean Session
	_ = binary.Write(&vh, binary.BigEndian, uint16(mqttKeepAlive))
	writeMQTTString(&vh, clientID)
	if err := writeMQTTPacket(conn, mqttPacketConnect, vh.Bytes()); err != nil {
		return fmt.Errorf("mqtt: 发送 CONNECT 失败: %w", err)
	}
	header, payload, err := readMQTTPacket(conn)
	if err != nil {
		return fmt.Errorf("mqtt: 读 CONNACK 失败: %w", err)
	}
	if header&0xF0 != mqttPacketConnack {
		return fmt.Errorf("mqtt: 期望 CONNACK(0x20)，得到 0x%02X", header)
	}
	if len(payload) < 2 {
		return fmt.Errorf("mqtt: CONNACK 长度非法（%d）", len(payload))
	}
	if payload[1] != 0x00 {
		return fmt.Errorf("mqtt: 连接被拒绝（返回码 0x%02X）", payload[1])
	}
	return nil
}

// mqttSubscribe 发送一次 SUBSCRIBE（全部 topic，QoS0）。SUBACK 由读循环跳过。
func mqttSubscribe(conn net.Conn, packetID uint16, topics []string) error {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, packetID)
	for _, t := range topics {
		writeMQTTString(&buf, t)
		buf.WriteByte(0x00) // 请求 QoS 0
	}
	if err := writeMQTTPacket(conn, mqttPacketSubscribe, buf.Bytes()); err != nil {
		return fmt.Errorf("mqtt: 发送 SUBSCRIBE 失败: %w", err)
	}
	return nil
}

// parseMQTTPublish 解析 PUBLISH 的 topic 与 payload（QoS>0 时跳过 packet id）。
func parseMQTTPublish(header byte, payload []byte) (string, []byte, error) {
	r := bytes.NewReader(payload)
	topic, err := readMQTTString(r)
	if err != nil {
		return "", nil, err
	}
	qos := (header >> 1) & 0x03
	if qos > 0 {
		var pid uint16
		if err := binary.Read(r, binary.BigEndian, &pid); err != nil {
			return "", nil, err
		}
	}
	data := make([]byte, r.Len())
	if _, err := io.ReadFull(r, data); err != nil {
		return "", nil, err
	}
	return topic, data, nil
}

// mqttParsePayload 把 payload 解析为样本：纯数字字符串或 JSON（取 value/unit/时间戳）。
func mqttParsePayload(p Point, data []byte, now time.Time) (Sample, bool) {
	s := Sample{Point: p.Code, Unit: p.Unit, At: now}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return s, false
	}
	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
			return s, false
		}
		raw, ok := mqttNumberField(obj, "value")
		if !ok {
			return s, false
		}
		s.Value = applyScale(raw, p.Scale, p.Decimals)
		if u, ok := obj["unit"].(string); ok && u != "" {
			s.Unit = u
		}
		if ts, ok := mqttTimestamp(obj); ok {
			s.At = ts
		}
		return s, true
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return s, false
	}
	s.Value = applyScale(v, p.Scale, p.Decimals)
	return s, true
}

// mqttNumberField 从 JSON 对象取数值字段，兼容 number 与字符串。
func mqttNumberField(obj map[string]any, key string) (float64, bool) {
	switch v := obj[key].(type) {
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// mqttTimestamp 从 JSON 对象取可选时间戳（ts/time/timestamp/at），支持 unix 秒或 RFC3339。
func mqttTimestamp(obj map[string]any) (time.Time, bool) {
	for _, key := range []string{"ts", "time", "timestamp", "at"} {
		v, ok := obj[key]
		if !ok {
			continue
		}
		switch t := v.(type) {
		case float64:
			return time.Unix(int64(t), 0), true
		case string:
			if ts, err := time.Parse(time.RFC3339, t); err == nil {
				return ts, true
			}
			if sec, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
				return time.Unix(sec, 0), true
			}
		}
	}
	return time.Time{}, false
}

// writeMQTTPacket 写出「固定头 + 剩余长度 + 内容」。
func writeMQTTPacket(w io.Writer, header byte, payload []byte) error {
	buf := make([]byte, 0, len(payload)+5)
	buf = append(buf, header)
	buf = append(buf, encodeMQTTRemaining(len(payload))...)
	buf = append(buf, payload...)
	_, err := w.Write(buf)
	return err
}

// readMQTTPacket 读出一个 MQTT 控制报文，返回固定头首字节与内容。
func readMQTTPacket(r io.Reader) (byte, []byte, error) {
	var first [1]byte
	if _, err := io.ReadFull(r, first[:]); err != nil {
		return 0, nil, err
	}
	rem, err := readMQTTRemaining(r)
	if err != nil {
		return 0, nil, err
	}
	buf := make([]byte, rem)
	if rem > 0 {
		if _, err := io.ReadFull(r, buf); err != nil {
			return 0, nil, err
		}
	}
	return first[0], buf, nil
}

// readMQTTRemaining 读取变长「剩余长度」（最多 4 字节）。
func readMQTTRemaining(r io.Reader) (int, error) {
	mult := 1
	value := 0
	for i := 0; i < 4; i++ {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		value += int(b[0]&0x7F) * mult
		if b[0]&0x80 == 0 {
			return value, nil
		}
		mult *= 128
	}
	return 0, errors.New("mqtt: 剩余长度超过 4 字节")
}

// encodeMQTTRemaining 把剩余长度编码为变长整数。
func encodeMQTTRemaining(n int) []byte {
	out := make([]byte, 0, 4)
	for {
		digit := byte(n % 128)
		n /= 128
		if n > 0 {
			digit |= 0x80
		}
		out = append(out, digit)
		if n == 0 {
			return out
		}
	}
}

// writeMQTTString 写出「长度(2) + UTF-8 字节」的 MQTT 字符串。
func writeMQTTString(w *bytes.Buffer, s string) {
	_ = binary.Write(w, binary.BigEndian, uint16(len(s)))
	w.WriteString(s)
}

// readMQTTString 读出一个 MQTT 字符串（长度(2) + 内容）。
func readMQTTString(r *bytes.Reader) (string, error) {
	var length uint16
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return "", err
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

// 自注册，使注册表开箱即可枚举到 mqtt 驱动（零值即可用）。
func init() {
	_ = Register(MQTT{})
}
