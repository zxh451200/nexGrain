package videolink

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/internal/x/audit"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "videolink" }

// 建表不用写代码：migrations/business/<引擎>/011_videolink.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 videolink:list / videolink:edit / videolink:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/videolinks", core.Perm("videolink:list"), h.List)
	// GB/T 28181 平台对接必需参数清单（用户区自研）：静态段 /videolinks/params 先于 /videolinks/:id 注册，避免同段静态/通配冲突。
	r.GET("/videolinks/params", core.Perm("videolink:list"), h.Params)
	r.GET("/videolinks/:id", core.Perm("videolink:list"), h.Get)
	r.POST("/videolinks", core.Perm("videolink:edit"), audit.Wrap("视频联网对接", "create"), h.Create)
	r.PUT("/videolinks/:id", core.Perm("videolink:edit"), audit.Wrap("视频联网对接", "update"), h.Update)
	r.DELETE("/videolinks/:id", core.Perm("videolink:delete"), audit.Wrap("视频联网对接", "delete"), h.Delete)
	r.DELETE("/videolinks", core.Perm("videolink:delete"), audit.Wrap("视频联网对接", "delete"), h.DeleteBatch)
	r.POST("/videolinks/:id/check", core.Perm("videolink:edit"), audit.Wrap("视频联网对接", "update"), h.Check)
	// GB/T 28181 信令探测（用户区自研）：REGISTER + Keepalive + Catalog，仅信令、不含媒体转发。
	r.POST("/videolinks/:id/probe", core.Perm("videolink:edit"), probeAudit(), h.Probe)
	// GB/T 28181 历史回放信令查询（用户区自研）：REGISTER + RecordInfo，仅返回结果，不落库、不改记录。
	r.POST("/videolinks/:id/record-info", core.Perm("videolink:edit"), recordInfoAudit(), h.RecordInfo)
}
