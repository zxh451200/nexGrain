// Package stock 的单元测试：纯函数（parseTime/likeArg）与依赖 DB 的储存年限判断（Lifecycle）。
// 依赖 DB 的分支用 go-sqlmock 起 gorm（不连真实库、未挂租户插件）。
package stock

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

func TestLifecycle(t *testing.T) {
	cases := []struct {
		name        string
		inDate      any
		wantOverdue bool
		minYears    int
		exactYears  int
	}{
		{"未填写入库日期返回 0 年且未超期", nil, false, 0, 0},
		{"刚入库未超期", time.Now(), false, 0, 0},
		{"入库 5 年判定超期", time.Now().AddDate(-5, 0, 0), true, 4, -1},
		{"临界 3 年不超期", time.Now().Add(-(3 * 365 * 24 * time.Hour)), false, 0, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectQuery("FROM `stock`").
				WillReturnRows(sqlmock.NewRows([]string{"id", "in_date"}).AddRow(int64(1), c.inDate))
			got, err := NewService(db).Lifecycle(context.Background(), 1)
			if err != nil {
				t.Fatalf("Lifecycle 返回错误: %v", err)
			}
			if got.Overdue != c.wantOverdue {
				t.Fatalf("Overdue=%v，期望 %v（实际 %+v）", got.Overdue, c.wantOverdue, got)
			}
			if got.Years < c.minYears {
				t.Fatalf("Years=%d 应 >= %d", got.Years, c.minYears)
			}
			if c.exactYears >= 0 && got.Years != c.exactYears {
				t.Fatalf("Years=%d，期望 %d", got.Years, c.exactYears)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestLifecycleNotFound(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Lifecycle(context.Background(), 1); err == nil {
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

func TestSaveUpdate(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `stock`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "warehouse", "quantity"}).AddRow(int64(4), "1号仓", 100.0))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `stock`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := NewService(db).Save(context.Background(), 4, Form{Warehouse: "2号仓", Quantity: 250.5, InDate: ptr("2020-01-01")})
	if err != nil {
		t.Fatalf("Save 返回错误: %v", err)
	}
	if got.Warehouse != "2号仓" || got.Quantity != 250.5 {
		t.Fatalf("Save 未写入新值，实际 %+v", got)
	}
	if got.InDate == nil {
		t.Fatalf("InDate 应被解析写入，实际 %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
