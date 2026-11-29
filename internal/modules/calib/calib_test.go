// Package calib 的单元测试：纯函数（parseTime/likeArg）与依赖 DB 的到期判断（Due）。
// 依赖 DB 的分支用 go-sqlmock 起 gorm（不连真实库、未挂租户插件）。
package calib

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

func TestDue(t *testing.T) {
	t.Run("无下次到期日期返回 HasDue=false", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery("FROM `calib`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "next_due"}).AddRow(int64(1), nil))
		got, err := NewService(db).Due(context.Background(), 1)
		if err != nil {
			t.Fatalf("Due 返回错误: %v", err)
		}
		if got.HasDue {
			t.Fatalf("NextDue 为 nil 时 HasDue 应为 false，实际 %+v", got)
		}
		if got.DaysLeft != 0 || got.Overdue {
			t.Fatalf("无到期日应 DaysLeft=0 Overdue=false，实际 %+v", got)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("未来到期未逾期且剩余天数大于 0", func(t *testing.T) {
		db, mock := mockDB(t)
		future := time.Now().AddDate(0, 0, 10)
		mock.ExpectQuery("FROM `calib`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "next_due"}).AddRow(int64(1), future))
		got, err := NewService(db).Due(context.Background(), 1)
		if err != nil {
			t.Fatalf("Due 返回错误: %v", err)
		}
		if !got.HasDue || got.Overdue || got.DaysLeft <= 0 {
			t.Fatalf("未来到期应 HasDue=true Overdue=false DaysLeft>0，实际 %+v", got)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("过去到期已逾期", func(t *testing.T) {
		db, mock := mockDB(t)
		past := time.Now().AddDate(0, 0, -10)
		mock.ExpectQuery("FROM `calib`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "next_due"}).AddRow(int64(1), past))
		got, err := NewService(db).Due(context.Background(), 1)
		if err != nil {
			t.Fatalf("Due 返回错误: %v", err)
		}
		if !got.HasDue || !got.Overdue {
			t.Fatalf("过去到期应 HasDue=true Overdue=true，实际 %+v", got)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("记录不存在报错", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery("FROM `calib`").WillReturnError(gorm.ErrRecordNotFound)
		if _, err := NewService(db).Due(context.Background(), 1); err == nil {
			t.Fatal("记录不存在应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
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
	mock.ExpectQuery("FROM `calib`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "kind"}).AddRow(int64(9), "旧名", "温度计"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `calib`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := NewService(db).Save(context.Background(), 9, Form{Name: "新名", Kind: "温度计", CheckDate: ptr("2026-01-02")})
	if err != nil {
		t.Fatalf("Save 返回错误: %v", err)
	}
	if got.Name != "新名" || got.Kind != "温度计" {
		t.Fatalf("Save 未写入新值，实际 %+v", got)
	}
	if got.CheckDate == nil {
		t.Fatalf("CheckDate 应被解析写入，实际 %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSaveInvalidTime(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `calib`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(int64(9), "旧名"))
	if _, err := NewService(db).Save(context.Background(), 9, Form{Name: "x", CheckDate: ptr("bad-date")}); err == nil {
		t.Fatal("非法日期应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
func TestTemplatesNonEmpty(t *testing.T) {
	got := templates()
	if len(got) != 8 {
		t.Fatalf("内置参考模板应为 8 条，实际 %d", len(got))
	}
	kinds := map[string]bool{}
	for _, tmpl := range got {
		if tmpl.Kind == "" || tmpl.Item == "" || tmpl.Basis == "" {
			t.Fatalf("参考模板字段不应为空：%+v", tmpl)
		}
		if tmpl.CycleMonths <= 0 {
			t.Fatalf("参考周期应大于 0：%+v", tmpl)
		}
		if tmpl.Confirmed {
			t.Fatalf("参考模板一律为待确认（Confirmed=false）：%+v", tmpl)
		}
		kinds[tmpl.Kind] = true
	}
	for _, want := range []string{"温度仪表", "水分仪表", "衡器", "容重仪表", "安全检测", "防雷接地", "计量溯源"} {
		if !kinds[want] {
			t.Errorf("参考模板缺少类型 %q", want)
		}
	}
	if templateNote == "" {
		t.Error("口径说明不应为空")
	}

	got[0].Kind = "被改动"
	if again := templates(); again[0].Kind == "被改动" {
		t.Fatal("templates() 必须返回副本，调用方修改不应影响内置数据")
	}
}
