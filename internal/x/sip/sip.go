// Package sip 实现 GB/T 28181 信令客户端的最小可用子集：注册（含 RFC 2617 Digest 认证挑战）、
// 心跳、设备目录与设备状态查询。只做信令，不做流媒体转发（媒体由对接平台承担）。
//
// 纯标准库（net、encoding/xml、crypto/md5 等），零新增依赖；UDP 传输可注入 net.Conn，
// 便于进程内 mock 平台单测，不依赖外网。
package sip

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// 统一错误：调用方用 errors.Is 判定。
var (
	// ErrTimeout 表示在超时时间内没有收到匹配的响应。
	ErrTimeout = errors.New("sip: 超时未收到响应")
	// ErrUnauthorized 表示平台返回 401/407，且认证挑战后仍未通过。
	ErrUnauthorized = errors.New("sip: 认证失败")
	// ErrPlatform 表示平台返回非预期状态码，或响应报文非法 / SN 不匹配。
	ErrPlatform = errors.New("sip: 平台返回错误")
	// ErrInvalid 表示报文无法解析（起始行 / 头 / 分隔空行缺失）。
	ErrInvalid = errors.New("sip: 报文非法")
)

const (
	sipVersion  = "SIP/2.0"
	userAgent   = "nexgrain-sip/1.0"
	maxForwards = "70"

	defaultExpires = 3600 * time.Second
	defaultTimeout = 5 * time.Second
	defaultPort    = 5060
)

// ContentTypeXML 是 28181 MANSCDP 报文体常用的 Content-Type（大小写以平台为准）。
const ContentTypeXML = "Application/MANSCDP+xml"

// Header 是 SIP 头字段；同名头可能出现多次，用切片按顺序保留。
type Header struct {
	Name  string
	Value string
}

// Message 是一条已解析（或待发送）的 SIP 报文：请求或响应。
type Message struct {
	IsRequest  bool
	Method     string // 请求方法（REGISTER / MESSAGE），仅请求
	URI        string // Request-URI，仅请求
	StatusCode int    // 状态码，仅响应
	Reason     string // 状态原因短语，仅响应
	Headers    []Header
	Body       []byte
}

// Get 返回首个同名头的值（大小写不敏感），不存在返回空串。
func (m *Message) Get(name string) string {
	for _, h := range m.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// All 返回所有同名头的值。
func (m *Message) All(name string) []string {
	var out []string
	for _, h := range m.Headers {
		if strings.EqualFold(h.Name, name) {
			out = append(out, h.Value)
		}
	}
	return out
}

// Bytes 把报文序列化为 UTF-8 字节（行分隔用 CRLF，与 SIP 一致）。
func (m *Message) Bytes() []byte {
	var b bytes.Buffer
	if m.IsRequest {
		fmt.Fprintf(&b, "%s %s %s\r\n", m.Method, m.URI, sipVersion)
	} else {
		fmt.Fprintf(&b, "%s %d %s\r\n", sipVersion, m.StatusCode, m.Reason)
	}
	for _, h := range m.Headers {
		fmt.Fprintf(&b, "%s: %s\r\n", h.Name, h.Value)
	}
	b.WriteString("\r\n")
	b.Write(m.Body)
	return b.Bytes()
}

// Request 是待发送的 SIP 请求（由 client.go 的构造器产出）。
type Request struct {
	Method  string
	URI     string
	Headers []Header
	Body    []byte
}

// Bytes 把请求序列化为 UTF-8 字节。
func (r *Request) Bytes() []byte {
	return (&Message{IsRequest: true, Method: r.Method, URI: r.URI, Headers: r.Headers, Body: r.Body}).Bytes()
}

// Reply 复制请求的会话头（Via/From/To/Call-ID/CSeq）构造一条响应，供 mock 平台与单测使用；
// extra 追加额外头（如 401 的 WWW-Authenticate）。
func Reply(req *Message, code int, reason string, body []byte, extra ...Header) *Message {
	m := &Message{StatusCode: code, Reason: reason, Body: body}
	for _, name := range []string{"Via", "From", "To", "Call-ID", "CSeq"} {
		if v := req.Get(name); v != "" {
			m.Headers = append(m.Headers, Header{Name: name, Value: v})
		}
	}
	m.Headers = append(m.Headers, extra...)
	m.Headers = append(m.Headers,
		Header{Name: "User-Agent", Value: userAgent},
		Header{Name: "Content-Type", Value: ContentTypeXML},
		Header{Name: "Content-Length", Value: strconv.Itoa(len(body))},
	)
	return m
}

// ParseMessage 解析一条 SIP 报文；头 / 体用空行分隔，兼容 CRLF 与 LF。
func ParseMessage(raw []byte) (*Message, error) {
	head, body, ok := splitMessage(raw)
	if !ok {
		return nil, fmt.Errorf("%w: 缺少头/体分隔空行", ErrInvalid)
	}
	lines := strings.Split(string(head), "\n")
	m := &Message{}
	var first string
	i := 0
	for ; i < len(lines); i++ {
		if s := strings.TrimSpace(strings.TrimRight(lines[i], "\r")); s != "" {
			first = s
			i++
			break
		}
	}
	if first == "" {
		return nil, fmt.Errorf("%w: 起始行缺失", ErrInvalid)
	}
	if strings.HasPrefix(first, sipVersion+" ") {
		rest := strings.TrimSpace(strings.TrimPrefix(first, sipVersion+" "))
		code, reason := rest, ""
		if sp := strings.IndexByte(rest, ' '); sp >= 0 {
			code, reason = rest[:sp], strings.TrimSpace(rest[sp+1:])
		}
		n, err := strconv.Atoi(code)
		if err != nil {
			return nil, fmt.Errorf("%w: 状态行非法 %q", ErrInvalid, first)
		}
		m.StatusCode, m.Reason = n, reason
	} else {
		parts := strings.SplitN(first, " ", 3)
		if len(parts) < 3 {
			return nil, fmt.Errorf("%w: 请求行非法 %q", ErrInvalid, first)
		}
		m.IsRequest, m.Method, m.URI = true, parts[0], parts[1]
	}
	for ; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		m.Headers = append(m.Headers, Header{
			Name:  strings.TrimSpace(line[:colon]),
			Value: strings.TrimSpace(line[colon+1:]),
		})
	}
	m.Body = body
	return m, nil
}

