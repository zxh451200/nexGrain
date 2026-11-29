package stock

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

func (module) Name() string { return "stock" }

// 建表不用写代码：migrations/business/<引擎>/006_stock.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 stock:list / stock:edit / stock:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeStockExport, svc.ExportJob) // 异步导出：处理器注册只需这一行

	// 储存损耗溢余核算（国粮仓规〔2025〕296 号，见 docs-biz/02 §6、docs-biz/10 §6）：
	// 静态段必须先于 /stocks/:id，否则被参数路由吞掉。
	r.GET("/stocks/loss-surplus/spec", core.Perm("stock:list"), h.LossSurplusSpec)
	r.POST("/stocks/loss-surplus/preview", core.Perm("stock:list"), h.LossSurplusPreview)
	r.GET("/stocks/loss-surplus", core.Perm("stock:list"), h.ListLossSurplus)
	r.POST("/stocks/loss-surplus", core.Perm("stock:edit"), audit.Wrap("损溢单", "create"), h.CreateLossSurplus)
	r.DELETE("/stocks/loss-surplus/:id", core.Perm("stock:delete"), audit.Wrap("损溢单", "delete"), h.DeleteLossSurplus)

	r.GET("/stocks", core.Perm("stock:list"), h.List)
	r.GET("/stocks/:id", core.Perm("stock:list"), h.Get)
	r.POST("/stocks", core.Perm("stock:edit"), audit.Wrap("库存台账", "create"), h.Create)
	r.PUT("/stocks/:id", core.Perm("stock:edit"), audit.Wrap("库存台账", "update"), h.Update)
	r.DELETE("/stocks/:id", core.Perm("stock:delete"), audit.Wrap("库存台账", "delete"), h.Delete)
	r.DELETE("/stocks", core.Perm("stock:delete"), audit.Wrap("库存台账", "delete"), h.DeleteBatch)
	r.GET("/stocks/:id/lifecycle", core.Perm("stock:list"), h.Lifecycle)
	r.POST("/stocks/export-async", core.Perm("stock:edit"), audit.Wrap("库存台账", "export"), h.CreateExport)
}
