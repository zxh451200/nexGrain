package scheduler

import (
	"encoding/json"
	"errors"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/modules/control"
	"nextgrain--git/internal/modules/regreport"
	xsched "nextgrain--git/internal/x/scheduler"
)

// mockDB 起一个基于 sqlmock 的 gorm DB（照抄 internal/modules/base、door 的写法，不连真实数据库）。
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

// settingQuery 是 loadOptions 里 Pluck 生成的 SELECT（gorm 给列名/表名加反引号、LIMIT 也参数化）。
const settingQuery = "SELECT `content` FROM `sys_setting` WHERE section = ? LIMIT ?"

// expectSetting 声明一次 sys_setting(section=scheduler) 查询；content 为空即模拟「无行」。
func expectSetting(mock sqlmock.Sqlmock, contents ...string) {
	rows := sqlmock.NewRows([]string{"content"})
	for _, c := range contents {
		rows.AddRow(c)
	}
	mock.ExpectQuery(regexp.QuoteMeta(settingQuery)).WithArgs("scheduler", 1).WillReturnRows(rows)
}

// assertOptions 断言 Options 的 enabled 与两个任务覆盖间隔（秒）。
func assertOptions(t *testing.T, opts xsched.Options, enabled bool, controlSecs, retrySecs int64) {
	t.Helper()
	if opts.Enabled != enabled {
		t.Fatalf("Enabled = %v, want %v", opts.Enabled, enabled)
	}
	if got, want := opts.Overrides[control.DispatchTaskName], time.Duration(controlSecs)*time.Second; got != want {
		t.Fatalf("control override = %v, want %v", got, want)
	}
	if got, want := opts.Overrides[regreport.RetryTaskName], time.Duration(retrySecs)*time.Second; got != want {
		t.Fatalf("regreport override = %v, want %v", got, want)
	}
}

func TestName(t *testing.T) {
	if got := (module{}).Name(); got != "scheduler" {
		t.Fatalf("Name() = %q, want scheduler", got)
	}
}

// TestRegisterRegistersOnClose 断言 Register 登记了退出回调，且调用该回调不 panic。
func TestRegisterRegistersOnClose(t *testing.T) {
	var registered func()
	d := &core.Deps{OnClose: func(f func()) { registered = f }}
	(module{}).Register(nil, d) // 本模块无接口，忽略路由组，仅登记 OnClose
	if registered == nil {
		t.Fatal("Register 未登记 OnClose 回调")
	}
	registered() // 触发退出回调（包级 cancel），不应 panic
}

