package control

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// TestParseTime 覆盖各布局、空串 / nil 边界与非法格式。
func TestParseTime(t *testing.T) {
	cases := []struct {
		name    string
		in      *string
		want    *time.Time
		wantErr bool
	}{
		{name: "nil 指针返回 nil", in: nil, want: nil},
		{name: "空串返回 nil", in: strPtr(""), want: nil},
		{name: "纯空白返回 nil", in: strPtr("   "), want: nil},
		{name: "RFC3339", in: strPtr("2026-01-02T03:04:05Z"), want: timePtr(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))},
		{name: "空格分隔秒", in: strPtr("2026-01-02 15:04:05"), want: timePtr(time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC))},
		{name: "仅日期", in: strPtr("2026-01-02"), want: timePtr(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))},
		{name: "首尾空白会被裁剪", in: strPtr("  2026-01-02  "), want: timePtr(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))},
		{name: "非法-斜杠日期", in: strPtr("2026/01/02"), wantErr: true},
		{name: "非法-乱码", in: strPtr("not-a-time"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTime(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if tc.want == nil {
				if got != nil {
					t.Fatalf("期望 nil，实际 %v", *got)
				}
				return
			}
			if got == nil || !got.UTC().Equal(tc.want.UTC()) {
				t.Fatalf("期望 %v，实际 %v", tc.want, got)
			}
		})
	}
}

// TestJSONText json 文本规整：非数组 / 非法 / 空一律回退 "[]"。
func TestJSONText(t *testing.T) {
	cases := []struct {
		name string
		in   json.RawMessage
		want string
	}{
		{name: "空", in: nil, want: "[]"},
		{name: "null", in: json.RawMessage("null"), want: "[]"},
		{name: "非法 JSON", in: json.RawMessage("[1,"), want: "[]"},
		{name: "非数组", in: json.RawMessage(`"x"`), want: "[]"},
		{name: "合法数组", in: json.RawMessage(`["a.jpg"]`), want: `["a.jpg"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := jsonText(tc.in); got != tc.want {
				t.Fatalf("jsonText(%s) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestRawJSON 库文本 -> 接口 JSON：非法 / 空回退 "[]"。
func TestRawJSON(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "空串", in: "", want: "[]"},
		{name: "非法", in: "not json", want: "[]"},
		{name: "合法数组", in: `["a.jpg"]`, want: `["a.jpg"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(rawJSON(tc.in)); got != tc.want {
				t.Fatalf("rawJSON(%q) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestLikeArg 覆盖 \ % _ 转义与前后包裹 %。
func TestLikeArg(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "普通字符串", in: "通风", want: "%通风%"},
		{name: "含百分号", in: "a%b", want: `%a\%b%`},
		{name: "含下划线", in: "a_b", want: `%a\_b%`},
		{name: "含反斜杠", in: `a\b`, want: `%a\\b%`},
		{name: "空串", in: "", want: "%%"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := likeArg(tc.in); got != tc.want {
				t.Fatalf("likeArg(%q) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestFormApply 覆盖去空白、字段写入与 decidedAt 解析（含空值 / 非法值）。
func TestFormApply(t *testing.T) {
	t.Run("无 decidedAt", func(t *testing.T) {
		m := &Control{Name: "旧名", Action: "旧动作", DecidedAt: timePtr(testTime)}
		f := Form{Name: " 1号仓通风 ", Kind: " ventilation ", Warehouse: " 1号平房仓 ", Action: " ventilate ", Status: " pending ", Decision: " hold "}
		if err := f.apply(m); err != nil {
			t.Fatalf("apply 不应报错: %v", err)
		}
		if m.Name != "1号仓通风" || m.Kind != "ventilation" || m.Warehouse != "1号平房仓" ||
			m.Action != "ventilate" || m.Status != "pending" || m.Decision != "hold" {
			t.Fatalf("apply 结果不符: %+v", m)
		}
		if m.DecidedAt != nil {
			t.Fatalf("未提供 decidedAt 时应清空，实际 %v", m.DecidedAt)
		}
	})

	t.Run("合法 decidedAt", func(t *testing.T) {
		m := &Control{}
		if err := (Form{Name: "x", DecidedAt: strPtr("2026-05-01T08:00:00Z")}).apply(m); err != nil {
			t.Fatalf("apply 不应报错: %v", err)
		}
		if m.DecidedAt == nil || !m.DecidedAt.UTC().Equal(testTime) {
			t.Fatalf("decidedAt 应解析为 %v，实际 %v", testTime, m.DecidedAt)
		}
	})

	t.Run("非法 decidedAt", func(t *testing.T) {
		err := (Form{Name: "x", DecidedAt: strPtr("2026/05/01")}).apply(&Control{})
		if err == nil {
			t.Fatal("非法 decidedAt 应报错")
		}
	})
}

// TestBadReq badReq 返回 400 且带指定文案。
func TestBadReq(t *testing.T) {
	err := badReq("出错了")
	if err == nil || err.Error() != "出错了" {
		t.Fatalf("badReq 返回 %v", err)
	}
}

// TestTableName 表名固定。
func TestTableName(t *testing.T) {
	if got := (Control{}).TableName(); got != "control" {
		t.Fatalf("TableName()=%q", got)
	}
}

// TestModuleName 模块名固定（重名会在启动时报错）。
func TestModuleName(t *testing.T) {
	if got := (module{}).Name(); got != "control" {
		t.Fatalf("Name()=%q", got)
	}
}

// TestSeedMenusAllPresent 菜单已齐全：只有一次查询、没有写入。
func TestSeedMenusAllPresent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT `id`,`code` FROM `sys_menu` WHERE code IN").
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).
			AddRow(1, "control:list").AddRow(2, "control:edit").AddRow(3, "control:delete"))
	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSeedMenusInsertsMissing 菜单缺失：3 条菜单/按钮按序补种（父节点按业务键解析）。
func TestSeedMenusInsertsMissing(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT `id`,`code` FROM `sys_menu` WHERE code IN").
		WillReturnRows(sqlmock.NewRows([]string{"id", "code"}))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(3, 1))
	mock.ExpectCommit()
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
