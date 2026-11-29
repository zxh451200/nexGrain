package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
)

// 本文件为「再提升覆盖率」补充的纯测试：只覆盖既有实现的分支，不改任何生产代码，
// 复用同包 scheduler_test.go 里的 mockDB / setupTest / expectAcquire / expectRelease / testTime。

func covNoop(context.Context, *gorm.DB) (string, error) { return "", nil }

// TestCovRegisterRejectsInvalid 覆盖 Register 的三条前置校验：空名 / 非正间隔 / 空 Run 均 panic。
func TestCovRegisterRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		task Task
	}{
		{"empty-name", Task{Name: "", Every: time.Minute, Run: covNoop}},
		{"non-positive-every", Task{Name: "bad-every", Every: 0, Run: covNoop}},
		{"nil-run", Task{Name: "nil-run", Every: time.Minute, Run: nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetForTest()
			defer func() {
				if recover() == nil {
					t.Fatalf("Register(%+v) 应 panic", tc.task)
				}
			}()
			Register(tc.task)
		})
	}
}

// TestCovRegisteredSorted 覆盖 Registered：登记后按名升序返回。
func TestCovRegisteredSorted(t *testing.T) {
	resetForTest()
	Register(Task{Name: "zeta", Every: time.Minute, Run: covNoop})
	Register(Task{Name: "alpha", Every: time.Minute, Run: covNoop})
	got := Registered()
	if len(got) != 2 || got[0] != "alpha" || got[1] != "zeta" {
		t.Fatalf("Registered()=%v，应为 [alpha zeta]", got)
	}
}

// TestCovResolveAppliesOverrides 覆盖 resolve：Overrides 生效、按名升序，非正 override 忽略。
func TestCovResolveAppliesOverrides(t *testing.T) {
	resetForTest()
	Register(Task{Name: "b", Every: 5 * time.Minute, Run: covNoop})
	Register(Task{Name: "a", Every: 10 * time.Minute, Run: covNoop})
	plan := resolve(Options{Overrides: map[string]time.Duration{"a": time.Second, "b": 0}})
	if len(plan) != 2 || plan[0].Name != "a" || plan[1].Name != "b" {
		t.Fatalf("plan 顺序错: %+v", plan)
	}
	if plan[0].Every != time.Second {
		t.Fatalf("a 应被覆盖为 1s，实际 %v", plan[0].Every)
	}
	if plan[1].Every != 5*time.Minute {
		t.Fatalf("b 的非正 override 应忽略，实际 %v", plan[1].Every)
	}
}

// TestCovDefaultFirstDelayBounds 覆盖 defaultFirstDelay 的非正与正分支（含 [0, every) 边界）。
func TestCovDefaultFirstDelayBounds(t *testing.T) {
	for _, e := range []time.Duration{0, -time.Second} {
		if got := defaultFirstDelay(e); got != 0 {
			t.Fatalf("defaultFirstDelay(%v)=%v，应为 0", e, got)
		}
	}
	for i := 0; i < 100; i++ {
		if got := defaultFirstDelay(time.Minute); got < 0 || got >= time.Minute {
			t.Fatalf("defaultFirstDelay 应落在 [0, every)，实际 %v", got)
		}
	}
}

// TestCovDefaultLeaseTTL 覆盖 defaultLeaseTTL 的下限分支与 2 倍分支。
func TestCovDefaultLeaseTTL(t *testing.T) {
	if got := defaultLeaseTTL(10 * time.Second); got != time.Minute {
		t.Fatalf("小额间隔应取 1m 下限，实际 %v", got)
	}
	if got := defaultLeaseTTL(5 * time.Minute); got != 10*time.Minute {
		t.Fatalf("大额间隔应取 2 倍，实际 %v", got)
	}
}

// TestCovDefaultOwnerIDNonEmpty 覆盖 defaultOwnerID：返回非空标识。
func TestCovDefaultOwnerIDNonEmpty(t *testing.T) {
	if id := defaultOwnerID(); id == "" {
		t.Fatal("owner id 不应为空")
	}
}

// TestCovStartNilDB Start 传入 nil DB 直接报错（不消费 startOnce）。
func TestCovStartNilDB(t *testing.T) {
	resetForTest()
	if err := Start(context.Background(), nil, nil, Options{Enabled: true}); err == nil {
		t.Fatal("nil db 应返回错误")
	}
}

