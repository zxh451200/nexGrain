package base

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

func (module) Name() string { return "base" }

// 建表不用写代码：migrations/business/<引擎>/001_base.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 base:list / base:edit / base:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeBaseExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/bases", core.Perm("base:list"), h.List)
	// 编码生成（只读干跑，不落库/不写审计；静态段先于 /bases/:id 注册）。
	r.GET("/bases/codes/spec", core.Perm("base:list"), h.CodeSpec)
	r.GET("/bases/codes/preview", core.Perm("base:list"), h.CodePreview)
	r.GET("/bases/:id", core.Perm("base:list"), h.Get)
	r.POST("/bases", core.Perm("base:edit"), audit.Wrap("库房档案", "create"), h.Create)
	r.PUT("/bases/:id", core.Perm("base:edit"), audit.Wrap("库房档案", "update"), h.Update)
	r.DELETE("/bases/:id", core.Perm("base:delete"), audit.Wrap("库房档案", "delete"), h.Delete)
	r.DELETE("/bases", core.Perm("base:delete"), audit.Wrap("库房档案", "delete"), h.DeleteBatch)
	r.POST("/bases/:id/status", core.Perm("base:edit"), audit.Wrap("库房档案", "update"), h.SetStatus)
	r.POST("/bases/export-async", core.Perm("base:edit"), audit.Wrap("库房档案", "export"), h.CreateExport)
}
