package control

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

func (module) Name() string { return "control" }

// 建表不用写代码：migrations/business/<引擎>/020_control.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 control:list / control:edit / control:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeTaskDispatch, svc.DispatchDueJob) // 断点续传：批处理到期的下发任务
	r.GET("/controls", core.Perm("control:list"), h.List)
	r.GET("/controls/:id", core.Perm("control:list"), h.Get)
	r.POST("/controls", core.Perm("control:edit"), audit.Wrap("智能控制", "create"), h.Create)
	r.PUT("/controls/:id", core.Perm("control:edit"), audit.Wrap("智能控制", "update"), h.Update)
	r.DELETE("/controls/:id", core.Perm("control:delete"), audit.Wrap("智能控制", "delete"), h.Delete)
	r.DELETE("/controls", core.Perm("control:delete"), audit.Wrap("智能控制", "delete"), h.DeleteBatch)
	r.POST("/controls/:id/issue", core.Perm("control:edit"), audit.Wrap("智能控制", "issue"), h.Issue)
	// 下发任务（control_task）：登记与记录，P0 为模拟下发器，绝不真正操作设备。
	r.GET("/controls/tasks", core.Perm("control:list"), h.ListTasks)
	r.GET("/controls/dispatchers", core.Perm("control:list"), h.Dispatchers)
	r.POST("/controls/tasks/dispatch-due", core.Perm("control:edit"), audit.Wrap("智能控制", "dispatch"), h.CreateDispatchDue)
	r.POST("/controls/tasks/:id/dispatch", core.Perm("control:edit"), audit.Wrap("智能控制", "dispatch"), h.DispatchOne)
	r.POST("/controls/tasks/:id/retry", core.Perm("control:edit"), audit.Wrap("智能控制", "retry"), h.RetryOne)
}
