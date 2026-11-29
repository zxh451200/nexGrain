// Package scheduler 是用户区自研的「按间隔触发」调度器：框架没有定时器，业务若需要
// 「到点自动跑」的能力，由本包提供（不改框架区）。它与框架 core/job 互补 —— core/job 是
// 「异步任务注册表 + 持久化队列」（谁触发、跑什么），本包只负责「按时间触发」（何时触发）。
//
// 用法（调度宿主模块在 SeedOnStartup 里装配，见 internal/modules/scheduler）：
//
//	scheduler.Register(control.SchedulerTask())
//	scheduler.Register(regreport.SchedulerTask())
//	_ = scheduler.Start(ctx, db, logger, scheduler.Options{Enabled: true})
//
// 多实例安全：每个任务每轮先抢一条单行租约（见 lease.go），抢到才执行，因此同一任务同一时刻
// 只有一个实例在跑；P0 单机也走同一条路径。每个任务一个 goroutine，首次抖动避免同时打库。
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// Task 是一个可由调度器按间隔触发的任务。
type Task struct {
	// Name 全局唯一（同时是租约表主键与 Options.Overrides 的键）。
	Name string
	// Every 是默认间隔；可被 Options.Overrides 覆盖。
	Every time.Duration
	// Run 是执行体，返回一句摘要（写日志用）与错误。
	Run func(ctx context.Context, db *gorm.DB) (string, error)
}

// Options 控制调度器的启动。
type Options struct {
	// Enabled 为 false 时不启动任何任务。
	Enabled bool
	// Overrides 按任务名覆盖间隔（值大于 0 才生效）。
	Overrides map[string]time.Duration
}

// -------- 任务注册表 --------

var (
	regMu sync.Mutex
	tasks = map[string]Task{}
)

// Register 注册一个任务：名称为空 / 间隔非正 / Run 为空 / 重名都会 panic（重名报错、不做静默去重）。
func Register(t Task) {
	if t.Name == "" {
		panic("scheduler: task name must not be empty")
	}
	if t.Every <= 0 {
		panic("scheduler: task " + t.Name + ": Every must be positive")
	}
	if t.Run == nil {
		panic("scheduler: task " + t.Name + ": Run must not be nil")
	}
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := tasks[t.Name]; dup {
		panic("scheduler: duplicate task " + t.Name)
	}
	tasks[t.Name] = t
}

