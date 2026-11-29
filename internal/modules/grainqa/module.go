package grainqa

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/config"
	"nextgrain--git/core/middleware"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "grainqa" }

// 建表不用写代码：migrations/business/<引擎>/022_grainqa.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 grainqa:list / grainqa:edit / grainqa:delete。
// 除生成代码的 CRUD 外，另有 AI 粮情问答与自动报告处置建议：
//   - GET  /grainqa/status         AI 开关与模型（未启用也 200 + enabled=false）
//   - POST /grainqa/ask            AI 问答（限流 + 审计）
//   - POST /grainqa/report-advice  按周期生成处置建议（限流 + 审计）
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(newServiceWithAI(d.DB, newAIGateway(d.DB, depsConfig(d), depsLog(d))))

	r.GET("/grainqas", core.Perm("grainqa:list"), h.List)
	r.GET("/grainqas/:id", core.Perm("grainqa:list"), h.Get)
	r.POST("/grainqas", core.Perm("grainqa:edit"), h.Create)
	r.PUT("/grainqas/:id", core.Perm("grainqa:edit"), h.Update)
	r.DELETE("/grainqas/:id", core.Perm("grainqa:delete"), h.Delete)
	r.DELETE("/grainqas", core.Perm("grainqa:delete"), h.DeleteBatch)

	lim := qaRateLimit(d)
	r.GET("/grainqa/status", core.Perm("grainqa:list"), h.Status)
	r.POST("/grainqa/ask", core.Perm("grainqa:edit"), lim, audit.Wrap("粮情问答", "ask"), h.Ask)
	r.POST("/grainqa/report-advice", core.Perm("grainqa:edit"), lim, audit.Wrap("粮情问答", "advice"), h.ReportAdvice)
}

// depsConfig / depsLog 容忍 Deps 不完整（如路由注册测试只传 &core.Deps{}）。
func depsConfig(d *core.Deps) *config.Config {
	if d == nil {
		return nil
	}
	return d.Config
}

func depsLog(d *core.Deps) *zap.Logger {
	if d == nil {
		return nil
	}
	return d.Log
}

// qaRateLimit 给 ask / report-advice 加限流。限流的规则表里没有 grainqa 这一档，故复用 ai 规则的额度，
// 但用独立 scope "grainqa" 计数，避免与 /ai/* 的额度互相挤占；规则未启用或 Deps 不完整时为直通中间件。
func qaRateLimit(d *core.Deps) gin.HandlerFunc {
	if d == nil || d.Config == nil {
		return func(c *gin.Context) { c.Next() }
	}
	rule := d.Config.RateLimit.Rule("ai")
	return middleware.RateLimit(d.Cache, d.Log, "grainqa", middleware.ByUser(), rule.Limit, rule.Window)
}
