// 本文件追加 sip 包的覆盖率测试：覆盖解析 / 认证 / 匹配 / 超时等纯函数，
// 以及用注入的 net.Conn（reactConn）驱动客户端在错误状态、缺失头、读超时下的分支。
// 复用同包 mock_platform_test.go 的 mock 平台与 sip_test.go 的 testConfig。
package sip

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// reactConn 是把 SIP 请求映射为响应的一组脚本连接：Write 时按 handler 生成待读响应，
// 读尽后返回 readErr。用来精确驱动客户端在读 / 写 / 状态码错误下的分支。
type reactConn struct {
	mu       sync.Mutex
	pending  [][]byte
	handler  func(req *Message) [][]byte
	readErr  error
	writeErr error
	local    net.Addr
}

func (c *reactConn) Write(p []byte) (int, error) {
	if c.writeErr != nil {
		return 0, c.writeErr
	}
	if c.handler != nil {
		if req, err := ParseMessage(p); err == nil {
			c.mu.Lock()
			c.pending = append(c.pending, c.handler(req)...)
			c.mu.Unlock()
		}
	}
	return len(p), nil
}

func (c *reactConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	if len(c.pending) > 0 {
		b := c.pending[0]
		c.pending = c.pending[1:]
		c.mu.Unlock()
		return copy(p, b), nil
	}
	c.mu.Unlock()
	if c.readErr != nil {
		return 0, c.readErr
	}
	return 0, io.EOF
}

func (c *reactConn) Close() error { return nil }

func (c *reactConn) LocalAddr() net.Addr {
	if c.local != nil {
		return c.local
	}
	return &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 4000}
}

func (c *reactConn) RemoteAddr() net.Addr {
	return &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 5060}
}

func (c *reactConn) SetDeadline(time.Time) error      { return nil }
func (c *reactConn) SetReadDeadline(time.Time) error  { return nil }
func (c *reactConn) SetWriteDeadline(time.Time) error { return nil }

func connClient(conn net.Conn) *Client {
	return New(Config{
		PlatformID: "34020000002000000001",
		DeviceID:   "34020000001320000001",
		Timeout:    time.Second,
	}).WithConn(conn)
}

const digestChallenge = `Digest realm="3402000000", nonce="mock-nonce", algorithm=MD5, qop="auth"`

// ---- 纯函数 ----

func TestCoverMessageAll(t *testing.T) {
	m := &Message{Headers: []Header{{Name: "Via", Value: "a"}, {Name: "via", Value: "b"}, {Name: "Call-ID", Value: "c"}}}
	got := m.All("VIA")
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("All(VIA)=%v，期望 [a b]", got)
	}
	if m.Get("via") != "a" {
		t.Fatalf("Get(via)=%q，期望 a", m.Get("via"))
	}
	if len(m.All("absent")) != 0 {
		t.Fatal("不存在的头应返回空切片")
	}
}

func TestCoverParseMessageBranches(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"无头体分隔空行", "SIP/2.0 200 OK\r\nCall-ID: c", true},
		{"起始行缺失", "\r\n\r\nbody", true},
		{"状态行非法", "SIP/2.0 abc Bad\r\n\r\n", true},
		{"请求行非法", "REGISTER short\r\n\r\n", true},
		{"头里有空白行", "SIP/2.0 200 OK\r\n   \r\n\r\nbody", false},
		{"头行无冒号", "SIP/2.0 200 OK\r\nnocolon line\r\n\r\nbody", false},
		{"LF 分隔", "SIP/2.0 200 OK\nCall-ID: c\n\nbody", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := ParseMessage([]byte(c.raw))
			if c.wantErr {
				if err == nil {
					t.Fatalf("应报错，实际 %+v", m)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
		})
	}
	if m, err := ParseMessage([]byte("SIP/2.0 200 OK\nCall-ID: c\n\nbody")); err != nil || string(m.Body) != "body" {
		t.Fatalf("LF 消息解析异常: m=%+v err=%v", m, err)
	}
}

