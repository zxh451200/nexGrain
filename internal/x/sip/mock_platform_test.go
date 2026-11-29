package sip

import (
	"encoding/xml"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
)

// mockPlatform 是进程内 UDP 的 mock 28181 平台：REGISTER 先回 401 挑战、校验 Digest 后回 200；
// MESSAGE 按 CmdType 回目录 / 状态 / 心跳响应。仅测试用，不依赖外网。
type mockPlatform struct {
	t        *testing.T
	conn     *net.UDPConn
	addr     *net.UDPAddr
	realm    string
	nonce    string
	user     string
	password string
	catalog  []CatalogItem

	// catalogFragments 非空时按分片依次回目录（每片带自己的 Num 与统一的 SumNum），用于分片聚合测试。
	catalogFragments [][]CatalogItem
	// recordItems / recordSum 是 RecordInfo 查询回的记录列表与总数。
	recordItems []RecordItem
	recordSum   int

	wrongSN bool

	mu     sync.Mutex
	authOK int
	gotSN  map[int]bool
	cmds   map[string]int
}

// newMockPlatform 起一个绑定 127.0.0.1:0（随机端口）的 mock 平台。
func newMockPlatform(t *testing.T, user, password string) *mockPlatform {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("mock 平台监听失败: %v", err)
	}
	m := &mockPlatform{
		t:        t,
		conn:     conn,
		addr:     conn.LocalAddr().(*net.UDPAddr),
		realm:    "3402000000",
		nonce:    "mock-nonce",
		user:     user,
		password: password,
		gotSN:    map[int]bool{},
		cmds:     map[string]int{},
		catalog: []CatalogItem{
			{DeviceID: "34020000001310000001", Name: "粮仓1号-通道1", Manufacturer: "Hikvision", Model: "DS-2CD", Owner: "直属库", Status: "ON"},
			{DeviceID: "34020000001310000002", Name: "粮仓1号-通道2", Manufacturer: "Hikvision", Status: "ON"},
			{DeviceID: "34020000001310000003", Name: "粮仓2号-通道1", Manufacturer: "Dahua", Status: "OFF"},
		},
	}
	go m.serve()
	t.Cleanup(func() { _ = conn.Close() })
	return m
}

func (m *mockPlatform) serve() {
	buf := make([]byte, 64*1024)
	for {
		n, from, err := m.conn.ReadFromUDP(buf)
		if err != nil {
			return // 连接已关闭
		}
		msg, perr := ParseMessage(buf[:n])
		if perr != nil {
			continue
		}
		for _, reply := range m.handle(msg) {
			if reply != nil {
				_, _ = m.conn.WriteToUDP(reply.Bytes(), from)
			}
		}
	}
}

// handle 返回本次请求的所有响应（目录分片时为多条），供 serve 依次写回。
func (m *mockPlatform) handle(req *Message) []*Message {
	switch req.Method {
	case "REGISTER":
		auth := req.Get("Authorization")
		if auth == "" {
			return []*Message{Reply(req, 401, "Unauthorized", nil, Header{Name: "WWW-Authenticate", Value: m.wwwAuthenticate()})}
		}
		if m.verifyDigest(req, auth) {
			m.mu.Lock()
			m.authOK++
			m.mu.Unlock()
			return []*Message{Reply(req, 200, "OK", nil)}
		}
		return []*Message{Reply(req, 401, "Unauthorized", nil, Header{Name: "WWW-Authenticate", Value: m.wwwAuthenticate()})}
	case "MESSAGE":
		cmd, sn := decodeQuery(req.Body)
		m.mu.Lock()
		m.cmds[cmd]++
		if sn > 0 {
			m.gotSN[sn] = true
		}
		m.mu.Unlock()
		switch cmd {
		case "Catalog":
			return m.catalogReplies(req, sn)
		case "RecordInfo":
			return []*Message{Reply(req, 200, "OK", m.recordInfoBody(sn))}
		case "DeviceStatus":
			return []*Message{Reply(req, 200, "OK", m.statusBody(sn))}
		case "Keepalive":
			return []*Message{Reply(req, 200, "OK", m.keepaliveBody(sn))}
		default:
			return []*Message{Reply(req, 200, "OK", nil)}
		}
	default:
		return []*Message{Reply(req, 200, "OK", nil)}
	}
}

