package docseal

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "docseal" }

// 本模块不建自己的表：只读 internal/x/edoc 的留痕表 biz_doc_seal（迁移 018_doc_seal.sql），
// 为「电子单证防篡改 + 修改留痕」提供唯一可见的存证台账与自洽校验入口。
// 留痕仍由各业务模块在写操作时经 edoc.Append 落库（药剂 / 质检 / 上报等），本模块不产生新留痕。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），只读权限码 docseal:list（无写操作、无审计）。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/docseals", core.Perm("docseal:list"), h.List)
	r.GET("/docseals/spec", core.Perm("docseal:list"), h.Spec)
	r.GET("/docseals/chain", core.Perm("docseal:list"), h.Chain)
	r.POST("/docseals/verify", core.Perm("docseal:list"), h.Verify)
}