func TestCoverMatches(t *testing.T) {
	if matches(&Message{Headers: []Header{{Name: "Call-ID", Value: "x"}}}, "y", 1) {
		t.Fatal("Call-ID 不一致应不匹配")
	}
	if !matches(&Message{Headers: []Header{{Name: "Call-ID", Value: "x"}}}, "x", 1) {
		t.Fatal("缺 CSeq 应视为匹配")
	}
	if !matches(&Message{Headers: []Header{{Name: "Call-ID", Value: "x"}, {Name: "CSeq", Value: "abc X"}}}, "x", 1) {
		t.Fatal("CSeq 非数字应视为匹配")
	}
	if !matches(&Message{Headers: []Header{{Name: "Call-ID", Value: "x"}, {Name: "CSeq", Value: "2 X"}}}, "x", 2) {
		t.Fatal("CSeq 相同应匹配")
	}
	if matches(&Message{Headers: []Header{{Name: "Call-ID", Value: "x"}, {Name: "CSeq", Value: "3 X"}}}, "x", 2) {
		t.Fatal("CSeq 不同应不匹配")
	}
}

func TestCoverDeadlineFrom(t *testing.T) {
	d := time.Now().Add(time.Hour)
	ctx, cancel := context.WithDeadline(context.Background(), d)
	defer cancel()
	if got := deadlineFrom(ctx, 0); !got.Equal(d) {
		t.Fatalf("有 deadline 时应返回 ctx deadline，实际 %v", got)
	}
	start := time.Now()
	got := deadlineFrom(context.Background(), 0)
	if got.Before(start.Add(defaultTimeout-100*time.Millisecond)) || got.After(start.Add(defaultTimeout+time.Second)) {
		t.Fatalf("timeout<=0 应回退默认超时，实际 %v", got)
	}
}

func TestCoverDialUDP(t *testing.T) {
	if _, err := dialUDP("not-an-ip", 5060, 0); err == nil {
		t.Fatal("非法 IP 应报错")
	}
	if _, err := dialUDP("127.0.0.1", 99999, 0); err == nil {
		t.Fatal("非法端口应报错")
	}
	conn, err := dialUDP("127.0.0.1", 5060, 0)
	if err != nil {
		t.Fatalf("合法地址应连上: %v", err)
	}
	_ = conn.Close()
}

func TestCoverAuthBranches(t *testing.T) {
	if _, err := ParseChallenge(""); err == nil {
		t.Fatal("空挑战头应报错")
	}
	if _, err := ParseChallenge(`Digest realm="r"`); err == nil {
		t.Fatal("缺 nonce 应报错")
	}
	ch := &Challenge{Realm: "r", Nonce: "n", Opaque: "op"}
	if got := ch.Authorization("u", "p", "REGISTER", "sip:x"); !strings.Contains(got, `opaque="op"`) {
		t.Fatalf("应带 opaque，实际 %s", got)
	}
	if p := parseAuthParams("a=1, "); p["a"] != "1" {
		t.Fatalf("空段应停止解析，实际 %+v", p)
	}
	if p := parseAuthParams("noequals"); len(p) != 0 {
		t.Fatalf("无等号应停止解析，实际 %+v", p)
	}
	if p := parseAuthParams(`k="unterminated`); p["k"] != "unterminated" {
		t.Fatalf("未闭合引号应取剩余为值，实际 %+v", p)
	}
}

func TestCoverXMLBranches(t *testing.T) {
	if got := (&Response{Result: "OK"}).statusText(); got != "OK" {
		t.Fatalf("无 Online 时退回 Result，实际 %q", got)
	}
	if raw := string(EncodeDeviceInfoQuery("34020000001320000001", 9)); !strings.Contains(raw, "<CmdType>DeviceInfo</CmdType>") {
		t.Fatalf("设备信息查询编码异常: %s", raw)
	}
	if _, err := DecodeRecordInfo([]byte("garbage")); err == nil {
		t.Fatal("非法回放体应报错")
	}
	body, _ := xml.Marshal(Response{CmdType: "RecordInfo", RecordList: &RecordList{Num: 3}})
	res, err := DecodeRecordInfo(body)
	if err != nil || res.SumNum != 3 {
		t.Fatalf("顶层 SumNum 缺失应退回 Num=3，实际 res=%+v err=%v", res, err)
	}
	if got := marshalXML(make(chan int)); got != nil {
		t.Fatalf("不可编码类型应返回 nil，实际 %v", got)
	}
	if _, err := DecodeResponse([]byte("garbage")); err == nil {
		t.Fatal("非法响应体应报错")
	}
}

