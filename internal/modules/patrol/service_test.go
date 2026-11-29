package patrol

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/pkg/idgen"
)

// TestMain 初始化雪花 ID 生成器（Create 时 BeforeCreate 需要）。
func TestMain(m *testing.M) {
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// mockDB 起一个基于 sqlmock 的 gorm DB（不连真实数据库，也未挂租户 scope 插件）。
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

func patrolCols() []string {
	return []string{"id", "tenant_id", "warehouse", "route", "assignee", "status", "scheduled_at", "started_at", "finished_at", "findings", "created_at", "updated_at"}
}

func itemCols() []string {
	return []string{"id", "tenant_id", "patrol_id", "point", "item", "result", "remark", "images", "created_at", "updated_at"}
}

var testTime = time.Date(2026, 3, 1, 8, 30, 0, 0, time.UTC)

// patrolRow 造一行 patrol 查询结果。
func patrolRow(id int64, status string) *sqlmock.Rows {
	return sqlmock.NewRows(patrolCols()).
		AddRow(id, 1, "1号平房仓", "东区路线", "张三", status, nil, nil, nil, "", testTime, testTime)
}

func ctx() context.Context { return tenant.With(context.Background(), 1) }

// TestListFiltersByStatus 列表同时按关键字与状态筛选。
func TestListFiltersByStatus(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `patrol`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))

	list, total, err := NewService(db).List(ctx(), ListQuery{Keyword: "1号", Status: StatusPending, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Status != StatusPending {
		t.Fatalf("list=%+v total=%d", list, total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestSaveCreateDefaultsPending 新增任务默认置为待执行。
func TestSaveCreateDefaultsPending(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Save(ctx(), 0, Form{Warehouse: "1号平房仓"})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if v.Status != StatusPending || v.ID == 0 || v.Warehouse != "1号平房仓" {
		t.Fatalf("view=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStartSetsInProgress pending 任务开始后置 in_progress 并写 started_at。
func TestStartSetsInProgress(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Start(ctx(), 101)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if v.Status != StatusInProgress || v.StartedAt == nil {
		t.Fatalf("view=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStartRejectsDone 已完成的任务不能再开始（400 + 固定文案）。
func TestStartRejectsDone(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusDone))

	_, err := NewService(db).Start(ctx(), 101)
	assertBadRequest(t, err)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFinishWritesItems 完成任务：写结论与 finished_at，并把随行检查项落 patrol_item。
func TestFinishWritesItems(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Finish(ctx(), 101, FinishForm{
		Findings: "一切正常",
		Items: []ItemForm{
			{Point: "仓房外观", Item: "仓顶无破损", Result: "normal"},
			{Point: "消防", Item: "灭火器压力正常", Result: "normal", Remark: "已核对有效期"},
		},
	})
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if v.Status != StatusDone || v.FinishedAt == nil || v.Findings != "一切正常" {
		t.Fatalf("view=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFinishAllowsPending（补录）：待执行任务可直接完成。
func TestFinishAllowsPending(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusPending))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `patrol`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Finish(ctx(), 101, FinishForm{Findings: "补录"})
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if v.Status != StatusDone {
		t.Fatalf("view=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestFinishRejectsDone 已完成的任务不能重复完成。
func TestFinishRejectsDone(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusDone))

	_, err := NewService(db).Finish(ctx(), 101, FinishForm{})
	assertBadRequest(t, err)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestReportInsertsItem 异常上报落一条 patrol_item，不改任务状态。
func TestReportInsertsItem(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `patrol_item`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	v, err := NewService(db).Report(ctx(), 101, ItemForm{Point: "虫害", Item: "发现活虫", Result: "abnormal", Remark: "3号仓东南角"})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if v.Point != "虫害" || string(v.Images) != "[]" {
		t.Fatalf("item=%+v", v)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestItemsListsByPatrol 明细列表按任务过滤。
func TestItemsListsByPatrol(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT \\* FROM `patrol`").WillReturnRows(patrolRow(101, StatusInProgress))
	mock.ExpectQuery("SELECT \\* FROM `patrol_item`").WillReturnRows(
		sqlmock.NewRows(itemCols()).
			AddRow(11, 1, 101, "仓房外观", "仓顶无破损", "normal", "", "[]", testTime, testTime).
			AddRow(12, 1, 101, "虫害", "发现活虫", "abnormal", "东南角", `["a.jpg"]`, testTime, testTime))

	items, err := NewService(db).Items(ctx(), 101)
	if err != nil {
		t.Fatalf("Items: %v", err)
	}
	if len(items) != 2 || items[1].Result != "abnormal" || string(items[1].Images) != `["a.jpg"]` {
		t.Fatalf("items=%+v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestTemplatesBuiltin 内置模板非空，且每个检查点都有检查项。
func TestTemplatesBuiltin(t *testing.T) {
	ts := templates()
	if len(ts) < 8 {
		t.Fatalf("模板数量过少: %d", len(ts))
	}
	for _, tp := range ts {
		if tp.Point == "" || len(tp.Items) == 0 {
			t.Fatalf("模板不完整: %+v", tp)
		}
	}
	// 返回的是副本：修改不污染内置模板。
	ts[0].Items[0] = "changed"
	if templates()[0].Items[0] == "changed" {
		t.Fatal("templates() 应返回副本")
	}
}

// TestIsValidStatus 状态判定。
func TestIsValidStatus(t *testing.T) {
	for _, s := range []string{StatusPending, StatusInProgress, StatusDone} {
		if !IsValidStatus(s) {
			t.Errorf("%q 应合法", s)
		}
	}
	for _, s := range []string{"", "finished", "PENDING"} {
		if IsValidStatus(s) {
			t.Errorf("%q 应非法", s)
		}
	}
}

// assertBadRequest 断言错误是 400 且带「状态不允许该操作」文案。
func assertBadRequest(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("期望报错，实际为 nil")
	}
	e, ok := err.(*response.Error)
	if !ok || e.Status != 400 {
		t.Fatalf("err=%v, 期望 400", err)
	}
	if e.Msg != "状态不允许该操作" {
		t.Fatalf("msg=%q", e.Msg)
	}
}
