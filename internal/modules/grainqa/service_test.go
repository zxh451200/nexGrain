package grainqa

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/tenant"
)

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实数据库）。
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

// TestBuildFactsEmpty 空快照（nil 与零值）都要优雅降级为「暂无数据」，且不 panic。
func TestBuildFactsEmpty(t *testing.T) {
	for _, f := range []*facts{nil, {}} {
		summary, sources := buildFacts(f)
		if summary != "暂无数据" {
			t.Fatalf("summary=%q, 期望 暂无数据", summary)
		}
		if len(sources) != 0 {
			t.Fatalf("sources=%v, 期望空", sources)
		}
	}
}

// TestBuildFactsWithData 有数据时汇总各维度并给出有序的来源标签。
func TestBuildFactsWithData(t *testing.T) {
	f := &facts{
		Conds: []condRow{
			{Warehouse: "1号仓", Metric: "humidity", Value: 63, Unit: "%"},
			{Warehouse: "1号仓", Metric: "temperature", Value: 22.5, Unit: "℃"},
			{Warehouse: "2号仓", Metric: "temperature", Value: 24, Unit: ""},
			{Warehouse: "1号仓", Metric: "temperature", Value: 999, Unit: "℃"}, // 旧的重复读数应被忽略
		},
		Alarms:   []alarmRow{{Level: "high", Status: "open"}, {Level: "normal", Status: "acked"}, {Level: "high", Status: "resolved"}},
		Quality:  []qualityRow{{Result: "合格"}, {Result: "不合格"}},
		Stocks:   []stockRow{{GrainType: "小麦", Quantity: 800, Unit: "t"}, {GrainType: "玉米", Quantity: 400.5, Unit: "t"}},
		Quantity: []quantityRow{{Deviation: -1.2}, {Deviation: 0.3}},
		Reports:  []reportRow{{Title: "9月粮情月报"}},
	}
	summary, sources := buildFacts(f)

	for _, want := range []string{
		"1号仓 粮温 22.5℃ / 仓湿 63%", // 指标固定顺序；重复读数取最近（非 999）
		"2号仓 粮温 24℃",            // 单位缺失按指标补默认
		"未闭环告警 2 条（其中严重 1 条）",
		"最近质检 2 批，不合格 1 批",
		"库存合计 1200.5",
		"数量核查 2 条，最大偏差 1.2",
		"报表 1 份（最近：9月粮情月报）",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary 缺少 %q:\n%s", want, summary)
		}
	}
	wantSources := []string{"粮情读数", "告警", "质检", "库存", "数量核查", "报表"}
	if !reflect.DeepEqual(sources, wantSources) {
		t.Fatalf("sources=%v, 期望 %v", sources, wantSources)
	}
}

// TestBuildFactsAllClosedAlarms 未闭环为 0 时给出「均已闭环」而不是 0 条未闭环。
func TestBuildFactsAllClosedAlarms(t *testing.T) {
	summary, sources := buildFacts(&facts{Alarms: []alarmRow{{Level: "high", Status: "resolved"}}})
	if !strings.Contains(summary, "均已闭环") {
		t.Fatalf("summary=%q", summary)
	}
	if !reflect.DeepEqual(sources, []string{"告警"}) {
		t.Fatalf("sources=%v", sources)
	}
}

// TestCollectReadsAllTables 验证上下文构建查询命中六张业务表，并把返回行填入快照。
// 查询在带租户的 context 下执行（tenantPlugin 会据此追加 tenant_id 条件）。
func TestCollectReadsAllTables(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("graincond").WillReturnRows(
		sqlmock.NewRows([]string{"id", "tenant_id", "warehouse", "metric", "value", "unit"}).
			AddRow(1, 1, "1号仓", "temperature", 22.5, "℃"))
	mock.ExpectQuery("alarm").WillReturnRows(
		sqlmock.NewRows([]string{"id", "tenant_id", "level", "status"}).AddRow(2, 1, "high", "open"))
	mock.ExpectQuery("quality").WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id"}))
	mock.ExpectQuery("stock").WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id"}))
	mock.ExpectQuery("quantity").WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id"}))
	mock.ExpectQuery("report").WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id"}))

	f, err := NewService(db).collect(tenant.With(context.Background(), 1))
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(f.Conds) != 1 || f.Conds[0].Warehouse != "1号仓" || f.Conds[0].Value != 22.5 {
		t.Fatalf("conds=%+v", f.Conds)
	}
	if len(f.Alarms) != 1 || f.Alarms[0].Level != "high" {
		t.Fatalf("alarms=%+v", f.Alarms)
	}
	if len(f.Quality) != 0 || len(f.Stocks) != 0 || len(f.Quantity) != 0 || len(f.Reports) != 0 {
		t.Fatalf("空表应为空切片: %+v", f)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCollectRequiresTenant 无租户时查询被 tenantPlugin 拒绝（宁可报错也不放行，防止跨租户读）。
func TestCollectRequiresTenant(t *testing.T) {
	db, _ := mockDB(t)
	if _, err := NewService(db).collect(context.Background()); err == nil {
		t.Fatal("无租户 context 应报错")
	}
}