func TestCoverCatalogResultPure(t *testing.T) {
	if !(&CatalogResult{SumNum: 0}).complete() {
		t.Fatal("未上报 SumNum 应视为完整")
	}
	if (&CatalogResult{SumNum: 3, Items: make([]CatalogItem, 2)}).complete() {
		t.Fatal("未收全不应视为完整")
	}
	if got := (&CatalogResult{SumNum: 0, Items: []CatalogItem{{}, {}}}).Total(); got != 2 {
		t.Fatalf("SumNum 缺失时 Total 应退回条目数，实际 %d", got)
	}
}

func TestCoverCheckSN(t *testing.T) {
	if err := checkSN(nil, 5); err != nil {
		t.Fatalf("空体应放行: %v", err)
	}
	if err := checkSN([]byte("not-xml"), 5); err != nil {
		t.Fatalf("非标准体应放行: %v", err)
	}
	body, _ := xml.Marshal(Response{SN: 5})
	if err := checkSN(body, 5); err != nil {
		t.Fatalf("SN 一致应放行: %v", err)
	}
	body2, _ := xml.Marshal(Response{SN: 6})
	if err := checkSN(body2, 5); !errors.Is(err, ErrPlatform) {
		t.Fatalf("SN 不一致应报 ErrPlatform，实际 %v", err)
	}
}

// ---- 客户端连接 / 读写分支 ----

func TestCoverClientCloseNoConn(t *testing.T) {
	c := New(Config{})
	if err := c.Close(); err != nil {
		t.Fatalf("无连接关闭应返回 nil，实际 %v", err)
	}
	pipeClient, pipeServer := net.Pipe()
	_ = pipeServer.Close()
	c2 := connClient(pipeClient)
	if err := c2.Close(); err != nil {
		t.Fatalf("注入连接不应被关闭，实际 %v", err)
	}
	_ = pipeClient.Close()
}

func TestCoverClientLocalAddrNilIP(t *testing.T) {
	c := connClient(&reactConn{local: &net.UDPAddr{}})
	ip, _ := c.localAddr()
	if ip != "127.0.0.1" {
		t.Fatalf("空 IP 应回退 127.0.0.1，实际 %q", ip)
	}
}

func TestCoverClientDialErrorPaths(t *testing.T) {
	c := New(Config{PlatformID: "p", PlatformIP: "not-an-ip", DeviceID: "d"})
	ctx := context.Background()
	if err := c.Register(ctx); err == nil {
		t.Fatal("Register 应报连接错误")
	}
	if err := c.Keepalive(ctx); err == nil {
		t.Fatal("Keepalive 应报连接错误")
	}
	if _, err := c.Catalog(ctx); err == nil {
		t.Fatal("Catalog 应报连接错误")
	}
	if _, err := c.RecordInfo(ctx, "s", "e", "all"); err == nil {
		t.Fatal("RecordInfo 应报连接错误")
	}
	if _, err := c.DeviceStatus(ctx, "d"); err == nil {
		t.Fatal("DeviceStatus 应报连接错误")
	}
}

func TestCoverClientWriteError(t *testing.T) {
	c := connClient(&reactConn{writeErr: errors.New("boom")})
	if err := c.Register(context.Background()); err == nil {
		t.Fatal("写失败应报错")
	}
}

