package videolink

import (
	"context"
	"encoding/xml"
	"errors"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"nextgrain--git/internal/x/sip"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 videolink 里真正触网的分支：进程内 UDP mock 28181 平台驱动 probePlatform /
// recordInfoPlatform / Probe / RecordInfo 的注册、心跳、目录、回放成功与失败路径。
// 复用 videolink_test.go 的 mockDB 与 cover 断言风格。

// ---- 进程内 UDP mock 平台 ----

type vlMockMode int

const (
	vlMockOK vlMockMode = iota
	vlMockRegisterDenied
	vlMockKeepaliveFail
	vlMockCatalogFail
	vlMockRecordFail
)

type vlMockPlatform struct {
	conn    *net.UDPConn
	port    int
	mode    vlMockMode
	user    string
	catalog []sip.CatalogItem
	records []sip.RecordItem
}

func vlAllOnCatalog() []sip.CatalogItem {
	return []sip.CatalogItem{
		{DeviceID: "34020000001310000001", Name: "通道1", Status: "ON"},
		{DeviceID: "34020000001310000002", Name: "通道2", Status: "ON"},
		{DeviceID: "34020000001310000003", Name: "通道3", Status: "ON"},
	}
}

func vlMixedCatalog() []sip.CatalogItem {
	return []sip.CatalogItem{
		{DeviceID: "34020000001310000001", Name: "通道1", Status: "ON"},
		{DeviceID: "34020000001310000002", Name: "通道2", Status: "OFF"},
		{DeviceID: "34020000001310000003", Name: "通道3", Status: "OFF"},
	}
}

func vlRecords() []sip.RecordItem {
	return []sip.RecordItem{
		{DeviceID: "34020000001310000001", Name: "回放1", FilePath: "/rec/1.mp4",
			StartTime: "2026-10-19T08:00:00", EndTime: "2026-10-19T09:00:00", Type: "time", FileSize: "1024"},
	}
}

// newVLMockPlatform 起一个绑定 127.0.0.1:0（随机端口）的 mock 平台。
func newVLMockPlatform(t *testing.T, mode vlMockMode, catalog []sip.CatalogItem, records []sip.RecordItem) *vlMockPlatform {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("mock 平台监听失败: %v", err)
	}
	m := &vlMockPlatform{
		conn:    conn,
		port:    conn.LocalAddr().(*net.UDPAddr).Port,
		mode:    mode,
		user:    "34020000001320000001",
		catalog: catalog,
		records: records,
	}
	go m.serve()
	t.Cleanup(func() { _ = conn.Close() })
	return m
}

func (m *vlMockPlatform) serve() {
	buf := make([]byte, 64*1024)
	for {
		n, from, err := m.conn.ReadFromUDP(buf)
		if err != nil {
			return // 连接已关闭
		}
		req, perr := sip.ParseMessage(buf[:n])
		if perr != nil {
			continue
		}
		for _, reply := range m.handle(req) {
			if reply != nil {
				_, _ = m.conn.WriteToUDP(reply.Bytes(), from)
			}
		}
	}
}

// handle 按请求生成响应：REGISTER 先 401 挑战（带 Authorization 直接 200），MESSAGE 按 CmdType 回体。
func (m *vlMockPlatform) handle(req *sip.Message) []*sip.Message {
	switch req.Method {
	case "REGISTER":
		if m.mode == vlMockRegisterDenied {
			return []*sip.Message{sip.Reply(req, 403, "Forbidden", nil)}
		}
		if req.Get("Authorization") == "" {
			chal := sip.Header{Name: "WWW-Authenticate", Value: `Digest realm="3402000000", nonce="mock-nonce", algorithm=MD5, qop="auth"`}
			return []*sip.Message{sip.Reply(req, 401, "Unauthorized", nil, chal)}
		}
		return []*sip.Message{sip.Reply(req, 200, "OK", nil)}
	case "MESSAGE":
		cmd, sn := vlDecodeQuery(req.Body)
		switch cmd {
		case "Keepalive":
			if m.mode == vlMockKeepaliveFail {
				return []*sip.Message{sip.Reply(req, 500, "Server Error", nil)}
			}
			return []*sip.Message{sip.Reply(req, 200, "OK", nil)}
		case "Catalog":
			if m.mode == vlMockCatalogFail {
				return []*sip.Message{sip.Reply(req, 500, "Server Error", nil)}
			}
			body, _ := xml.Marshal(sip.Response{
				CmdType: "Catalog", SN: sn, DeviceID: m.user, SumNum: len(m.catalog),
				DeviceList: &sip.DeviceList{Num: len(m.catalog), Item: m.catalog},
			})
			return []*sip.Message{sip.Reply(req, 200, "OK", body)}
		case "RecordInfo":
			if m.mode == vlMockRecordFail {
				return []*sip.Message{sip.Reply(req, 500, "Server Error", nil)}
			}
			body, _ := xml.Marshal(sip.Response{
				CmdType: "RecordInfo", SN: sn, DeviceID: m.user, SumNum: len(m.records),
				RecordList: &sip.RecordList{Num: len(m.records), Item: m.records},
			})
			return []*sip.Message{sip.Reply(req, 200, "OK", body)}
		}
		return []*sip.Message{sip.Reply(req, 200, "OK", nil)}
	}
	return nil
}

