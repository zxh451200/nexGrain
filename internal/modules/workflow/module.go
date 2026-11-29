package workflow

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "workflow" }

// 建表不用写代码：migrations/business/<引擎>/017_workflow.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 workflow:list / workflow:edit / workflow:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/workflows", core.Perm("workflow:list"), h.List)
	r.GET("/workflows/:id", core.Perm("workflow:list"), h.Get)
	r.POST("/workflows", core.Perm("workflow:edit"), audit.Wrap("审批工作流", "create"), h.Create)
	r.PUT("/workflows/:id", core.Perm("workflow:edit"), audit.Wrap("审批工作流", "update"), h.Update)
	r.DELETE("/workflows/:id", core.Perm("workflow:delete"), audit.Wrap("审批工作流", "delete"), h.Delete)
	r.DELETE("/workflows", core.Perm("workflow:delete"), audit.Wrap("审批工作流", "delete"), h.DeleteBatch)
	r.POST("/workflows/:id/submit", core.Perm("workflow:submit"), audit.Wrap("审批工作流", "submit"), h.Submit)
	r.POST("/workflows/:id/approve", core.Perm("workflow:approve"), audit.Wrap("审批工作流", "approve"), h.Approve)
	r.POST("/workflows/:id/reject", core.Perm("workflow:reject"), audit.Wrap("审批工作流", "reject"), h.Reject)
	r.POST("/workflows/:id/withdraw", core.Perm("workflow:edit"), audit.Wrap("审批工作流", "withdraw"), h.Withdraw)
	// P1：嵌入式 BPMN 子集审批引擎（流程定义 biz_wf_def + 实例 biz_wf_inst）。
	// 路径用独立的 /wf-* 前缀，避免与上面的 /workflows/:id 通配冲突；权限码前缀仍是模块名 workflow。
	r.GET("/wf-defs", core.Perm("workflow:def:list"), h.DefList)
	r.GET("/wf-defs/:id", core.Perm("workflow:def:list"), h.DefGet)
	r.POST("/wf-defs", core.Perm("workflow:def:edit"), audit.Wrap("流程定义", "create"), h.DefCreate)
	r.PUT("/wf-defs/:id", core.Perm("workflow:def:edit"), audit.Wrap("流程定义", "update"), h.DefUpdate)
	r.DELETE("/wf-defs/:id", core.Perm("workflow:def:delete"), audit.Wrap("流程定义", "delete"), h.DefDelete)
	r.POST("/wf-defs/validate", core.Perm("workflow:def:list"), h.DefValidate)
	r.GET("/wf-templates", core.Perm("workflow:def:list"), h.DefTemplates)
	r.GET("/wf-insts", core.Perm("workflow:inst:list"), h.InstList)
	r.GET("/wf-insts/:id", core.Perm("workflow:inst:list"), h.InstGet)
	r.POST("/wf-insts", core.Perm("workflow:inst:edit"), audit.Wrap("流程实例", "start"), h.InstStart)
	r.POST("/wf-insts/:id/approve", core.Perm("workflow:inst:action"), audit.Wrap("流程实例", "approve"), h.InstApprove)
	r.POST("/wf-insts/:id/reject", core.Perm("workflow:inst:action"), audit.Wrap("流程实例", "reject"), h.InstReject)
	r.POST("/wf-insts/:id/countersign", core.Perm("workflow:inst:action"), audit.Wrap("流程实例", "countersign"), h.InstCountersign)
	r.POST("/wf-insts/:id/rollback", core.Perm("workflow:inst:action"), audit.Wrap("流程实例", "rollback"), h.InstRollback)
	r.POST("/wf-insts/:id/escalate", core.Perm("workflow:inst:action"), audit.Wrap("流程实例", "escalate"), h.InstEscalate)
}
