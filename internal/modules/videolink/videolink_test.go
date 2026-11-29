package videolink

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/sip"
	"nextgrain--git/pkg/idgen"
)

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实数据库，也未挂租户 scope 插件）。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func strPtr(s string) *string { return &s }

// videolinkRows 构造一条 videolink 查询结果。
func videolinkRows(id idgen.ID, rate float64, status string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "platform", "channel_no", "online_rate", "status"}).
		AddRow(int64(id), now, now, int64(1), "海康", "CH-01", rate, status)
}

func emptyVideolinkRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "platform", "channel_no", "online_rate", "status"})
}

func TestParseTime(t *testing.T) {
	cases := []struct {
		name    string
		in      *string
		wantNil bool
		want    string
		wantErr bool
	}{
		{name: "nil 指针返回 nil", in: nil, wantNil: true},
		{name: "空串返回 nil", in: strPtr(""), wantNil: true},
		{name: "纯空白返回 nil", in: strPtr("   "), wantNil: true},
		{name: "RFC3339Nano", in: strPtr("2026-10-18T09:30:00Z"), want: "2026-10-18T09:30:00Z"},
		{name: "空格分隔的日期时间", in: strPtr("2026-10-18 09:30:00"), want: "2026-10-18T09:30:00Z"},
		{name: "仅日期", in: strPtr("2026-10-18"), want: "2026-10-18T00:00:00Z"},
		{name: "前后空白被裁剪", in: strPtr("  2026-10-18  "), want: "2026-10-18T00:00:00Z"},
		{name: "非法格式报错", in: strPtr("18/10/2026"), wantErr: true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTime(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望解析失败，实际得到 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if tc.wantNil {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", got)
				}
				return
			}
			want, parseErr := time.Parse(time.RFC3339, tc.want)
			if parseErr != nil {
				t.Fatalf("测试用例期望值非法: %v", parseErr)
			}
			if got == nil || !got.Equal(want) {
				t.Fatalf("时间=%v，期望 %v", got, want)
			}
		})
	}
}