// vlDecodeQuery 解析 MESSAGE 体里的 CmdType / SN（与 sip 包 decodeQuery 同口径）。
func vlDecodeQuery(body []byte) (string, int) {
	var q struct {
		CmdType string `xml:"CmdType"`
		SN      int    `xml:"SN"`
	}
	if xml.Unmarshal(body, &q) != nil {
		return "", 0
	}
	return q.CmdType, q.SN
}

// vlConnRows 构造一条带上信令接入配置的 videolink 查询结果（供 Probe / RecordInfo 读取配置）。
func vlConnRows(id idgen.ID, ip string, port int, deviceID, deviceUser, password string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{
		"id", "created_at", "updated_at", "tenant_id",
		"platform", "channel_no", "online_rate", "status",
		"platform_ip", "platform_port", "platform_id", "device_id", "device_user", "device_password",
		"channel_total", "channel_online", "last_probe_at", "last_probe_message",
	}).AddRow(int64(id), now, now, int64(1), "海康", "CH-01", 0.0, "normal",
		ip, port, "34020000002000000001", deviceID, deviceUser, password, 0, 0, nil, "")
}

func vlConnRecord(mode vlMockMode, catalog []sip.CatalogItem, records []sip.RecordItem) *Videolink {
	return &Videolink{
		PlatformIP:   "127.0.0.1",
		PlatformPort: 0, // 由调用方覆盖为 mock 端口
		PlatformID:   "34020000002000000001",
		DeviceID:     "34020000001320000001",
		DeviceUser:   "34020000001320000001",
	}
}

// ---- probePlatform 全分支 ----

func TestProbePlatformMockBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("成功", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockOK, vlAllOnCatalog(), nil)
		m := vlConnRecord(vlMockOK, nil, nil)
		m.PlatformPort = mp.port
		total, online, err := probePlatform(ctx, m)
		if err != nil {
			t.Fatalf("probePlatform 出错: %v", err)
		}
		if total != 3 || online != 3 {
			t.Fatalf("total=%d online=%d，期望 3/3", total, online)
		}
	})

	t.Run("注册被拒", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockRegisterDenied, vlAllOnCatalog(), nil)
		m := vlConnRecord(vlMockRegisterDenied, nil, nil)
		m.PlatformPort = mp.port
		if _, _, err := probePlatform(ctx, m); err == nil || !strings.Contains(err.Error(), "注册失败") {
			t.Fatalf("期望注册失败，实际 %v", err)
		}
	})

	t.Run("心跳失败", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockKeepaliveFail, vlAllOnCatalog(), nil)
		m := vlConnRecord(vlMockKeepaliveFail, nil, nil)
		m.PlatformPort = mp.port
		if _, _, err := probePlatform(ctx, m); err == nil || !strings.Contains(err.Error(), "心跳失败") {
			t.Fatalf("期望心跳失败，实际 %v", err)
		}
	})

	t.Run("目录失败", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockCatalogFail, vlAllOnCatalog(), nil)
		m := vlConnRecord(vlMockCatalogFail, nil, nil)
		m.PlatformPort = mp.port
		if _, _, err := probePlatform(ctx, m); err == nil || !strings.Contains(err.Error(), "目录查询失败") {
			t.Fatalf("期望目录查询失败，实际 %v", err)
		}
	})
}

