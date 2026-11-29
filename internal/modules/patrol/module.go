package patrol

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "patrol" }

// 建表不用写代码：migrations/business/<引擎>/026_patrol.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 patrol:list / patrol:edit / patrol:delete。
// 除生成代码的 CRUD 外，追加智能巡仓的状态流转与检查项接口：
//   - GET  /patrols/templates     内置检查项模板（只读）
//   - POST /patrols/:id/start     开始巡仓（审计）
//   - POST /patrols/:id/finish    完成巡仓，写结论并把检查项落库（审计）
//   - POST /patrols/:id/report    异常上报，落一条检查项（审计）
//   - GET  /patrols/:id/items     任务下的检查项明细（只读）
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))

	r.GET("/patrols", core.Perm("patrol:list"), h.List)
	r.GET("/patrols/templates", core.Perm("patrol:list"), h.Templates)
	r.GET("/patrols/:id", core.Perm("patrol:list"), h.Get)
	r.POST("/patrols", core.Perm("patrol:edit"), h.Create)
	r.PUT("/patrols/:id", core.Perm("patrol:edit"), h.Update)
	r.DELETE("/patrols/:id", core.Perm("patrol:delete"), h.Delete)
	r.DELETE("/patrols", core.Perm("patrol:delete"), h.DeleteBatch)

	r.POST("/patrols/:id/start", core.Perm("patrol:edit"), audit.Wrap("巡仓", "start"), h.Start)
	r.POST("/patrols/:id/finish", core.Perm("patrol:edit"), audit.Wrap("巡仓", "finish"), h.Finish)
	r.POST("/patrols/:id/report", core.Perm("patrol:edit"), audit.Wrap("巡仓", "report"), h.Report)
	r.GET("/patrols/:id/items", core.Perm("patrol:list"), h.Items)
}