// splitMessage 按首个空行把头与体分开，兼容 CRLF 与 LF。
func splitMessage(raw []byte) (head, body []byte, ok bool) {
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		return raw[:i], raw[i+4:], true
	}
	if i := bytes.Index(raw, []byte("\n\n")); i >= 0 {
		return raw[:i], raw[i+2:], true
	}
	return nil, nil, false
}

// randHex 返回 n 字节的随机十六进制串（分支参数 / tag / Call-ID / cnonce 用）。
func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand 失败极罕见：退回时间戳保证唯一性，不 panic。
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

// newBranch 生成 RFC 3261 规定的魔法 cookie 前缀（z9hG4bK）分支参数。
func newBranch() string { return "z9hG4bK" + randHex(12) }

// newTag 生成 From 头的 tag 参数。
func newTag() string { return randHex(8) }

// newCallID 生成 Call-ID。
func newCallID() string { return randHex(16) }

// deadlineFrom 取 ctx 截止时间；没有则用 timeout（<=0 时用默认 5s）从现在起算。
func deadlineFrom(ctx context.Context, timeout time.Duration) time.Time {
	if d, ok := ctx.Deadline(); ok {
		return d
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return time.Now().Add(timeout)
}

// matches 判断响应是否属于某次请求（Call-ID 一致，CSeq 号一致或缺失）。
func matches(m *Message, callID string, cseq uint32) bool {
	if m.Get("Call-ID") != callID {
		return false
	}
	fields := strings.Fields(m.Get("CSeq"))
	if len(fields) == 0 {
		return true
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil {
		return true
	}
	return uint32(n) == cseq
}

// dialUDP 建立一条到平台的 UDP 连接（本地端口 localPort，0 表示由系统分配）。
// 传输层抽成独立函数，便于经 Client.WithConn 注入 net.Conn 做单测。
func dialUDP(platformIP string, platformPort, localPort int) (net.Conn, error) {
	ip := net.ParseIP(platformIP)
	if ip == nil {
		return nil, fmt.Errorf("%w: 平台 IP %q 非法", ErrPlatform, platformIP)
	}
	conn, err := net.DialUDP("udp",
		&net.UDPAddr{Port: localPort},
		&net.UDPAddr{IP: ip, Port: platformPort})
	if err != nil {
		return nil, fmt.Errorf("%w: 连接平台 %s:%d 失败: %v", ErrPlatform, platformIP, platformPort, err)
	}
	return conn, nil
}
