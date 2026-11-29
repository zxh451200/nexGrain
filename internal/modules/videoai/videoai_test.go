package videoai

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

// assertBadRequest 断言错误是 400 且携带指定文案。
func assertBadRequest(t *testing.T, err error, wantMsg string) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望报错，实际为 nil")
	}
	var e *response.Error
	if !errors.As(err, &e) {
		t.Fatalf("期望 *response.Error，实际 %T: %v", err, err)
	}
	if e.Status != 400 {
		t.Fatalf("HTTP 状态=%d，期望 400", e.Status)
	}
	if e.Msg != wantMsg {
		t.Fatalf("文案=%q，期望 %q", e.Msg, wantMsg)
	}
}

// videoaiRows 构造一条 videoai 查询结果。
func videoaiRows(id idgen.ID, status string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "channel", "behavior", "level", "occurred_at", "status"}).
		AddRow(int64(id), now, now, int64(1), "CH-01", "攀爬", "high", nil, status)
}

func emptyVideoaiRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "updated_at", "tenant_id", "channel", "behavior", "level", "occurred_at", "status"})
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

func TestSetStatus非法值不查库(t *testing.T) {
	// 非法状态在进入查询前就被拒绝，因此可以安全用 nil DB。
	svc := NewService(nil)
	for _, status := range []string{"", "confirm", "PENDING", "deleted", "pending_"} {
		status := status
		t.Run("status="+status, func(t *testing.T) {
			_, err := svc.SetStatus(context.Background(), idgen.ID(1), status)
			assertBadRequest(t, err, "非法的处置状态: "+status)
		})
	}
}

func TestSetStatus合法值(t *testing.T) {
	for _, status := range []string{"pending", "confirmed", "ignored"} {
		status := status
		t.Run(status, func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
			mock.ExpectBegin()
			mock.ExpectExec(regexp.QuoteMeta("UPDATE `videoai`")).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			v, err := NewService(db).SetStatus(context.Background(), idgen.ID(7), status)
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if v.Status != status {
				t.Fatalf("状态=%q，期望 %q", v.Status, status)
			}
			if v.ID != idgen.ID(7) {
				t.Fatalf("ID=%s，期望 7", v.ID)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestSetStatus记录不存在(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(emptyVideoaiRows())

	_, err := NewService(db).SetStatus(context.Background(), idgen.ID(999), "confirmed")
	var e *response.Error
	if !errors.As(err, &e) || e.Status != 404 {
		t.Fatalf("期望 404 not found，实际 %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSave非法时间不查库(t *testing.T) {
	// id=0 时先 apply 再落库；非法时间应在查库前被拒，可用 nil DB。
	_, err := NewService(nil).Save(context.Background(), 0, Form{OccurredAt: strPtr("18/10/2026")})
	assertBadRequest(t, err, "invalid occurredAt")
}

func TestSave更新(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `videoai`")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(context.Background(), idgen.ID(7), Form{
		Channel:    "  CH-02  ",
		Behavior:   "入侵",
		Level:      "critical",
		OccurredAt: strPtr("2026-10-18 10:00:00"),
		Status:     "confirmed",
	})
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if v.Channel != "CH-02" {
		t.Fatalf("通道未裁剪，=%q", v.Channel)
	}
	if v.Behavior != "入侵" || v.Level != "critical" || v.Status != "confirmed" {
		t.Fatalf("保存结果=%+v", v)
	}
	if v.OccurredAt == nil || v.OccurredAt.Format("2006-01-02 15:04:05") != "2026-10-18 10:00:00" {
		t.Fatalf("occurredAt=%v", v.OccurredAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGet(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))

	v, err := NewService(db).Get(context.Background(), idgen.ID(7))
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if v.ID != idgen.ID(7) || v.Channel != "CH-01" || v.Behavior != "攀爬" {
		t.Fatalf("详情=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestList(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT count(*) FROM `videoai`")).
		WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "pending"))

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
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `videoai`")).WillReturnResult(sqlmock.NewResult(0, 2))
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
	if got := (module{}).Name(); got != "videoai" {
		t.Fatalf("模块名=%q，期望 videoai", got)
	}
	gin.SetMode(gin.TestMode)
	e := gin.New()
	// 同一 method+path 重复注册 gin 会 panic，提前到测试期暴露。
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}

func TestHandlerSetStatus(t *testing.T) {
	newEngine := func(svc *Service) *gin.Engine {
		gin.SetMode(gin.TestMode)
		e := gin.New()
		e.POST("/api/v1/videoais/:id/status", NewHandler(svc).SetStatus)
		return e
	}
	// 非法 ID / 缺少状态 / 非法状态都在查库前返回，可用 nil DB。
	invalid := []struct {
		name string
		id   string
		body string
	}{
		{name: "非法ID", id: "abc", body: `{"status":"confirmed"}`},
		{name: "缺少状态", id: "7", body: `{}`},
		{name: "非法状态", id: "7", body: `{"status":"boom"}`},
	}
	for _, tc := range invalid {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := doJSON(t, newEngine(NewService(nil)), http.MethodPost, "/api/v1/videoais/"+tc.id+"/status", tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("HTTP=%d，期望 400 (%s)", w.Code, w.Body.String())
			}
		})
	}

	t.Run("成功", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `videoai`")).WillReturnRows(videoaiRows(7, "x"))
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `videoai`")).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		w := doJSON(t, newEngine(NewService(db)), http.MethodPost, "/api/v1/videoais/7/status", `{"status":"confirmed"}`)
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
		if resp.Code != 0 || resp.Data.Status != "confirmed" {
			t.Fatalf("响应=%+v", resp)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}
