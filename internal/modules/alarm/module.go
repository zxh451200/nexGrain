package alarm

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "alarm" }

// 建表不用写代码：migrations/business/<引擎>/004_alarm.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 alarm:list / alarm:edit / alarm:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/alarms", core.Perm("alarm:list"), h.List)
	r.GET("/alarms/:id", core.Perm("alarm:list"), h.Get)
	r.POST("/alarms/evaluate", core.Perm("alarm:list"), h.Evaluate)        // 可视化规则干跑：只读、不挂审计
	r.POST("/alarms/ai-evaluate", core.Perm("alarm:list"), h.AIEvaluate)   // AI 预警评分：只读、不挂审计
	r.POST("/alarms/health-score", core.Perm("alarm:list"), h.HealthScore) // 粮情健康综合评分：只读、不挂审计
	r.POST("/alarms", core.Perm("alarm:edit"), audit.Wrap("报警中心", "create"), h.Create)
	r.PUT("/alarms/:id", core.Perm("alarm:edit"), audit.Wrap("报警中心", "update"), h.Update)
	r.DELETE("/alarms/:id", core.Perm("alarm:delete"), audit.Wrap("报警中心", "delete"), h.Delete)
	r.DELETE("/alarms", core.Perm("alarm:delete"), audit.Wrap("报警中心", "delete"), h.DeleteBatch)
	r.POST("/alarms/:id/status", core.Perm("alarm:update"), audit.Wrap("报警中心", "update"), h.SetStatus)
}