func TestLikeArg(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "普通关键字两端加通配", in: "abc", want: "%abc%"},
		{name: "空串只留通配", in: "", want: "%%"},
		{name: "百分号被转义", in: "50%", want: `%50\%%`},
		{name: "下划线被转义", in: "a_b", want: `%a\_b%`},
		{name: "反斜杠被转义", in: `a\b`, want: `%a\\b%`},
		{name: "混合通配全部转义", in: `%_\`, want: `%\%\_\\%`},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			if got := likeArg(tc.in); got != tc.want {
				t.Fatalf("likeArg(%q)=%q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestJSONText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "空串规整为 []", in: "", want: "[]"},
		{name: "null 文本规整为 []", in: "null", want: "[]"},
		{name: "非法 JSON 规整为 []", in: "{", want: "[]"},
		{name: "对象不是数组规整为 []", in: `{"a":1}`, want: "[]"},
		{name: "合法数组原样保留", in: `[{"url":"/a.png"}]`, want: `[{"url":"/a.png"}]`},
		{name: "数组前后空白被裁剪", in: "  [1,2]  ", want: "[1,2]"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			if got := jsonText(json.RawMessage(tc.in)); got != tc.want {
				t.Fatalf("jsonText(%q)=%q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRawJSON(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "空串规整为 []", in: "", want: "[]"},
		{name: "纯空白规整为 []", in: "   ", want: "[]"},
		{name: "非法 JSON 规整为 []", in: "{", want: "[]"},
		{name: "合法数组原样返回", in: "[1,2]", want: "[1,2]"},
		{name: "合法对象原样返回", in: `{"a":1}`, want: `{"a":1}`},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			if got := string(rawJSON(tc.in)); got != tc.want {
				t.Fatalf("rawJSON(%q)=%q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestCheck 覆盖核心业务规则：onlineRate<95 -> abnormal，否则 normal，含临界 95。
func TestCheck(t *testing.T) {
	cases := []struct {
		name       string
		onlineRate float64
		wantStatus string
	}{
		{name: "低于95判abnormal", onlineRate: 94.9, wantStatus: "abnormal"},
		{name: "零在线率判abnormal", onlineRate: 0, wantStatus: "abnormal"},
		{name: "正好95判normal", onlineRate: 95, wantStatus: "normal"},
		{name: "高于95判normal", onlineRate: 99.5, wantStatus: "normal"},
		{name: "满分判normal", onlineRate: 100, wantStatus: "normal"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).
				WillReturnRows(videolinkRows(11, tc.onlineRate, "normal"))
			mock.ExpectBegin()
			mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			v, err := NewService(db).Check(context.Background(), idgen.ID(11))
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if v.Status != tc.wantStatus {
				t.Fatalf("在线率 %v 应判 %q，实际 %q", tc.onlineRate, tc.wantStatus, v.Status)
			}
			if v.OnlineRate != tc.onlineRate {
				t.Fatalf("在线率=%v，期望 %v", v.OnlineRate, tc.onlineRate)
			}
			if v.ID != idgen.ID(11) {
				t.Fatalf("ID=%s，期望 11", v.ID)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestCheck记录不存在(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

	_, err := NewService(db).Check(context.Background(), idgen.ID(999))
	var e *response.Error
	if !errors.As(err, &e) || e.Status != 404 {
		t.Fatalf("期望 404 not found，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSave更新(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 90, "nomal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(context.Background(), idgen.ID(11), Form{
		Platform:   "  大华  ",
		ChannelNo:  "CH-02",
		OnlineRate: 88.5,
		Status:     "abnormal",
	})
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if v.Platform != "大华" {
		t.Fatalf("平台未裁剪，=%q", v.Platform)
	}
	if v.ChannelNo != "CH-02" || v.OnlineRate != 88.5 || v.Status != "abnormal" {
		t.Fatalf("保存结果=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 99.5, "normal"))

	v, err := NewService(db).Get(context.Background(), idgen.ID(11))
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if v.ID != idgen.ID(11) || v.Platform != "海康" || v.ChannelNo != "CH-01" || v.OnlineRate != 99.5 {
		t.Fatalf("详情=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videolink`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 99.5, "normal"))

	list, total, err := NewService(db).List(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("total=%d len=%d，期望 1/1", total, len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestDelete(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `videolink`")).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	if err := NewService(db).Delete(context.Background(), []idgen.ID{1, 2}); err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func doJSON(t *testing.T, e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	e.ServeHTTP(w, req)
	return w
}

func TestModuleNameAndRegister(t *testing.T) {
	if got := (module{}).Name(); got != "videolink" {
		t.Fatalf("模块名=%q，期望 videolink", got)
	}
	gin.SetMode(gin.TestMode)
	e := gin.New()
	// 同一 method+path 重复注册 gin 会 panic，提前到测试期暴露。
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

func TestHandlerCheck(t *testing.T) {
	newEngine := func(svc *Service) *gin.Engine {
		gin.SetMode(gin.TestMode)
		e := gin.New()
		e.POST("/api/v1/videolinks/:id/check", NewHandler(svc).Check)
		return e
	}

	t.Run("非法ID", func(t *testing.T) {
		w := doJSON(t, newEngine(NewService(nil)), http.MethodPost, "/api/v1/videolinks/abc/check", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("记录不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

		w := doJSON(t, newEngine(NewService(db)), http.MethodPost, "/api/v1/videolinks/999/check", "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("成功判normal", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 99.5, "abnormal"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		w := doJSON(t, newEngine(NewService(db)), http.MethodPost, "/api/v1/videolinks/11/check", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		var resp struct {
			Code int  `json:"code"`
			Data View `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if resp.Code != 0 || resp.Data.Status != "normal" {
			t.Fatalf("响应=%+v", resp)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}

// TestProbeUnconfigured 未配置接入参数时探测快速失败：写入 failed + lastProbeMessage，
// 默认（非严格）仍返回 200 与记录本身（见 docs-biz/03 §8）。
func TestProbeUnconfigured(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 90, "normal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Probe(context.Background(), idgen.ID(11))
	if err != nil {
		t.Fatalf("非严格模式不应返回错误: %v", err)
	}
	if v == nil || v.Status != "failed" {
		t.Fatalf("status 应为 failed：%+v", v)
	}
	if v.LastProbeMessage == "" || v.LastProbeAt == nil {
		t.Fatalf("应写入 lastProbeMessage / lastProbeAt：%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestProbeStrictReturns502 严格模式下探测失败额外返回 502 业务错误（记录仍已落 failed）。
func TestProbeStrictReturns502(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 90, "normal"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videolink`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).WithStrictProbe(true).Probe(context.Background(), idgen.ID(11))
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadGateway {
		t.Fatalf("期望 502 业务错误，实际 %v", err)
	}
	if v == nil || v.Status != "failed" {
		t.Fatalf("记录应已回写 failed：%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestProbeNotFound 记录不存在时返回 404（不写库）。
func TestProbeNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

	_, err := NewService(db).Probe(context.Background(), idgen.ID(999))
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRecordInfoWindow 覆盖回放查询时间窗归一：留空默认最近 24 小时，显式值裁剪后原样返回。
func TestRecordInfoWindow(t *testing.T) {
	start, end := recordInfoWindow("", "")
	s, err1 := time.Parse(recordInfoLayout, start)
	e, err2 := time.Parse(recordInfoLayout, end)
	if err1 != nil || err2 != nil {
		t.Fatalf("默认时间窗格式非法: %q / %q", start, end)
	}
	if d := e.Sub(s); d < 23*time.Hour || d > 25*time.Hour {
		t.Fatalf("默认时间窗跨度=%v，期望约 24h", d)
	}
	s2, e2 := recordInfoWindow("  2026-10-19T00:00:00  ", "2026-10-19T12:00:00")
	if s2 != "2026-10-19T00:00:00" || e2 != "2026-10-19T12:00:00" {
		t.Fatalf("显式时间窗未按预期返回: %q / %q", s2, e2)
	}
}

// TestToRecordInfoItems 覆盖信令层回放条目到接口表示的映射，空输入返回非 nil 空切片。
func TestToRecordInfoItems(t *testing.T) {
	got := toRecordInfoItems([]sip.RecordItem{
		{DeviceID: "34020000001310000001", Name: "回放1", FilePath: "/rec/1.mp4", StartTime: "2026-10-19T08:00:00", EndTime: "2026-10-19T09:00:00", Type: "time", FileSize: "1024"},
	})
	if len(got) != 1 {
		t.Fatalf("条目数=%d，期望 1", len(got))
	}
	if got[0].DeviceID != "34020000001310000001" || got[0].FilePath != "/rec/1.mp4" || got[0].Type != "time" || got[0].FileSize != "1024" {
		t.Fatalf("映射不符: %+v", got[0])
	}
	if toRecordInfoItems(nil) == nil {
		t.Fatal("空输入应返回非 nil 空切片")
	}
}

// TestHandlerRecordInfo 覆盖新路由 /videolinks/:id/record-info：非法 ID 400、未知记录 404、
// 未配置接入参数 → 非严格失败态仍 200（照 probe 的测试风格，用 sqlmock）。
func TestHandlerRecordInfo(t *testing.T) {
	newEngine := func(svc *Service) *gin.Engine {
		gin.SetMode(gin.TestMode)
		e := gin.New()
		e.POST("/api/v1/videolinks/:id/record-info", NewHandler(svc).RecordInfo)
		return e
	}

	t.Run("非法ID", func(t *testing.T) {
		w := doJSON(t, newEngine(NewService(nil)), http.MethodPost, "/api/v1/videolinks/abc/record-info", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("记录不存在", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

		w := doJSON(t, newEngine(NewService(db)), http.MethodPost, "/api/v1/videolinks/999/record-info", "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("HTTP=%d，期望 404 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("未配置返回失败态", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 90, "normal"))

		w := doJSON(t, newEngine(NewService(db)), http.MethodPost, "/api/v1/videolinks/11/record-info", "")
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		var resp struct {
			Code int            `json:"code"`
			Data RecordInfoView `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if resp.Code != 0 || resp.Data.OK || resp.Data.Message == "" {
			t.Fatalf("非严格失败态不符: %+v", resp)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("带时间窗请求体", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 90, "normal"))

		body := `{"startTime":"2026-10-19T00:00:00","endTime":"2026-10-19T23:59:59"}`
		w := doJSON(t, newEngine(NewService(db)), http.MethodPost, "/api/v1/videolinks/11/record-info", body)
		if w.Code != http.StatusOK {
			t.Fatalf("HTTP=%d，期望 200 (%s)", w.Code, w.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("请求体非法", func(t *testing.T) {
		w := doJSON(t, newEngine(NewService(nil)), http.MethodPost, "/api/v1/videolinks/11/record-info", "{")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
		}
	})
}

// TestRecordInfoStrictReturns502 严格模式下失败额外返回 502 业务错误（对齐 Probe 严格语义）。
func TestRecordInfoStrictReturns502(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(videolinkRows(11, 90, "normal"))

	v, err := NewService(db).WithStrictProbe(true).RecordInfo(context.Background(), idgen.ID(11), RecordInfoRequest{})
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadGateway {
		t.Fatalf("期望 502 业务错误，实际 %v", err)
	}
	if v == nil || v.OK {
		t.Fatalf("返回体应为失败态：%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRecordInfoNotFound 记录不存在时返回 404。
func TestRecordInfoNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videolink`")).WillReturnRows(emptyVideolinkRows())

	_, err := NewService(db).RecordInfo(context.Background(), idgen.ID(999), RecordInfoRequest{})
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
