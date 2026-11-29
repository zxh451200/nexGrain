package graincond

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "graincond" }

// 建表不用写代码：migrations/business/<引擎>/003_graincond.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 graincond:list / graincond:edit / graincond:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/grainconds", core.Perm("graincond:list"), h.List)
	r.GET("/grainconds/collectors", core.Perm("graincond:list"), h.Collectors)
	r.GET("/grainconds/series", core.Perm("graincond:list"), h.Series)
	r.GET("/grainconds/forecast", core.Perm("graincond:list"), h.Forecast)
	r.GET("/grainconds/quality/spec", core.Perm("graincond:list"), h.QualitySpec)
	r.POST("/grainconds/quality", core.Perm("graincond:list"), h.Quality)
	r.GET("/grainconds/:id", core.Perm("graincond:list"), h.Get)
	r.POST("/grainconds", core.Perm("graincond:edit"), audit.Wrap("粮情检测", "create"), h.Create)
	r.PUT("/grainconds/:id", core.Perm("graincond:edit"), audit.Wrap("粮情检测", "update"), h.Update)
	r.DELETE("/grainconds/:id", core.Perm("graincond:delete"), audit.Wrap("粮情检测", "delete"), h.Delete)
	r.DELETE("/grainconds", core.Perm("graincond:delete"), audit.Wrap("粮情检测", "delete"), h.DeleteBatch)
	r.POST("/grainconds/ingest", core.Perm("graincond:collect"), audit.Wrap("粮情检测", "collect"), h.Ingest)
	r.POST("/grainconds/airflow-sim", core.Perm("graincond:list"), h.AirflowSim)
}
