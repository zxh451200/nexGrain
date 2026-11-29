package report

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

func (module) Name() string { return "report" }

// 建表不用写代码：migrations/business/<引擎>/008_report.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 report:list / report:edit / report:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)
	job.Register(jobTypeReportExport, svc.ExportJob) // 异步导出：处理器注册只需这一行
	r.GET("/reports", core.Perm("report:list"), h.List)
	r.GET("/reports/:id", core.Perm("report:list"), h.Get)
	r.GET("/reports/overview", core.Perm("report:list"), h.Overview)
	r.POST("/reports", core.Perm("report:edit"), audit.Wrap("报表台账", "create"), h.Create)
	r.PUT("/reports/:id", core.Perm("report:edit"), audit.Wrap("报表台账", "update"), h.Update)
	r.DELETE("/reports/:id", core.Perm("report:delete"), audit.Wrap("报表台账", "delete"), h.Delete)
	r.DELETE("/reports", core.Perm("report:delete"), audit.Wrap("报表台账", "delete"), h.DeleteBatch)
	r.POST("/reports/:id/generate", core.Perm("report:edit"), audit.Wrap("报表台账", "update"), h.Generate)
	r.POST("/reports/export-async", core.Perm("report:edit"), audit.Wrap("报表台账", "export"), h.CreateExport)

	// 表样模板（report_template）：权限沿用 report:list / report:edit / report:delete；
	// 独立 /report-templates 前缀，与 /reports/:id 不冲突；导出 CSV 附件并写一条审计留痕。
	r.GET("/report-templates", core.Perm("report:list"), h.ListTemplates)
	r.GET("/report-templates/official/export-csv", core.Perm("report:list"), h.ExportOfficialTemplatesCSV) // 导出 25 张官方表样 CSV（只读）
	r.POST("/report-templates/official/compare", core.Perm("report:list"), h.CompareOfficialTemplates)     // 官方表样 ↔ 甲方盖章件逐字段比对（只读、不落库、不审计）
	r.GET("/report-templates/official", core.Perm("report:list"), h.OfficialTemplates)                     // 内置官方表样（只读）；静态段须先于 :id 注册
	r.GET("/report-templates/sources", core.Perm("report:list"), h.Sources)                                // 静态段须先于 :id 注册
	r.GET("/report-templates/sources/:name/columns", core.Perm("report:list"), h.SourceColumns)            // 该源的库内列名（映射提示）
	r.GET("/report-templates/:id", core.Perm("report:list"), h.GetTemplate)
	r.GET("/report-templates/:id/export-csv", core.Perm("report:list"), audit.Wrap("报表表样", "export"), h.ExportTemplateCSV)
	r.POST("/report-templates/:id/preview", core.Perm("report:list"), h.PreviewTemplate)
	r.POST("/report-templates", core.Perm("report:edit"), audit.Wrap("报表表样", "create"), h.CreateTemplate)
	r.PUT("/report-templates/:id", core.Perm("report:edit"), audit.Wrap("报表表样", "update"), h.UpdateTemplate)
	r.DELETE("/report-templates/:id", core.Perm("report:delete"), audit.Wrap("报表表样", "delete"), h.DeleteTemplate)
	r.DELETE("/report-templates", core.Perm("report:delete"), audit.Wrap("报表表样", "delete"), h.DeleteTemplates)
}
