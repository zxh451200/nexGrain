package duty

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

func (module) Name() string { return "duty" }

// 建表不用写代码：migrations/business/<引擎>/016_duty.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 duty:list / duty:edit / duty:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeDutyExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/duties", core.Perm("duty:list"), h.List)
	r.GET("/duties/:id", core.Perm("duty:list"), h.Get)
	r.POST("/duties", core.Perm("duty:edit"), audit.Wrap("交接班值班", "create"), h.Create)
	r.PUT("/duties/:id", core.Perm("duty:edit"), audit.Wrap("交接班值班", "update"), h.Update)
	r.DELETE("/duties/:id", core.Perm("duty:delete"), audit.Wrap("交接班值班", "delete"), h.Delete)
	r.DELETE("/duties", core.Perm("duty:delete"), audit.Wrap("交接班值班", "delete"), h.DeleteBatch)
	r.POST("/duties/:id/handover", core.Perm("duty:edit"), audit.Wrap("交接班值班", "update"), h.Handover)
	r.POST("/duties/export-async", core.Perm("duty:edit"), audit.Wrap("交接班值班", "export"), h.CreateExport)
}
