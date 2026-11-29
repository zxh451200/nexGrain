package videoai

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "videoai" }

// 建表不用写代码：migrations/business/<引擎>/010_videoai.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 videoai:list / videoai:edit / videoai:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/videoais", core.Perm("videoai:list"), h.List)
	r.GET("/videoais/:id", core.Perm("videoai:list"), h.Get)
	r.POST("/videoais", core.Perm("videoai:edit"), audit.Wrap("视频智能分析", "create"), h.Create)
	r.PUT("/videoais/:id", core.Perm("videoai:edit"), audit.Wrap("视频智能分析", "update"), h.Update)
	r.DELETE("/videoais/:id", core.Perm("videoai:delete"), audit.Wrap("视频智能分析", "delete"), h.Delete)
	r.DELETE("/videoais", core.Perm("videoai:delete"), audit.Wrap("视频智能分析", "delete"), h.DeleteBatch)
	r.POST("/videoais/:id/status", core.Perm("videoai:edit"), audit.Wrap("视频智能分析", "update"), h.SetStatus)
}