func TestCoverReadResponseErrors(t *testing.T) {
	// 读返回非超时错误、ctx 未取消：直接透传错误。
	c := connClient(&reactConn{readErr: errors.New("boom")})
	if err := c.Register(context.Background()); err == nil {
		t.Fatal("读失败应报错")
	}
	// 先收到一条非法报文（继续读）后读到错误。
	c2 := connClient(&reactConn{readErr: errors.New("boom"), pending: [][]byte{[]byte("garbage")}})
	if err := c2.Register(context.Background()); err == nil {
		t.Fatal("非法报文后仍应报错")
	}
	// ctx 已取消 + 非超时错误 → 归一为 ErrTimeout。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c3 := connClient(&reactConn{readErr: errors.New("boom")})
	if err := c3.Register(ctx); !errors.Is(err, ErrTimeout) {
		t.Fatalf("ctx 取消应归一为 ErrTimeout，实际 %v", err)
	}
}

// ---- 注册挑战分支 ----

func TestCoverRegisterProxyChallenge(t *testing.T) {
	conn := &reactConn{handler: func(req *Message) [][]byte {
		if req.Get("Authorization") != "" {
			return [][]byte{Reply(req, 200, "OK", nil).Bytes()}
		}
		return [][]byte{Reply(req, 401, "Unauthorized", nil, Header{Name: "Proxy-Authenticate", Value: digestChallenge}).Bytes()}
	}}
	if err := connClient(conn).Register(context.Background()); err != nil {
		t.Fatalf("Proxy 挑战应可完成注册: %v", err)
	}
}

func TestCoverRegisterChallengeFail(t *testing.T) {
	conn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 401, "Unauthorized", nil).Bytes()}
	}}
	if err := connClient(conn).Register(context.Background()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("挑战头缺失应 ErrUnauthorized，实际 %v", err)
	}
}

func TestCoverRegisterSecondExchangeError(t *testing.T) {
	conn := &reactConn{readErr: errors.New("boom"), handler: func(req *Message) [][]byte {
		if req.Get("Authorization") == "" {
			return [][]byte{Reply(req, 401, "Unauthorized", nil, Header{Name: "WWW-Authenticate", Value: digestChallenge}).Bytes()}
		}
		return nil
	}}
	if err := connClient(conn).Register(context.Background()); err == nil {
		t.Fatal("第二次交换失败应报错")
	}
}

func TestCoverRegisterSecondStatusError(t *testing.T) {
	conn := &reactConn{handler: func(req *Message) [][]byte {
		if req.Get("Authorization") == "" {
			return [][]byte{Reply(req, 401, "Unauthorized", nil, Header{Name: "WWW-Authenticate", Value: digestChallenge}).Bytes()}
		}
		return [][]byte{Reply(req, 500, "Server Error", nil).Bytes()}
	}}
	if err := connClient(conn).Register(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("认证后非预期状态应 ErrPlatform，实际 %v", err)
	}
}

func TestCoverRegisterFirstStatusError(t *testing.T) {
	conn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 500, "Server Error", nil).Bytes()}
	}}
	if err := connClient(conn).Register(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("首次非预期状态应 ErrPlatform，实际 %v", err)
	}
}

// ---- MESSAGE 状态归一 ----

func TestCoverMessageStatusErrors(t *testing.T) {
	c401 := connClient(&reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 401, "Unauthorized", nil).Bytes()}
	}})
	if err := c401.Keepalive(context.Background()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("401 应 ErrUnauthorized，实际 %v", err)
	}
	c500 := connClient(&reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 500, "Server Error", nil).Bytes()}
	}})
	if err := c500.Keepalive(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("500 应 ErrPlatform，实际 %v", err)
	}
}

// ---- 目录查询错误分支 ----

