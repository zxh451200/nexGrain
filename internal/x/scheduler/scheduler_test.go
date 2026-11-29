package scheduler

import (
	"context"
	"database/sql/driver"
	"log/slog"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var testTime = time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)

// mockDB 起一个基于 sqlmock 的 gorm DB（与其它模块的单测同一套路：不连真实库、跳过默认事务）。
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

// setupTest 复位包级状态并把 nowFunc 固定到 testTime，保证断言确定。
func setupTest(t *testing.T) {
	t.Helper()
	resetForTest()
	nowFunc = func() time.Time { return testTime }
}

// expectLock 预置「抢到租约」的 UPDATE（影响行数 1）。
func expectAcquire(mock sqlmock.Sqlmock, rows int64) {
	mock.ExpectExec(regexp.QuoteMeta(acquireSQL)).WillReturnResult(sqlmock.NewResult(0, rows))
}

// expectRelease 预置「释放租约」的 UPDATE。
func expectRelease(mock sqlmock.Sqlmock) {
	mock.ExpectExec(regexp.QuoteMeta(releaseSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
}

// TestRunOnceAcquiresAndRuns 抢到租约 -> 执行任务 -> 释放租约。
func TestRunOnceAcquiresAndRuns(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	var calls int32
	task := Task{Name: "t1", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		atomic.AddInt32(&calls, 1)
		return "ok", nil
	}}
	expectAcquire(mock, 1)
	expectRelease(mock)
	if ran := runOnce(context.Background(), db, slog.Default(), task, "owner-1"); !ran {
		t.Fatal("应抢到租约并执行")
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("任务应恰好执行一次，实际 %d", calls)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRunOnceSkipsWhenLeaseHeld 租约被他人持有（UPDATE 影响 0 行）-> 跳过、不执行、不释放。
func TestRunOnceSkipsWhenLeaseHeld(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	var calls int32
	task := Task{Name: "t2", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		atomic.AddInt32(&calls, 1)
		return "", nil
	}}
	expectAcquire(mock, 0)
	if ran := runOnce(context.Background(), db, slog.Default(), task, "owner-1"); ran {
		t.Fatal("租约被他人持有应跳过")
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("跳过时不应执行任务")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestPanicTaskDoesNotAffectOthers 任务 panic 被安全捕获：既不影响本任务所在循环，也不影响其它任务/进程。
func TestPanicTaskDoesNotAffectOthers(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	panicky := Task{Name: "boom", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		panic("kaboom")
	}}
	// panic 任务：照常抢租约、执行（内层捕获）、释放，runOnce 仍返回「执行过」。
	expectAcquire(mock, 1)
	expectRelease(mock)
	if ran := runOnce(context.Background(), db, slog.Default(), panicky, "o"); !ran {
		t.Fatal("panic 任务也应走完抢约 / 释放路径")
	}
	// safeRun 直接把 panic 转成错误（不向上抛）。
	if _, err := safeRun(context.Background(), panicky, db); err == nil {
		t.Fatal("safeRun 应把 panic 转为错误")
	}
	// 紧随其后的正常任务不受影响。
	var ok int32
	good := Task{Name: "good", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		atomic.AddInt32(&ok, 1)
		return "ok", nil
	}}
	expectAcquire(mock, 1)
	expectRelease(mock)
	if ran := runOnce(context.Background(), db, slog.Default(), good, "o"); !ran {
		t.Fatal("panic 之后的正常任务仍应执行")
	}
	if atomic.LoadInt32(&ok) != 1 {
		t.Fatal("panic 不应影响其它任务")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestStartIsIdempotent 同进程重复调用 Start 只启动一次：Running() 不重复，租约行也只预置一次。
func TestStartIsIdempotent(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	firstDelay = func(time.Duration) time.Duration { return time.Hour } // 首轮不执行，只验证「启动一次」
	Register(Task{Name: "t", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		return "", nil
	}})
	mock.ExpectExec("INSERT INTO").WillReturnResult(sqlmock.NewResult(0, 1))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := Start(ctx, db, slog.Default(), Options{Enabled: true}); err != nil {
		t.Fatalf("首次 Start: %v", err)
	}
	if err := Start(ctx, db, slog.Default(), Options{Enabled: true}); err != nil {
		t.Fatalf("重复 Start 应幂等: %v", err)
	}
	if got := Running(); len(got) != 1 || got[0] != "t" {
		t.Fatalf("Running() = %v，应为 [t]", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestDisabledDoesNotRun 禁用（Enabled=false）时不启动任何任务、不做任何库操作。
func TestDisabledDoesNotRun(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	var calls int32
	Register(Task{Name: "t", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		atomic.AddInt32(&calls, 1)
		return "", nil
	}})
	if err := Start(context.Background(), db, slog.Default(), Options{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if got := Running(); len(got) != 0 {
		t.Fatalf("禁用时不应有运行中的任务: %v", got)
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("禁用时不应执行任务")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// argCapture 捕获实际传入的 SQL 参数（用于断言租约有效期）。
type argCapture struct{ v driver.Value }

func (a *argCapture) Match(v driver.Value) bool { a.v = v; return true }

// TestAcquireSetsLeaseDeadline 抢租约的 UPDATE 把 locked_until 置为 now + ttl（租约有效期生效）。
// 反证：把 ttl 临时设为 0，locked_until 即等于 now（锁瞬间过期，多实例互斥失效）——见 docs-biz/16 与汇报。
func TestAcquireSetsLeaseDeadline(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	const ttl = 90 * time.Second
	until := &argCapture{}
	mock.ExpectExec(regexp.QuoteMeta(acquireSQL)).
		WithArgs("o", until, sqlmock.AnyArg(), "t", "o", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	ok, err := Acquire(db, "t", "o", ttl)
	if err != nil || !ok {
		t.Fatalf("Acquire = (%v, %v)", ok, err)
	}
	got, isTime := until.v.(time.Time)
	if !isTime || !got.Equal(testTime.Add(ttl)) {
		t.Fatalf("locked_until = %v，应为 %v", until.v, testTime.Add(ttl))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestRegisterPanicsOnDuplicate 重名注册 panic（去重报错，不静默覆盖）。
func TestRegisterPanicsOnDuplicate(t *testing.T) {
	resetForTest()
	noop := func(context.Context, *gorm.DB) (string, error) { return "", nil }
	Register(Task{Name: "dup", Every: time.Minute, Run: noop})
	defer func() {
		if recover() == nil {
			t.Fatal("重名注册应 panic")
		}
	}()
	Register(Task{Name: "dup", Every: time.Minute, Run: noop})
}
