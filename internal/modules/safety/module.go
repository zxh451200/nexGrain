package safety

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

func (module) Name() string { return "safety" }

// 建表不用写代码：migrations/business/<引擎>/013_safety.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 safety:list / safety:edit / safety:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeSafetyExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/safeties", core.Perm("safety:list"), h.List)
	r.GET("/safeties/:id", core.Perm("safety:list"), h.Get)
	r.POST("/safeties", core.Perm("safety:edit"), audit.Wrap("安全生产", "create"), h.Create)
	r.PUT("/safeties/:id", core.Perm("safety:edit"), audit.Wrap("安全生产", "update"), h.Update)
	r.DELETE("/safeties/:id", core.Perm("safety:delete"), audit.Wrap("安全生产", "delete"), h.Delete)
	r.DELETE("/safeties", core.Perm("safety:delete"), audit.Wrap("安全生产", "delete"), h.DeleteBatch)
	r.POST("/safeties/:id/close", core.Perm("safety:edit"), audit.Wrap("安全生产", "update"), h.Close)
	r.POST("/safeties/:id/approve", core.Perm("safety:edit"), audit.Wrap("安全生产", "update"), h.Approve)
	r.GET("/safeties/:id/hazards", core.Perm("safety:list"), h.HazardList)
	r.POST("/safeties/:id/hazards", core.Perm("safety:edit"), audit.Wrap("安全生产", "create"), h.HazardCreate)
	r.POST("/safeties/:id/hazards/:hid/status", core.Perm("safety:edit"), audit.Wrap("安全生产", "update"), h.HazardStatus)
	r.POST("/safeties/export-async", core.Perm("safety:edit"), audit.Wrap("安全生产", "export"), h.CreateExport)
}