// ---- Probe 成功（正常 / 异常）与写回失败 ----

func TestProbeServiceMockBranches(t *testing.T) {
	t.Run("正常", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockOK, vlAllOnCatalog(), nil)
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(vlConnRows(7, "127.0.0.1", mp.port, "34020000001320000001", "34020000001320000001", "pw"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		v, err := NewService(db).Probe(context.Background(), idgen.ID(7))
		if err != nil {
			t.Fatalf("Probe 出错: %v", err)
		}
		if v == nil || v.Status != "normal" || v.ChannelTotal != 3 || v.ChannelOnline != 3 || v.OnlineRate != 100 {
			t.Fatalf("探测结果不符: %+v", v)
		}
		if !strings.Contains(v.LastProbeMessage, "探测成功") {
			t.Fatalf("探测消息不符: %q", v.LastProbeMessage)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("异常", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockOK, vlMixedCatalog(), nil)
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(vlConnRows(7, "127.0.0.1", mp.port, "34020000001320000001", "34020000001320000001", "pw"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		v, err := NewService(db).Probe(context.Background(), idgen.ID(7))
		if err != nil {
			t.Fatalf("Probe 出错: %v", err)
		}
		if v == nil || v.Status != "abnormal" || v.ChannelOnline != 1 {
			t.Fatalf("探测结果不符: %+v", v)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("写回失败", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockOK, vlAllOnCatalog(), nil)
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(vlConnRows(7, "127.0.0.1", mp.port, "34020000001320000001", "34020000001320000001", "pw"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnError(errors.New("boom"))
		mock.ExpectRollback()

		if _, err := NewService(db).Probe(context.Background(), idgen.ID(7)); err == nil {
			t.Fatal("写回失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// ---- recordInfoPlatform 全分支 ----

func TestRecordInfoPlatformMockBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("成功", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockOK, nil, vlRecords())
		m := vlConnRecord(vlMockOK, nil, nil)
		m.PlatformPort = mp.port
		res, err := recordInfoPlatform(ctx, m, RecordInfoRequest{})
		if err != nil {
			t.Fatalf("recordInfoPlatform 出错: %v", err)
		}
		if res == nil || res.SumNum != 1 || len(res.Items) != 1 {
			t.Fatalf("回放结果不符: %+v", res)
		}
	})

	t.Run("注册被拒", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockRegisterDenied, nil, vlRecords())
		m := vlConnRecord(vlMockRegisterDenied, nil, nil)
		m.PlatformPort = mp.port
		if _, err := recordInfoPlatform(ctx, m, RecordInfoRequest{}); err == nil || !strings.Contains(err.Error(), "注册失败") {
			t.Fatalf("期望注册失败，实际 %v", err)
		}
	})

	t.Run("回放查询失败", func(t *testing.T) {
		mp := newVLMockPlatform(t, vlMockRecordFail, nil, vlRecords())
		m := vlConnRecord(vlMockRecordFail, nil, nil)
		m.PlatformPort = mp.port
		if _, err := recordInfoPlatform(ctx, m, RecordInfoRequest{}); err == nil || !strings.Contains(err.Error(), "回放查询失败") {
			t.Fatalf("期望回放查询失败，实际 %v", err)
		}
	})
}

// ---- RecordInfo 成功（补齐 ok=true 返回体）----

func TestRecordInfoServiceSuccessMock(t *testing.T) {
	mp := newVLMockPlatform(t, vlMockOK, nil, vlRecords())
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(vlConnRows(11, "127.0.0.1", mp.port, "34020000001320000001", "34020000001320000001", "pw"))

	v, err := NewService(db).RecordInfo(context.Background(), idgen.ID(11), RecordInfoRequest{})
	if err != nil {
		t.Fatalf("RecordInfo 出错: %v", err)
	}
	if v == nil || !v.OK || v.SumNum != 1 || len(v.Items) != 1 || v.Items[0].FilePath != "/rec/1.mp4" {
		t.Fatalf("回放返回体不符: %+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
