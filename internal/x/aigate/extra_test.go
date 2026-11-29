package aigate

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	coreai "nextgrain--git/core/ai"
)

// 本文件补齐 aigate 尚缺的分支：读设置失败 / 未保存 / 内容损坏的回落、config 读配置失败、
// Err 的方法形式。truncate 循环后的兜底 return 属死代码（见文件末尾说明），不在此列。

// openSettingsDB 起一个 gorm + sqlmock 的库（仅用于覆盖 sys_setting 读取分支）。
func openSettingsDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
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

// 读 sys_setting 报错：Status 记日志并返回未启用（覆盖 loadSettings 与 Status 的失败分支）。
func TestStatusWhenLoadFails(t *testing.T) {
	db, mock := openSettingsDB(t)
	mock.ExpectQuery("sys_setting").WillReturnError(errors.New("db down"))

	if st := New(db, nil, zap.NewNop()).Status(context.Background()); st.Enabled {
		t.Fatalf("读配置失败应 enabled=false，实际 %+v", st)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// 没有保存过 AI 设置（查询无行）：回落到 fallback（覆盖 len(rows)==0 分支）。
func TestLoadSettingsNoRowFallback(t *testing.T) {
	db, mock := openSettingsDB(t)
	mock.ExpectQuery("sys_setting").WillReturnRows(sqlmock.NewRows([]string{"content"}))

	cfg := New(db, nil, zap.NewNop())
	if st := cfg.Status(context.Background()); st.Enabled {
		t.Fatalf("无保存值且无 fallback 应 enabled=false，实际 %+v", st)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// 保存的内容损坏：按未保存处理，回落到 fallback（覆盖 Unmarshal 失败分支）。
func TestLoadSettingsCorruptContent(t *testing.T) {
	db, mock := openSettingsDB(t)
	mock.ExpectQuery("sys_setting").WillReturnRows(
		sqlmock.NewRows([]string{"content"}).AddRow("{not-json"))

	st := New(db, nil, zap.NewNop()).Status(context.Background())
	if st.Enabled {
		t.Fatalf("内容损坏应按未保存处理，实际 %+v", st)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// config 读取失败：Chat 原样返回该错误（覆盖 config 的错误分支）。
func TestChatWhenLoadFails(t *testing.T) {
	boom := errors.New("boom")
	g := &Gateway{load: func(context.Context) (coreai.Config, error) { return coreai.Config{}, boom }, log: zap.NewNop()}
	if _, err := g.Chat(context.Background(), "s", "u", 16); !errors.Is(err, boom) {
		t.Fatalf("err=%v，期望透传读配置错误", err)
	}
}

// Err 的方法形式与包级函数一致（覆盖 Gateway.Err）。
func TestGatewayErrMethod(t *testing.T) {
	g := &Gateway{log: zap.NewNop()}
	e := g.Err(coreai.ErrTimeout)
	if e == nil || e.Status != http.StatusGatewayTimeout {
		t.Fatalf("Gateway.Err=%+v，期望 504", e)
	}
	if g.Err(errors.New("other")) != nil {
		t.Fatal("非 AI 分类错误应返回 nil")
	}
}
