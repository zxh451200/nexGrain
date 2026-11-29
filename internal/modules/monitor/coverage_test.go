package monitor

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/pkg/idgen"
)

// 本文件补齐 monitor 的覆盖率：包常量 / Name / Register 为 no-op，
// 以及菜单种子 Seed、SeedOnStartup 的「已齐全 / 补插 / 报错」三条路径。
// 本包原先没有测试文件，故这里自带 mockDB（与 door/base 的写法一致）。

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

func TestCoverPermsAndName(t *testing.T) {
	if PermScreen != "monitor:screen" {
		t.Fatalf("PermScreen=%q，期望 monitor:screen", PermScreen)
	}
	if PermExtensions != "monitor:extensions" {
		t.Fatalf("PermExtensions=%q，期望 monitor:extensions", PermExtensions)
	}
	if got := (module{}).Name(); got != "monitor" {
		t.Fatalf("模块名=%q，期望 monitor", got)
	}
}

func TestCoverRegisterIsNoop(t *testing.T) {
	gin.SetMode(gin.TestMode)
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("Register 不应 panic: %v", rec)
		}
	}()
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
	if n := len(e.Routes()); n != 0 {
		t.Fatalf("monitor.Register 应为 no-op，实际注册了 %d 条路由", n)
	}
}

func TestCoverSeedMenus(t *testing.T) {
	t.Run("幂等已齐全", func(t *testing.T) {
		db, mock := mockDB(t)
		rows := sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "monitor:screen").
			AddRow(int64(2), "monitor:thermal3d").
			AddRow(int64(3), "monitor:extensions")
		mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(rows)
		if err := (module{}).Seed(db); err != nil {
			t.Fatalf("Seed 失败: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("补插缺失", func(t *testing.T) {
		if err := idgen.Init(1); err != nil {
			t.Fatalf("idgen.Init: %v", err)
		}
		db, mock := mockDB(t)
		mock.ExpectQuery("FROM `sys_menu`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(int64(1), "monitor:screen"))
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(2, 1))
		mock.ExpectExec("INSERT INTO `sys_menu`").WillReturnResult(sqlmock.NewResult(3, 1))
		mock.ExpectCommit()
		if err := (module{}).SeedOnStartup(db); err != nil {
			t.Fatalf("SeedOnStartup 出错: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("查询失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectQuery("FROM `sys_menu`").WillReturnError(errors.New("boom"))
		if err := (module{}).SeedOnStartup(db); err == nil {
			t.Fatal("查询失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}
