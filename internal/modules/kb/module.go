package kb

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/config"
	"nextgrain--git/core/middleware"
	"nextgrain--git/internal/x/aigate"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "kb" }

// 建表不用写代码：migrations/business/<引擎>/024_kb.sql、025_kb_chunk.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 kb:list / kb:edit / kb:delete。
// 除生成代码的 CRUD 外，另有领域知识库智能体能力：
//   - GET  /kb/status         AI 开关、模型与文档 / 片段数量（未启用也 200 + enabled=false）
//   - POST /kb/ask            知识库问答：检索命中 + AI 作答（限流 + 审计）
//   - POST /kb/reindex        重建索引（docId 可选，缺省为全量）（审计）
//   - POST /kb/seed-standards 写入内置标准摘录（幂等）（审计）
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(newServiceWithAI(d.DB, aigate.New(d.DB, depsConfig(d), depsLog(d))))

	r.GET("/kbs", core.Perm("kb:list"), h.List)
	r.GET("/kbs/:id", core.Perm("kb:list"), h.Get)
	r.POST("/kbs", core.Perm("kb:edit"), h.Create)
	r.PUT("/kbs/:id", core.Perm("kb:edit"), h.Update)
	r.DELETE("/kbs/:id", core.Perm("kb:delete"), h.Delete)
	r.DELETE("/kbs", core.Perm("kb:delete"), h.DeleteBatch)

	lim := kbRateLimit(d)
	r.GET("/kb/status", core.Perm("kb:list"), h.Status)
	r.POST("/kb/ask", core.Perm("kb:list"), lim, audit.Wrap("知识库", "ask"), h.Ask)
	r.POST("/kb/reindex", core.Perm("kb:edit"), audit.Wrap("知识库", "reindex"), h.Reindex)
	r.POST("/kb/seed-standards", core.Perm("kb:edit"), audit.Wrap("知识库", "seed"), h.SeedStandards)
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

// kbRateLimit 给 /kb/ask 加限流。限流规则表里没有 kb 这一档，故复用 ai 规则的额度，
// 但用独立 scope "kb" 计数，避免与 /ai/*、/grainqa/* 的额度互相挤占；
// 规则未启用或 Deps 不完整时为直通中间件。
func kbRateLimit(d *core.Deps) gin.HandlerFunc {
	if d == nil || d.Config == nil {
		return func(c *gin.Context) { c.Next() }
	}
	rule := d.Config.RateLimit.Rule("ai")
	return middleware.RateLimit(d.Cache, d.Log, "kb", middleware.ByUser(), rule.Limit, rule.Window)
}
