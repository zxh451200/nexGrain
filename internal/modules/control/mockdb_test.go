package control

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// errStub 是测试用的通用底层错误。
var errStub = errors.New("boom")

// TestMain 初始化雪花 ID 生成器（Create 的 BeforeCreate 需要）。
func TestMain(m *testing.M) {
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// mockDB 起一个基于 sqlmock 的 gorm DB：不连真实库、未挂租户 scope 插件、跳过默认事务
// （SkipDefaultTransaction 免去 mock Begin/Commit）。
func mockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

// tenantCtx 写库用例的 context 必须带租户（TenantModel.BeforeCreate 从 context 取）。
func tenantCtx() context.Context { return tenant.With(context.Background(), 1) }

// controlCols 是 control 表的列（与 Control 模型一致）。
var controlCols = []string{"id", "created_at", "updated_at", "tenant_id", "name", "kind", "warehouse", "action", "status", "decision", "decided_at"}

var testTime = time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)

func strPtr(s string) *string        { return &s }
func timePtr(t time.Time) *time.Time { return &t }

// controlRow 造一行 control 查询结果；decidedAt 为 nil 表示尚未下发。
func controlRow(id int64, name, kind, warehouse, action, status, decision string, decidedAt *time.Time) *sqlmock.Rows {
	var decided any
	if decidedAt != nil {
		decided = *decidedAt
	}
	return sqlmock.NewRows(controlCols).
		AddRow(id, testTime, testTime, int64(1), name, kind, warehouse, action, status, decision, decided)
}
