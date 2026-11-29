package regreport

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/job"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "regreport" }

// 建表不用写代码：migrations/business/<引擎>/015_regreport.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 regreport:list / regreport:edit / regreport:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register("regreport.retry", svc.RetryJob) // 失败重试队列处理器：注册只需这一行
	r.GET("/regreports", core.Perm("regreport:list"), h.List)
	r.GET("/regreports/uploaders", core.Perm("regreport:list"), h.Uploaders)
	// 上报接口目录（内置只读）：静态段须先于 /regreports/:id 注册，避免被 :id 吞掉。
	r.GET("/regreports/interfaces", core.Perm("regreport:list"), h.Interfaces)
	r.GET("/regreports/interfaces/validate-rules", core.Perm("regreport:list"), h.ValidateRules)
	r.GET("/regreports/interfaces/:number/template", core.Perm("regreport:list"), h.InterfaceTemplate)
	r.POST("/regreports/interfaces/:number/validate", core.Perm("regreport:list"), h.Validate)
	r.GET("/regreports/:id", core.Perm("regreport:list"), h.Get)
	r.POST("/regreports", core.Perm("regreport:edit"), audit.Wrap("监管上报", "create"), h.Create)
	r.POST("/regreports/:id/send", core.Perm("regreport:send"), audit.Wrap("监管上报", "send"), h.Send)
	r.POST("/regreports/:id/retry", core.Perm("regreport:edit"), audit.Wrap("监管上报", "retry"), h.Retry)
	r.PUT("/regreports/:id", core.Perm("regreport:edit"), audit.Wrap("监管上报", "update"), h.Update)
	r.DELETE("/regreports/:id", core.Perm("regreport:delete"), audit.Wrap("监管上报", "delete"), h.Delete)
	r.DELETE("/regreports", core.Perm("regreport:delete"), audit.Wrap("监管上报", "delete"), h.DeleteBatch)
}
