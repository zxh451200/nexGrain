package energy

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

func (module) Name() string { return "energy" }

// 建表不用写代码：migrations/business/<引擎>/023_energy.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 energy:list / energy:edit / energy:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeEnergyExport, svc.ExportJob) // 异步导出：处理器注册只需这一行

	r.GET("/energies", core.Perm("energy:list"), h.List)
	r.GET("/energies/summary", core.Perm("energy:list"), h.Summary)
	r.GET("/energies/:id", core.Perm("energy:list"), h.Get)
	r.POST("/energies", core.Perm("energy:edit"), audit.Wrap("能耗碳排", "create"), h.Create)
	r.PUT("/energies/:id", core.Perm("energy:edit"), audit.Wrap("能耗碳排", "update"), h.Update)
	r.DELETE("/energies/:id", core.Perm("energy:delete"), audit.Wrap("能耗碳排", "delete"), h.Delete)
	r.DELETE("/energies", core.Perm("energy:delete"), audit.Wrap("能耗碳排", "delete"), h.DeleteBatch)
	r.POST("/energies/export-async", core.Perm("energy:list"), audit.Wrap("能耗碳排", "export"), h.CreateExport)
}
