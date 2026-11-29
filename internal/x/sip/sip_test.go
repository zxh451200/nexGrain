package sip

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// testConfig 基于 mock 平台地址构造一份测试配置。
func testConfig(addr *net.UDPAddr) Config {
	return Config{
		PlatformID:     "34020000002000000001",
		PlatformIP:     addr.IP.String(),
		PlatformPort:   addr.Port,
		DeviceID:       "34020000001320000001",
		DeviceUser:     "34020000001320000001",
		DevicePassword: "12345678",
		Expires:        time.Hour,
		// 10s 而非 2s：仅测试用；UDP 回环在 Windows 偶发多秒级调度 / 杀软扫描停顿，
		// 过短的读超时会令请求/响应偶发 ErrTimeout（生产默认超时见 defaultTimeout，不受此影响）。
		Timeout: 10 * time.Second,
	}
}

// TestBuildAndParseRequest 验证请求构造 / 解析的关键头与起始行。
func TestBuildAndParseRequest(t *testing.T) {
	c := New(Config{PlatformID: "34020000002000000001", DeviceID: "34020000001320000001"})
	raw := c.buildRegister(1, "call-1", "").Bytes()
	m, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !m.IsRequest || m.Method != "REGISTER" {
		t.Fatalf("应为 REGISTER 请求，得到 %+v", m)
	}
	if m.URI != "sip:34020000002000000001@34020000002000000001" {
		t.Fatalf("URI=%q", m.URI)
	}
	if m.Get("Call-ID") != "call-1" || m.Get("CSeq") != "1 REGISTER" {
		t.Fatalf("Call-ID/CSeq 不符：%q / %q", m.Get("Call-ID"), m.Get("CSeq"))
	}
	if via := m.Get("Via"); !strings.HasPrefix(via, "SIP/2.0/UDP") || !strings.Contains(via, "branch=z9hG4bK") {
		t.Fatalf("Via 分支参数不符：%q", via)
	}
	if m.Get("From") == "" || m.Get("To") == "" || m.Get("Contact") == "" || m.Get("Expires") != "3600" {
		t.Fatalf("关键头缺失：%+v", m.Headers)
	}
	if m.Get("Content-Length") != "0" {
		t.Fatalf("Content-Length=%q", m.Get("Content-Length"))
	}
}

func TestParseResponse(t *testing.T) {
	raw := "SIP/2.0 401 Unauthorized\r\nCall-ID: c1\r\nCSeq: 1 REGISTER\r\nWWW-Authenticate: Digest realm=\"r\", nonce=\"n\"\r\nContent-Length: 0\r\n\r\n"
	m, err := ParseMessage([]byte(raw))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if m.IsRequest || m.StatusCode != 401 || m.Reason != "Unauthorized" {
		t.Fatalf("状态行解析不符：%+v", m)
	}
	if m.Get("WWW-Authenticate") == "" {
		t.Fatal("缺少 WWW-Authenticate")
	}
}

func TestParseChallenge(t *testing.T) {
	c, err := ParseChallenge(`Digest realm="3402000000", nonce="abc", qop="auth", algorithm=MD5`)
	if err != nil {
		t.Fatalf("解析挑战失败: %v", err)
	}
	if c.Realm != "3402000000" || c.Nonce != "abc" || c.Qop != "auth" || c.Algorithm != "MD5" {
		t.Fatalf("挑战字段不符：%+v", c)
	}
	if _, err := ParseChallenge("Basic realm=x"); err == nil {
		t.Fatal("非 Digest 方案应报错")
	}
}

// TestAuthorizationDigest 用固定向量校验 Digest 计算结果（legacy，无 qop）。
func TestAuthorizationDigest(t *testing.T) {
	ch := &Challenge{Realm: "3402000000", Nonce: "abc123"}
	uri := "sip:34020000002000000001@34020000002000000001"
	got := ch.Authorization("alice", "secret", "REGISTER", uri)
	ha1 := md5hex("alice:3402000000:secret")
	ha2 := md5hex("REGISTER:" + uri)
	want := md5hex(ha1 + ":abc123:" + ha2)
	if !strings.Contains(got, `response="`+want+`"`) {
		t.Fatalf("Digest 响应值不符：%s", got)
	}
	if !strings.Contains(got, `username="alice"`) || !strings.Contains(got, `uri="`+uri+`"`) {
		t.Fatalf("Authorization 缺少字段：%s", got)
	}
}

