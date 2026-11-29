package device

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

func (module) Name() string { return "device" }

// 建表不用写代码：migrations/business/<引擎>/002_device.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 device:list / device:edit / device:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeDeviceExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/devices", core.Perm("device:list"), h.List)
	r.GET("/devices/:id", core.Perm("device:list"), h.Get)
	r.POST("/devices", core.Perm("device:edit"), audit.Wrap("设备台账", "create"), h.Create)
	r.PUT("/devices/:id", core.Perm("device:edit"), audit.Wrap("设备台账", "update"), h.Update)
	r.DELETE("/devices/:id", core.Perm("device:delete"), audit.Wrap("设备台账", "delete"), h.Delete)
	r.DELETE("/devices", core.Perm("device:delete"), audit.Wrap("设备台账", "delete"), h.DeleteBatch)
	r.POST("/devices/:id/status", core.Perm("device:edit"), audit.Wrap("设备台账", "update"), h.SetStatus)
	r.POST("/devices/export-async", core.Perm("device:edit"), audit.Wrap("设备台账", "export"), h.CreateExport)
	// 设备点表（device_point）：一个 device_code 一个测点，采集侧按采集器名装载协议归属它的启用测点。
	r.GET("/devices/points", core.Perm("device:list"), h.ListPoints)
	r.GET("/devices/points/template", core.Perm("device:list"), h.PointTemplate)
	r.GET("/devices/points/library", core.Perm("device:list"), h.PointLibrary)
	r.GET("/devices/points/library/export", core.Perm("device:list"), h.PointLibraryCSV)
	r.GET("/devices/points/export", core.Perm("device:list"), h.ExportPoints)
	r.POST("/devices/points/import", core.Perm("device:edit"), audit.Wrap("设备点表", "import"), h.ImportPoints)
	r.DELETE("/devices/points", core.Perm("device:delete"), audit.Wrap("设备点表", "delete"), h.DeletePoints)
}
