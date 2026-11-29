package masterdata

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

func (module) Name() string { return "masterdata" }

// 建表不用写代码：migrations/business/<引擎>/038_masterdata.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 masterdata:list / masterdata:edit / masterdata:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeMasterdataExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/masterdatas", core.Perm("masterdata:list"), h.List)
	r.GET("/masterdatas/:id", core.Perm("masterdata:list"), h.Get)
	// 静态路径必须写在同名 /:id 之前，避免通配冲突。
	r.POST("/masterdatas/export-async", core.Perm("masterdata:edit"), audit.Wrap("主数据变更", "export"), h.CreateExport)
	r.POST("/masterdatas/:id/approve", core.Perm("masterdata:edit"), audit.Wrap("主数据变更", "approve"), h.Approve)
	r.POST("/masterdatas/:id/reject", core.Perm("masterdata:edit"), audit.Wrap("主数据变更", "reject"), h.Reject)
	r.POST("/masterdatas/:id/apply", core.Perm("masterdata:edit"), audit.Wrap("主数据变更", "apply"), h.Apply)
	r.POST("/masterdatas", core.Perm("masterdata:edit"), audit.Wrap("主数据变更", "create"), h.Create)
	r.PUT("/masterdatas/:id", core.Perm("masterdata:edit"), audit.Wrap("主数据变更", "update"), h.Update)
	r.DELETE("/masterdatas/:id", core.Perm("masterdata:delete"), audit.Wrap("主数据变更", "delete"), h.Delete)
	r.DELETE("/masterdatas", core.Perm("masterdata:delete"), audit.Wrap("主数据变更", "delete"), h.DeleteBatch)
}