// TestRegisterWithChallenge 覆盖「401 挑战 → 校验 Authorization → 200」全链路。
func TestRegisterWithChallenge(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	if err := c.Register(context.Background()); err != nil {
		t.Fatalf("认证挑战后注册应成功: %v", err)
	}
	p.mu.Lock()
	ok := p.authOK
	p.mu.Unlock()
	if ok == 0 {
		t.Fatal("平台未收到通过校验的带 Authorization 注册")
	}
}

// TestRegisterBadPassword 覆盖非法密码：挑战后仍回 401 → ErrUnauthorized。
func TestRegisterBadPassword(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "correct")
	cfg := testConfig(p.addr)
	cfg.DevicePassword = "wrong"
	c := New(cfg)
	defer func() { _ = c.Close() }()
	if err := c.Register(context.Background()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("非法密码应返回 ErrUnauthorized，得到 %v", err)
	}
}

// TestKeepaliveSN 覆盖心跳成功且请求 SN 被平台记录（SN 匹配）。
func TestKeepaliveSN(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	if err := c.Keepalive(context.Background()); err != nil {
		t.Fatalf("心跳应成功: %v", err)
	}
	if !p.sawCmd("Keepalive") {
		t.Fatal("平台未收到 Keepalive")
	}
	if !p.sawSN(1) {
		t.Fatal("平台未记录到 SN=1")
	}
}

// TestCatalog 覆盖目录解析：通道总数 = SumNum，在线数 = Status==ON 计数。
func TestCatalog(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	res, err := c.Catalog(context.Background())
	if err != nil {
		t.Fatalf("目录查询应成功: %v", err)
	}
	if res.Total() != 3 {
		t.Fatalf("通道总数=%d，期望 3", res.Total())
	}
	if res.Online() != 2 {
		t.Fatalf("在线数=%d，期望 2", res.Online())
	}
	if len(res.Items) != 3 || res.Items[0].Name != "粮仓1号-通道1" || res.Items[0].Manufacturer != "Hikvision" {
		t.Fatalf("条目解析不符：%+v", res.Items)
	}
}

// TestCatalogSNMismatch 覆盖 SN 不匹配：应返回 ErrPlatform。
func TestCatalogSNMismatch(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	p.wrongSN = true
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	if _, err := c.Catalog(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("SN 不匹配应返回 ErrPlatform，得到 %v", err)
	}
}

// TestDeviceStatus 覆盖设备状态查询返回值（优先 Online）。
func TestDeviceStatus(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	status, err := c.DeviceStatus(context.Background(), "34020000001310000001")
	if err != nil {
		t.Fatalf("状态查询应成功: %v", err)
	}
	if status != "ONLINE" {
		t.Fatalf("状态=%q，期望 ONLINE", status)
	}
}

// TestRegisterTimeout 覆盖平台不可达（只收不回）时的读取超时。
func TestRegisterTimeout(t *testing.T) {
	addr := startBlackHole(t)
	cfg := testConfig(addr)
	cfg.Timeout = 300 * time.Millisecond
	c := New(cfg)
	defer func() { _ = c.Close() }()
	if err := c.Register(context.Background()); !errors.Is(err, ErrTimeout) {
		t.Fatalf("应返回 ErrTimeout，得到 %v", err)
	}
}

// TestInjectConn 覆盖「注入 net.Conn」的传输接缝（不经过真实 UDP dial）。
func TestInjectConn(t *testing.T) {
	clientSide, serverSide := net.Pipe()
	defer func() { _ = clientSide.Close() }()
	defer func() { _ = serverSide.Close() }()
	go func() {
		buf := make([]byte, 4096)
		n, err := serverSide.Read(buf)
		if err != nil {
			return
		}
		req, perr := ParseMessage(buf[:n])
		if perr != nil {
			return
		}
		_, _ = serverSide.Write(Reply(req, 200, "OK", nil).Bytes())
	}()
	c := New(Config{PlatformID: "34020000002000000001", PlatformIP: "127.0.0.1", PlatformPort: 5060, DeviceID: "34020000001320000001", Timeout: time.Second}).WithConn(clientSide)
	if err := c.Register(context.Background()); err != nil {
		t.Fatalf("注入连接注册应成功: %v", err)
	}
}

// TestEncodeRecordInfoQuery 校验回放查询报文含 CmdType=RecordInfo、SN、DeviceID 与时间窗 / 类型。
func TestEncodeRecordInfoQuery(t *testing.T) {
	raw := string(EncodeRecordInfoQuery("34020000001320000001", 7, "2026-10-19T00:00:00", "2026-10-20T00:00:00", "all"))
	for _, want := range []string{
		"<CmdType>RecordInfo</CmdType>",
		"<SN>7</SN>",
		"<DeviceID>34020000001320000001</DeviceID>",
		"<StartTime>2026-10-19T00:00:00</StartTime>",
		"<EndTime>2026-10-20T00:00:00</EndTime>",
		"<Type>all</Type>",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("回放查询编码缺少 %q：%s", want, raw)
		}
	}
}

