// Package scheduler 是「定时调度」的宿主模块：框架没有定时器，本模块在每次启动时读取
// sys_setting(section=scheduler) 的配置，并启动用户区自研调度器（internal/x/scheduler），把
// 「到期任务下发」「失败报文重试」这两件原本只能手点的事真正按间隔自动跑起来。
//
// 本模块无业务表、无接口、无同名前端页面（作为「菜单宿主 / 调度宿主」豁免
// 「模块必须有同名页面」门禁，见 internal/selfcheck 的 menuHostModules 与 doc.go）。
// 调度任务的定义由被调模块提供（control.SchedulerTask / regreport.SchedulerTask），逻辑单一来源。
package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/modules/control"
	"nextgrain--git/internal/modules/regreport"
	xsched "nextgrain--git/internal/x/scheduler"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

// Name 返回全局唯一模块名（框架内置模块无同名 scheduler，故直接用 scheduler）。
func (module) Name() string { return "scheduler" }

// Register 本模块没有后端接口：不注册任何路由；只登记进程退出时取消调度器 context（优雅退出）。
func (module) Register(_ *gin.RouterGroup, d *core.Deps) {
	d.OnClose(func() { cancel() })
}

// 默认值：sys_setting 未配置 / 配置非法时回落（enabled=true、control 5 分钟、regreport 10 分钟）。
const (
	defaultEnabled     = true
	defaultControlSecs = 300 // 5 分钟
	defaultRetrySecs   = 600 // 10 分钟
)

// 框架启动钩子 SeedOnStartup 只拿到 db、拿不到框架 logger，故调度器用 Go 标准 slog 输出到 stderr。
var (
	logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cancel = func() {} // SeedOnStartup 启动时替换为真实的 context 取消函数

	startupOnce sync.Once
)

// SeedOnStartup 每次启动运行（框架允许的用户区启动钩子）：读配置 -> 注册任务 -> 启动调度器。
// 通过包级 sync.Once 保证进程内只装配一次（调度器 Start 自身也幂等）。
func (module) SeedOnStartup(db *gorm.DB) error {
	var startErr error
	startupOnce.Do(func() {
		opts := loadOptions(db)
		if !opts.Enabled {
			logger.Info("scheduler: disabled by sys_setting(scheduler)")
			return
		}
		xsched.Register(control.SchedulerTask())
		xsched.Register(regreport.SchedulerTask())
		ctx, ctxCancel := context.WithCancel(context.Background())
		cancel = ctxCancel
		if err := xsched.Start(ctx, db, logger, opts); err != nil {
			ctxCancel()
			startErr = err
		}
	})
	return startErr
}

// loadOptions 读 sys_setting(section=scheduler) 回落默认值。键：enabled / control_dispatch_seconds /
// regreport_retry_seconds。读到非法值用默认值并记 warn。sys_setting 是平台级表，用 tenant.Skip 跳过租户隔离。
func loadOptions(db *gorm.DB) xsched.Options {
	opts := xsched.Options{
		Enabled: defaultEnabled,
		Overrides: map[string]time.Duration{
			control.DispatchTaskName: defaultControlSecs * time.Second,
			regreport.RetryTaskName:  defaultRetrySecs * time.Second,
		},
	}
	var rows []string
	err := db.WithContext(tenant.Skip(context.Background())).
		Table("sys_setting").Where("section = ?", "scheduler").Limit(1).Pluck("content", &rows).Error
	if err != nil {
		logger.Warn("scheduler: read sys_setting failed, using defaults", "error", err.Error())
		return opts
	}
	if len(rows) == 0 {
		return opts
	}
	var m map[string]any
	if json.Unmarshal([]byte(rows[0]), &m) != nil {
		logger.Warn("scheduler: sys_setting(scheduler) content invalid, using defaults")
		return opts
	}
	opts.Enabled = boolSetting(m, "enabled", defaultEnabled)
	opts.Overrides[control.DispatchTaskName] = secondsSetting(m, "control_dispatch_seconds", defaultControlSecs)
	opts.Overrides[regreport.RetryTaskName] = secondsSetting(m, "regreport_retry_seconds", defaultRetrySecs)
	return opts
}

// boolSetting 取布尔配置；缺失或类型不符时回落默认值（不符记 warn）。
func boolSetting(m map[string]any, key string, def bool) bool {
	v, ok := m[key]
	if !ok {
		return def
	}
	b, ok := v.(bool)
	if !ok {
		logger.Warn("scheduler: setting is not a bool, using default", "key", key, "value", fmt.Sprint(v))
		return def
	}
	return b
}

// secondsSetting 取「秒」为单位的正数配置并转成 time.Duration；缺失 / 非法（非正数、类型不符）时回落默认值。
func secondsSetting(m map[string]any, key string, defSeconds int) time.Duration {
	def := time.Duration(defSeconds) * time.Second
	v, ok := m[key]
	if !ok {
		return def
	}
	secs, ok := toSeconds(v)
	if !ok || secs <= 0 {
		logger.Warn("scheduler: setting is not a positive number of seconds, using default",
			"key", key, "value", fmt.Sprint(v))
		return def
	}
	return time.Duration(secs) * time.Second
}

// toSeconds 把 JSON 解出的值（float64 / json.Number / 字符串 / 整数）转成秒数。
func toSeconds(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}
