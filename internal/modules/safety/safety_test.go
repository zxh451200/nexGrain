// Package safety 的单元测试：纯函数（parseTime/likeArg）与依赖 DB 的闭环 / 审批（Close/Approve）。
// 依赖 DB 的分支用 go-sqlmock 起 gorm（不连真实库、未挂租户插件）。
package safety

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("打开 gorm 失败: %v", err)
	}
	return db, mock
}

func ptr(s string) *string { return &s }

func TestParseTime(t *testing.T) {
	cases := []struct {
		name  string
		in    *string
		want  string
		isErr bool
	}{
		{"nil 返回 nil", nil, "", false},
		{"空串返回 nil", ptr(""), "", false},
		{"纯空白返回 nil", ptr("   "), "", false},
		{"仅日期", ptr("2026-10-18"), "2026-10-18T00:00:00Z", false},
		{"空格分隔日期时间", ptr("2026-10-18 15:04:05"), "2026-10-18T15:04:05Z", false},
		{"T 分隔到分钟", ptr("2026-10-18T15:04"), "2026-10-18T15:04:00Z", false},
		{"RFC3339 带时区", ptr("2026-10-18T15:04:05Z"), "2026-10-18T15:04:05Z", false},
		{"非法格式报错", ptr("2026/10/18"), "", true},
		{"乱码报错", ptr("not-a-time"), "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseTime(c.in)
			if c.isErr {
				if err == nil {
					t.Fatalf("非法输入应报错，实际 got=%v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if c.want == "" {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("期望 %s，实际 nil", c.want)
			}
			if w := got.UTC().Format(time.RFC3339); w != c.want {
				t.Fatalf("解析=%s，期望 %s", w, c.want)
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
		{"空串", "", "%%"},
		{"普通串", "abc", "%abc%"},
		{"转义百分号", "a%b", `%a\%b%`},
		{"转义下划线", "a_b", `%a\_b%`},
		{"转义反斜杠", `a\b`, `%a\\b%`},
		{"组合转义", `100%\x_y`, `%100\%\\x\_y%`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := likeArg(c.in); got != c.want {
				t.Fatalf("likeArg(%q)=%q，期望 %q", c.in, got, c.want)
			}
		})
	}
}

func TestClose(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "category", "level", "status"}).
			AddRow(int64(3), "标题", "隐患", "high", "open"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `safety`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := NewService(db).Close(context.Background(), 3)
	if err != nil {
		t.Fatalf("Close 返回错误: %v", err)
	}
	if got.Status != "closed" {
		t.Fatalf("闭环后 Status=%q，期望 closed", got.Status)
	}
	if got.Title != "标题" {
		t.Fatalf("未保留原字段，实际 %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestApprove(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "category", "level", "status"}).
			AddRow(int64(5), "标题2", "违章", "medium", "open"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `safety`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := NewService(db).Approve(context.Background(), 5)
	if err != nil {
		t.Fatalf("Approve 返回错误: %v", err)
	}
	if got.Status != "approved" {
		t.Fatalf("审批后 Status=%q，期望 approved", got.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCloseNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `safety`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Close(context.Background(), 3); err == nil {
		t.Fatal("记录不存在应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestJSONText(t *testing.T) {
	cases := []struct {
		name string
		in   json.RawMessage
		want string
	}{
		{"nil 返回空数组", nil, "[]"},
		{"空串返回空数组", json.RawMessage(""), "[]"},
		{"null 返回空数组", json.RawMessage("null"), "[]"},
		{"非法 JSON 返回空数组", json.RawMessage("abc"), "[]"},
		{"对象返回空数组", json.RawMessage(`{"a":1}`), "[]"},
		{"合法数组原样返回", json.RawMessage(`[1,2]`), "[1,2]"},
		{"首尾空白被裁剪", json.RawMessage("  [1]  "), "[1]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := jsonText(c.in); got != c.want {
				t.Fatalf("jsonText(%s)=%q，期望 %q", c.in, got, c.want)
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
		{"空串返回空数组", "", "[]"},
		{"纯空白返回空数组", "   ", "[]"},
		{"非法 JSON 返回空数组", "abc", "[]"},
		{"合法数组原样返回", "[1,2]", "[1,2]"},
		{"合法对象原样返回", `{"a":1}`, `{"a":1}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := string(rawJSON(c.in)); got != c.want {
				t.Fatalf("rawJSON(%q)=%q，期望 %q", c.in, got, c.want)
			}
		})
	}
}
