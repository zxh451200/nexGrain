package alarm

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

// mustDB 只要 DB、不关心 mock 的只读用例（干跑评分）。
func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, _ := mockDB(t)
	return db
}

// tenantCtx 写库用例的 context 必须带租户（TenantModel.BeforeCreate 从 context 取）。
func tenantCtx() context.Context { return tenant.With(context.Background(), 1) }

// alarmCols 是 alarm 表的列（与 Alarm 模型一致）。
var alarmCols = []string{"id", "created_at", "updated_at", "tenant_id", "rule_name", "level", "metric", "threshold", "status"}

var testTime = time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)

func strPtr(s string) *string { return &s }

// alarmRow 造一行 alarm 查询结果。
func alarmRow(id int64, ruleName, level, metric string, threshold float64, status string) *sqlmock.Rows {
	return sqlmock.NewRows(alarmCols).
		AddRow(id, testTime, testTime, int64(1), ruleName, level, metric, threshold, status)
}
