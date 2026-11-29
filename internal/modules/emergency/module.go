package emergency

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

func (module) Name() string { return "emergency" }

// 建表不用写代码：migrations/business/<引擎>/037_emergency.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 emergency:list / emergency:edit / emergency:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeEmergencyExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/emergencies", core.Perm("emergency:list"), h.List)
	r.GET("/emergencies/:id", core.Perm("emergency:list"), h.Get)
	r.POST("/emergencies/export-async", core.Perm("emergency:edit"), audit.Wrap("应急培训", "export"), h.CreateExport)
	r.POST("/emergencies/:id/complete", core.Perm("emergency:edit"), audit.Wrap("应急培训", "complete"), h.Complete)
	r.POST("/emergencies", core.Perm("emergency:edit"), audit.Wrap("应急培训", "create"), h.Create)
	r.PUT("/emergencies/:id", core.Perm("emergency:edit"), audit.Wrap("应急培训", "update"), h.Update)
	r.DELETE("/emergencies/:id", core.Perm("emergency:delete"), audit.Wrap("应急培训", "delete"), h.Delete)
	r.DELETE("/emergencies", core.Perm("emergency:delete"), audit.Wrap("应急培训", "delete"), h.DeleteBatch)
}
