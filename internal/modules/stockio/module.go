package stockio

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "stockio" }

// 建表不用写代码：migrations/business/<引擎>/039_stockio.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 stockio:list / stockio:edit / stockio:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/stockios", core.Perm("stockio:list"), h.List)
	r.GET("/stockios/spec", core.Perm("stockio:list"), h.Spec)
	r.GET("/stockios/:id", core.Perm("stockio:list"), h.Get)
	r.POST("/stockios/:id/confirm", core.Perm("stockio:edit"), audit.Wrap("出入库单", "confirm"), h.Confirm)
	r.POST("/stockios/:id/cancel", core.Perm("stockio:edit"), audit.Wrap("出入库单", "cancel"), h.Cancel)
	r.POST("/stockios", core.Perm("stockio:edit"), audit.Wrap("出入库单", "create"), h.Create)
	r.PUT("/stockios/:id", core.Perm("stockio:edit"), audit.Wrap("出入库单", "update"), h.Update)
	r.DELETE("/stockios/:id", core.Perm("stockio:delete"), audit.Wrap("出入库单", "delete"), h.Delete)
	r.DELETE("/stockios", core.Perm("stockio:delete"), audit.Wrap("出入库单", "delete"), h.DeleteBatch)
}