// TestCovStartNilLoggerNoTask 覆盖 log==nil 兜底 + 「启用但无任务」：不启动、不报错、无 SQL。
func TestCovStartNilLoggerNoTask(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	if err := Start(context.Background(), db, nil, Options{Enabled: true}); err != nil {
		t.Fatalf("无任务不应报错: %v", err)
	}
	if got := Running(); len(got) != 0 {
		t.Fatalf("无任务时 Running()=%v，应为空", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovStartEnsureTasksError 预置租约行失败：Start 返回错误且 Running 为空。
func TestCovStartEnsureTasksError(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	firstDelay = func(time.Duration) time.Duration { return time.Hour }
	Register(Task{Name: "x", Every: time.Minute, Run: covNoop})
	mock.ExpectExec("INSERT INTO").WillReturnError(errors.New("boom"))
	if err := Start(context.Background(), db, slog.Default(), Options{Enabled: true}); err == nil {
		t.Fatal("预置租约失败应返回错误")
	}
	if got := Running(); len(got) != 0 {
		t.Fatalf("失败时 Running()=%v，应为空", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovLoopStopsOnContextCancel 覆盖 loop 的 ctx.Done() 分支：已取消上下文 + 长首抖 -> 立即优雅退出。
func TestCovLoopStopsOnContextCancel(t *testing.T) {
	db, _ := mockDB(t)
	setupTest(t)
	firstDelay = func(time.Duration) time.Duration { return time.Hour }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		loop(ctx, db, slog.Default(), Task{Name: "l", Every: time.Minute, Run: covNoop}, "o")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("loop 应在 ctx 取消后退出")
	}
}

// TestCovRunOnceAcquireError 抢约返回错误：不执行任务、返回 false。
func TestCovRunOnceAcquireError(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	var calls int32
	mock.ExpectExec(regexp.QuoteMeta(acquireSQL)).WillReturnError(errors.New("db down"))
	task := Task{Name: "e", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) {
		atomic.AddInt32(&calls, 1)
		return "", nil
	}}
	if ran := runOnce(context.Background(), db, slog.Default(), task, "o"); ran {
		t.Fatal("抢约失败不应执行")
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("抢约失败不应执行任务")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovRunOnceReleaseError 释放租约失败只告警：任务仍算执行过（runOnce 返回 true）。
func TestCovRunOnceReleaseError(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	expectAcquire(mock, 1)
	mock.ExpectExec(regexp.QuoteMeta(releaseSQL)).WillReturnError(errors.New("release boom"))
	task := Task{Name: "r", Every: time.Minute, Run: func(context.Context, *gorm.DB) (string, error) { return "ok", nil }}
	if ran := runOnce(context.Background(), db, slog.Default(), task, "o"); !ran {
		t.Fatal("释放失败不影响执行结果")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovAcquireExecError Acquire 的 Exec 报错时返回 (false, err)。
func TestCovAcquireExecError(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	mock.ExpectExec(regexp.QuoteMeta(acquireSQL)).WillReturnError(errors.New("boom"))
	ok, err := Acquire(db, "t", "o", time.Minute)
	if ok || err == nil {
		t.Fatalf("Acquire=(%v,%v) 应为 (false, err)", ok, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovEnsureTasksEmptyNoop 空任务列表：ensureTasks 直接返回、不产生任何 SQL。
func TestCovEnsureTasksEmptyNoop(t *testing.T) {
	db, mock := mockDB(t)
	if err := ensureTasks(db, nil); err != nil {
		t.Fatalf("空列表应直接返回: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestCovLoopRunsThenStops 覆盖 loop 的 timer.C 分支：首抖到期执行一轮，随后 ctx 取消退出。
func TestCovLoopRunsThenStops(t *testing.T) {
	db, mock := mockDB(t)
	setupTest(t)
	firstDelay = func(time.Duration) time.Duration { return time.Millisecond }
	var calls int32
	task := Task{Name: "tick", Every: time.Hour, Run: func(context.Context, *gorm.DB) (string, error) {
		atomic.AddInt32(&calls, 1)
		return "ok", nil
	}}
	expectAcquire(mock, 1)
	expectRelease(mock)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		loop(ctx, db, slog.Default(), task, "o")
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&calls) == 0 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("loop 未在 ctx 取消后退出")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("应恰好执行 1 轮，实际 %d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