func (m *mockPlatform) wwwAuthenticate() string {
	return fmt.Sprintf(`Digest realm="%s", nonce="%s", algorithm=MD5, qop="auth"`, m.realm, m.nonce)
}

// verifyDigest 复算 Digest 响应值并与客户端上报比对，同时校验 nonce。
func (m *mockPlatform) verifyDigest(req *Message, header string) bool {
	p := parseAuthParams(strings.TrimPrefix(header, "Digest "))
	if p["response"] == "" || p["nonce"] != m.nonce {
		return false
	}
	ha1 := md5hex(p["username"] + ":" + p["realm"] + ":" + m.password)
	ha2 := md5hex(req.Method + ":" + p["uri"])
	qop := strings.ToLower(p["qop"])
	var want string
	if qop == "auth" {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + p["nc"] + ":" + p["cnonce"] + ":" + qop + ":" + ha2)
	} else {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + ha2)
	}
	return want == p["response"]
}

func (m *mockPlatform) snFor(sn int) int {
	if m.wrongSN {
		return sn + 1000
	}
	return sn
}

func (m *mockPlatform) catalogBody(sn int) []byte {
	list := &DeviceList{Num: len(m.catalog), Item: m.catalog}
	b, _ := xml.Marshal(Response{
		CmdType:    "Catalog",
		SN:         m.snFor(sn),
		DeviceID:   m.user,
		SumNum:     len(m.catalog),
		DeviceList: list,
	})
	return b
}

// catalogReplies 构造目录响应：默认单响应；设置分片时按分片依次回，每片带统一的 SumNum。
func (m *mockPlatform) catalogReplies(req *Message, sn int) []*Message {
	if len(m.catalogFragments) == 0 {
		return []*Message{Reply(req, 200, "OK", m.catalogBody(sn))}
	}
	sum := 0
	for _, f := range m.catalogFragments {
		sum += len(f)
	}
	replies := make([]*Message, 0, len(m.catalogFragments))
	for _, f := range m.catalogFragments {
		b, _ := xml.Marshal(Response{
			CmdType:    "Catalog",
			SN:         m.snFor(sn),
			DeviceID:   m.user,
			SumNum:     sum,
			DeviceList: &DeviceList{Num: len(f), Item: f},
		})
		replies = append(replies, Reply(req, 200, "OK", b))
	}
	return replies
}

// recordInfoBody 构造 RecordInfo 响应：顶层 SumNum + RecordList/Item。
func (m *mockPlatform) recordInfoBody(sn int) []byte {
	b, _ := xml.Marshal(Response{
		CmdType:    "RecordInfo",
		SN:         m.snFor(sn),
		DeviceID:   m.user,
		SumNum:     m.recordSum,
		RecordList: &RecordList{Num: len(m.recordItems), Item: m.recordItems},
	})
	return b
}

func (m *mockPlatform) statusBody(sn int) []byte {
	b, _ := xml.Marshal(Response{CmdType: "DeviceStatus", SN: m.snFor(sn), DeviceID: m.user, Result: "OK", Online: "ONLINE"})
	return b
}

func (m *mockPlatform) keepaliveBody(sn int) []byte {
	b, _ := xml.Marshal(Response{CmdType: "Keepalive", SN: m.snFor(sn), DeviceID: m.user, Result: "OK"})
	return b
}

func (m *mockPlatform) sawCmd(cmd string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cmds[cmd] > 0
}

func (m *mockPlatform) sawSN(sn int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gotSN[sn]
}

// decodeQuery 解析 MESSAGE 体里的 CmdType / SN（DeviceID 由调用方按需读取）。
func decodeQuery(body []byte) (cmd string, sn int) {
	var q struct {
		CmdType string `xml:"CmdType"`
		SN      int    `xml:"SN"`
	}
	if xml.Unmarshal(stripDecl(body), &q) != nil {
		return "", 0
	}
	return q.CmdType, q.SN
}

// startBlackHole 起一个只收不回的 UDP 服务，用于验证读取超时（ErrTimeout）。
func startBlackHole(t *testing.T) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("黑洞服务监听失败: %v", err)
	}
	go func() {
		buf := make([]byte, 2048)
		for {
			if _, _, err := conn.ReadFromUDP(buf); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return conn.LocalAddr().(*net.UDPAddr)
}