// TestCatalogMultiFragment 目录分片聚合：平台分 2 次回，累计到 SumNum 且 Item 顺序正确。
func TestCatalogMultiFragment(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	p.catalogFragments = [][]CatalogItem{
		{
			{DeviceID: "34020000001310000001", Name: "通道1", Manufacturer: "Hikvision", Status: "ON"},
			{DeviceID: "34020000001310000002", Name: "通道2", Manufacturer: "Hikvision", Status: "OFF"},
		},
		{
			{DeviceID: "34020000001310000003", Name: "通道3", Manufacturer: "Dahua", Status: "ON"},
		},
	}
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	res, err := c.Catalog(context.Background())
	if err != nil {
		t.Fatalf("分片聚合应成功: %v", err)
	}
	if res.SumNum != 3 || res.Total() != 3 || len(res.Items) != 3 {
		t.Fatalf("聚合结果 sumNum=%d total=%d len=%d，期望 3/3/3", res.SumNum, res.Total(), len(res.Items))
	}
	if res.Items[0].DeviceID != "34020000001310000001" || res.Items[1].DeviceID != "34020000001310000002" || res.Items[2].DeviceID != "34020000001310000003" {
		t.Fatalf("分片顺序不符：%+v", res.Items)
	}
	if res.Online() != 2 {
		t.Fatalf("在线数=%d，期望 2", res.Online())
	}
}

// TestCatalogFragmentSNMismatch 分片响应 SN 不匹配 → ErrPlatform。
func TestCatalogFragmentSNMismatch(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	p.wrongSN = true
	p.catalogFragments = [][]CatalogItem{
		{{DeviceID: "34020000001310000001", Status: "ON"}},
		{{DeviceID: "34020000001310000002", Status: "ON"}},
	}
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	if _, err := c.Catalog(context.Background()); !errors.Is(err, ErrPlatform) {
		t.Fatalf("分片 SN 不匹配应返回 ErrPlatform，得到 %v", err)
	}
}

// TestRecordInfo 解析平台回的 RecordList：2 条 Item、字段正确。
func TestRecordInfo(t *testing.T) {
	p := newMockPlatform(t, "34020000001320000001", "12345678")
	p.recordSum = 2
	p.recordItems = []RecordItem{
		{DeviceID: "34020000001310000001", Name: "回放1", FilePath: "/rec/1.mp4", StartTime: "2026-10-19T08:00:00", EndTime: "2026-10-19T09:00:00", Type: "time", FileSize: "1024"},
		{DeviceID: "34020000001310000001", Name: "回放2", FilePath: "/rec/2.mp4", StartTime: "2026-10-19T09:00:00", EndTime: "2026-10-19T10:00:00", Type: "time", FileSize: "2048"},
	}
	c := New(testConfig(p.addr))
	defer func() { _ = c.Close() }()
	res, err := c.RecordInfo(context.Background(), "2026-10-19T00:00:00", "2026-10-19T23:59:59", "all")
	if err != nil {
		t.Fatalf("回放查询应成功: %v", err)
	}
	if res.SumNum != 2 || len(res.Items) != 2 {
		t.Fatalf("回放结果 sumNum=%d len=%d，期望 2/2", res.SumNum, len(res.Items))
	}
	if res.Items[0].DeviceID != "34020000001310000001" || res.Items[0].FilePath != "/rec/1.mp4" || res.Items[0].StartTime != "2026-10-19T08:00:00" {
		t.Fatalf("第 1 条不符：%+v", res.Items[0])
	}
	if res.Items[1].EndTime != "2026-10-19T10:00:00" || res.Items[1].FileSize != "2048" {
		t.Fatalf("第 2 条不符：%+v", res.Items[1])
	}
	if !p.sawCmd("RecordInfo") {
		t.Fatal("平台未收到 RecordInfo")
	}
}

// TestRecordInfoTimeout 平台只收不回 → ErrTimeout。
func TestRecordInfoTimeout(t *testing.T) {
	addr := startBlackHole(t)
	cfg := testConfig(addr)
	cfg.Timeout = 300 * time.Millisecond
	c := New(cfg)
	defer func() { _ = c.Close() }()
	if _, err := c.RecordInfo(context.Background(), "2026-10-19T00:00:00", "2026-10-19T23:59:59", "all"); !errors.Is(err, ErrTimeout) {
		t.Fatalf("应返回 ErrTimeout，得到 %v", err)
	}
}