func TestCoverCatalogErrors(t *testing.T) {
	if _, err := connClient(&reactConn{writeErr: errors.New("boom")}).Catalog(context.Background()); err == nil {
		t.Fatal("写失败应报错")
	}
	readErrConn := &reactConn{readErr: errors.New("boom"), handler: func(*Message) [][]byte { return nil }}
	if _, err := connClient(readErrConn).Catalog(context.Background()); err == nil {
		t.Fatal("读失败应报错")
	}
	statusConn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 500, "Server Error", nil).Bytes()}
	}}
	if _, err := connClient(statusConn).Catalog(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("目录非 200 应 ErrPlatform，实际 %v", err)
	}
	emptyBodyConn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 200, "OK", nil).Bytes()}
	}}
	if _, err := connClient(emptyBodyConn).Catalog(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("空体解析失败应 ErrPlatform，实际 %v", err)
	}
}

func TestCoverCatalogNoSumNum(t *testing.T) {
	conn := &reactConn{handler: func(req *Message) [][]byte {
		body, _ := xml.Marshal(Response{CmdType: "Catalog", DeviceList: &DeviceList{Num: 1, Item: []CatalogItem{{DeviceID: "d1", Status: "ON"}}}})
		return [][]byte{Reply(req, 200, "OK", body).Bytes()}
	}}
	res, err := connClient(conn).Catalog(context.Background())
	if err != nil {
		t.Fatalf("未上报 SumNum 应一次收完: %v", err)
	}
	if len(res.Items) != 1 || res.Total() != 1 {
		t.Fatalf("结果异常: %+v", res)
	}
}

// ---- 回放记录查询分支 ----

func TestCoverRecordInfoBranches(t *testing.T) {
	// 空 recordType 归一为 all。
	okConn := &reactConn{handler: func(req *Message) [][]byte {
		body, _ := xml.Marshal(Response{CmdType: "RecordInfo", RecordList: &RecordList{Num: 1, Item: []RecordItem{{DeviceID: "d1"}}}})
		return [][]byte{Reply(req, 200, "OK", body).Bytes()}
	}}
	if _, err := connClient(okConn).RecordInfo(context.Background(), "s", "e", ""); err != nil {
		t.Fatalf("空类型应归一 all 并成功: %v", err)
	}
	// SN 不匹配。
	badSNConn := &reactConn{handler: func(req *Message) [][]byte {
		body, _ := xml.Marshal(Response{CmdType: "RecordInfo", SN: 999})
		return [][]byte{Reply(req, 200, "OK", body).Bytes()}
	}}
	if _, err := connClient(badSNConn).RecordInfo(context.Background(), "s", "e", "all"); !errors.Is(err, ErrPlatform) {
		t.Fatalf("SN 不匹配应 ErrPlatform，实际 %v", err)
	}
	// 空体解析失败。
	emptyConn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 200, "OK", nil).Bytes()}
	}}
	if _, err := connClient(emptyConn).RecordInfo(context.Background(), "s", "e", "all"); !errors.Is(err, ErrPlatform) {
		t.Fatalf("空体应 ErrPlatform，实际 %v", err)
	}
}

// ---- 设备状态查询分支 ----

func TestCoverDeviceStatusBranches(t *testing.T) {
	statusConn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 500, "Server Error", nil).Bytes()}
	}}
	if _, err := connClient(statusConn).DeviceStatus(context.Background(), "d"); !errors.Is(err, ErrPlatform) {
		t.Fatalf("500 应 ErrPlatform，实际 %v", err)
	}
	badSNConn := &reactConn{handler: func(req *Message) [][]byte {
		body, _ := xml.Marshal(Response{CmdType: "DeviceStatus", SN: 999})
		return [][]byte{Reply(req, 200, "OK", body).Bytes()}
	}}
	if _, err := connClient(badSNConn).DeviceStatus(context.Background(), "d"); !errors.Is(err, ErrPlatform) {
		t.Fatalf("SN 不匹配应 ErrPlatform，实际 %v", err)
	}
	emptyConn := &reactConn{handler: func(req *Message) [][]byte {
		return [][]byte{Reply(req, 200, "OK", nil).Bytes()}
	}}
	if _, err := connClient(emptyConn).DeviceStatus(context.Background(), "d"); !errors.Is(err, ErrPlatform) {
		t.Fatalf("空体应 ErrPlatform，实际 %v", err)
	}
}