// TestToSeconds 覆盖 toSeconds 的全部类型分支：float64 / int / int64 / json.Number / string / 其它。
func TestToSeconds(t *testing.T) {
	cases := []struct {
		name   string
		in     any
		want   int64
		wantOK bool
	}{
		{"float64", float64(12.9), 12, true},
		{"int", int(30), 30, true},
		{"int64", int64(45), 45, true},
		{"json.Number-valid", json.Number("60"), 60, true},
		{"json.Number-invalid", json.Number("abc"), 0, false},
		{"string-trim", " 90 ", 90, true},
		{"string-invalid", "0x10", 0, false},
		{"nil", nil, 0, false},
		{"bool", true, 0, false},
		{"map", map[string]int{"a": 1}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := toSeconds(tc.in)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("toSeconds(%v) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestBoolSetting 覆盖 boolSetting：存在为 bool / 缺失 / 类型不符 -> 回落默认。
func TestBoolSetting(t *testing.T) {
	cases := []struct {
		name string
		m    map[string]any
		want bool
	}{
		{"present-true", map[string]any{"enabled": true}, true},
		{"present-false", map[string]any{"enabled": false}, false},
		{"missing", map[string]any{}, true},
		{"wrong-type", map[string]any{"enabled": "true"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := boolSetting(tc.m, "enabled", true); got != tc.want {
				t.Fatalf("boolSetting(%v) = %v, want %v", tc.m, got, tc.want)
			}
		})
	}
}

// TestSecondsSetting 覆盖 secondsSetting：缺失 / 合法正数 / 0 与负数 / 类型不符 -> 回落默认。
func TestSecondsSetting(t *testing.T) {
	const def = 300
	cases := []struct {
		name string
		m    map[string]any
		want time.Duration
	}{
		{"missing", map[string]any{}, def * time.Second},
		{"valid", map[string]any{"v": 15}, 15 * time.Second},
		{"zero", map[string]any{"v": 0}, def * time.Second},
		{"negative", map[string]any{"v": -5}, def * time.Second},
		{"wrong-type", map[string]any{"v": "abc"}, def * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := secondsSetting(tc.m, "v", def); got != tc.want {
				t.Fatalf("secondsSetting(%v) = %v, want %v", tc.m, got, tc.want)
			}
		})
	}
}

// TestLoadOptions 覆盖 loadOptions：查询报错 / 无行 / 非法 JSON / 合法覆盖 / 非法值逐项回落。
func TestLoadOptions(t *testing.T) {
	t.Run("query-error", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta(settingQuery)).WithArgs("scheduler", 1).
			WillReturnError(errors.New("db down"))
		assertOptions(t, loadOptions(db), true, 300, 600)
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("no-rows", func(t *testing.T) {
		db, mock := mockDB(t)
		expectSetting(mock)
		assertOptions(t, loadOptions(db), true, 300, 600)
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid-json", func(t *testing.T) {
		db, mock := mockDB(t)
		expectSetting(mock, "{not-valid-json")
		assertOptions(t, loadOptions(db), true, 300, 600)
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("valid-override", func(t *testing.T) {
		db, mock := mockDB(t)
		expectSetting(mock, `{"enabled":false,"control_dispatch_seconds":10,"regreport_retry_seconds":20}`)
		assertOptions(t, loadOptions(db), false, 10, 20)
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid-values-fallback", func(t *testing.T) {
		db, mock := mockDB(t)
		expectSetting(mock, `{"enabled":"yes","control_dispatch_seconds":-1,"regreport_retry_seconds":"abc"}`)
		assertOptions(t, loadOptions(db), true, 300, 600)
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

// TestSeedOnStartupDisabled 走 enabled=false 早退分支：不注册任务、不启动调度器、返回 nil。
// 复位包级 startupOnce，使本测试不依赖执行顺序（SeedOnStartup 走 startupOnce，进程内只真正装配一次）。
func TestSeedOnStartupDisabled(t *testing.T) {
	startupOnce = sync.Once{}
	db, mock := mockDB(t)
	expectSetting(mock, `{"enabled":false}`)
	if err := (module{}).SeedOnStartup(db); err != nil {
		t.Fatalf("SeedOnStartup(enabled=false) = %v, want nil", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// TestSeedOnStartupEnabledRegisterAndStart 覆盖 enabled=true 分支（注册两个任务并尝试启动调度器）。
// 同样复位包级 startupOnce 再次进入装配；故意不为租约预置（ensureTasks 的写入）提供 sqlmock 期望，
// 使 xsched.Start 在「预置租约行」处立即报错并在 go loop 之前 return，因此：
//   - 不会真的启动任何调度器 goroutine（用 xsched.Running() 断言为空）；
//   - 不依赖真实 DB 租约表（错误由 sqlmock 兜底）。
func TestSeedOnStartupEnabledRegisterAndStart(t *testing.T) {
	if len(xsched.Registered()) > 0 {
		t.Skip("任务已在本进程注册（-count>1），跳过以避免重复注册 panic")
	}
	startupOnce = sync.Once{}
	db, mock := mockDB(t)
	expectSetting(mock, `{"enabled":true}`)
	if err := (module{}).SeedOnStartup(db); err == nil {
		t.Fatal("enabled=true 且租约预置失败时，SeedOnStartup 应返回错误")
	}
	if got := xsched.Running(); len(got) != 0 {
		t.Fatalf("租约预置失败不应启动任何任务，Running()=%v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