// Registered 返回已注册任务名（升序）。
func Registered() []string {
	regMu.Lock()
	defer regMu.Unlock()
	out := make([]string, 0, len(tasks))
	for name := range tasks {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// -------- 运行状态（Start 幂等，便于自检） --------

var (
	startOnce sync.Once
	stateMu   sync.Mutex
	running   []string
	startErr  error
)

// Running 返回当前已启动的任务名（升序）；未启动 / 被禁用时为空。
func Running() []string {
	stateMu.Lock()
	defer stateMu.Unlock()
	return append([]string(nil), running...)
}

// -------- 可注入钩子（测试用；生产走默认实现） --------

var (
	nowFunc     = time.Now
	firstDelay  = defaultFirstDelay
	leaseTTLFor = defaultLeaseTTL
	ownerID     = defaultOwnerID
)

// defaultFirstDelay 计算首次执行前的抖动：取 [0, every) 内的随机值，避免多实例同时打库。
func defaultFirstDelay(every time.Duration) time.Duration {
	if every <= 0 {
		return 0
	}
	return time.Duration(rand.Int63n(int64(every)))
}

// defaultLeaseTTL 计算租约有效期：取 2 倍间隔、至少 1 分钟，保证一次执行期间租约不被抢走。
func defaultLeaseTTL(every time.Duration) time.Duration {
	ttl := every * 2
	if ttl < time.Minute {
		ttl = time.Minute
	}
	return ttl
}

// defaultOwnerID 返回本实例的租约持有者标识（主机名 + 进程号 + 随机数）。
func defaultOwnerID() string {
	host, _ := os.Hostname()
	if host == "" {
		host = "unknown"
	}
	return fmt.Sprintf("%s-%d-%d", host, os.Getpid(), rand.Int63())
}

// Start 启动全部已注册任务。同一进程内重复调用只启动一次（sync.Once）：每个任务一个 goroutine，
// 首次抖动 -> 之后按间隔触发；每轮先抢租约再执行；ctx.Done() 时优雅退出。
func Start(ctx context.Context, db *gorm.DB, log *slog.Logger, opts Options) error {
	if db == nil {
		return errors.New("scheduler: nil db")
	}
	if log == nil {
		log = slog.Default()
	}
	startOnce.Do(func() {
		if !opts.Enabled {
			log.Info("scheduler: disabled, not starting")
			return
		}
		plan := resolve(opts)
		if len(plan) == 0 {
			log.Warn("scheduler: enabled but no task registered")
			return
		}
		names := planNames(plan)
		if err := ensureTasks(db, names); err != nil {
			startErr = fmt.Errorf("scheduler: prepare lease rows: %w", err)
			log.Error("scheduler: prepare lease rows failed", slog.String("error", startErr.Error()))
			return
		}
		owner := ownerID()
		stateMu.Lock()
		running = names
		stateMu.Unlock()
		for _, t := range plan {
			go loop(ctx, db, log, t, owner)
		}
		log.Info("scheduler: started", slog.String("tasks", strings.Join(names, ",")), slog.String("owner", owner))
	})
	return startErr
}

// resolve 把注册表按 Overrides 解析成最终计划（按任务名升序，启动顺序确定）。
func resolve(opts Options) []Task {
	regMu.Lock()
	defer regMu.Unlock()
	plan := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		if d, ok := opts.Overrides[t.Name]; ok && d > 0 {
			t.Every = d
		}
		plan = append(plan, t)
	}
	sort.Slice(plan, func(i, j int) bool { return plan[i].Name < plan[j].Name })
	return plan
}

func planNames(plan []Task) []string {
	out := make([]string, 0, len(plan))
	for _, t := range plan {
		out = append(out, t.Name)
	}
	return out
}

// loop 是单个任务的事件循环：首次抖动后执行一轮，之后按 Every 间隔循环，直到 ctx 结束。
func loop(ctx context.Context, db *gorm.DB, log *slog.Logger, task Task, owner string) {
	timer := time.NewTimer(firstDelay(task.Every))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Info("scheduler: task stopped", slog.String("task", task.Name))
			return
		case <-timer.C:
			runOnce(ctx, db, log, task, owner)
			timer.Reset(task.Every)
		}
	}
}

// runOnce 执行一轮：抢租约 -> 执行 -> 释放。抢不到租约（被其它实例持有）时跳过、不执行。
// 返回本轮是否真正执行了任务（供测试断言）。
func runOnce(ctx context.Context, db *gorm.DB, log *slog.Logger, task Task, owner string) bool {
	acquired, err := Acquire(db, task.Name, owner, leaseTTLFor(task.Every))
	if err != nil {
		log.Error("scheduler: acquire lease failed",
			slog.String("task", task.Name), slog.String("error", err.Error()))
		return false
	}
	if !acquired {
		log.Debug("scheduler: lease held elsewhere, skip", slog.String("task", task.Name))
		return false
	}
	defer func() {
		if rerr := Release(db, task.Name, owner); rerr != nil {
			log.Warn("scheduler: release lease failed",
				slog.String("task", task.Name), slog.String("error", rerr.Error()))
		}
	}()
	begin := nowFunc()
	summary, runErr := safeRun(ctx, task, db)
	elapsed := nowFunc().Sub(begin)
	attrs := []any{slog.String("task", task.Name), slog.Duration("duration", elapsed)}
	if runErr != nil {
		log.Error("scheduler: task failed", append(attrs, slog.String("error", runErr.Error()))...)
		return true
	}
	log.Info("scheduler: task done", append(attrs, slog.String("summary", summary))...)
	return true
}

// safeRun 执行任务并把 panic 转成错误：一个任务 panic 不影响其它任务与进程。
func safeRun(ctx context.Context, task Task, db *gorm.DB) (summary string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("scheduler: task %s panicked: %v", task.Name, r)
		}
	}()
	return task.Run(ctx, db)
}

// resetForTest 复位注册表、运行状态与钩子（仅测试用；生产代码不调用）。
func resetForTest() {
	regMu.Lock()
	tasks = map[string]Task{}
	regMu.Unlock()
	stateMu.Lock()
	running = nil
	stateMu.Unlock()
	startOnce = sync.Once{}
	startErr = nil
	nowFunc = time.Now
	firstDelay = defaultFirstDelay
	leaseTTLFor = defaultLeaseTTL
	ownerID = defaultOwnerID
}
