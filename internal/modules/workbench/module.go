// Package workbench 不落地业务表：它是「业务工作台（角色自适应首页）」纯前端页面的后端菜单宿主，
// 只幂等种入一个**无权限码**的顶级菜单（登录即可见，与内置「导出中心」同口径），使 /workbench 在侧边栏出现。
//
// 页面内容由前端按当前用户的角色与权限自适应组织：概览指标取 report 模块的 GET /reports/overview，
// 「我的待办」各卡片数量复用各业务模块既有的列表接口 total，未授权的模块卡片自动不出现；
// 「快捷入口」由前端 buildMenuTree(perms) 按可访问菜单生成。因此本模块只注册菜单，不提供任何接口。
package workbench

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/seed"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

// Name 模块名（全局唯一，与内置模块 / 插件 id 不重名）。
func (module) Name() string { return "workbench" }

// Register 本模块没有后端接口：数据全部由前端复用既有接口聚合。
func (module) Register(_ *gin.RouterGroup, _ *core.Deps) {}

// Seed 初始化向导阶段种入菜单。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// seedMenus 幂等种入「业务工作台」菜单：Path 必须与 web/src/pages/workbench/route.tsx 的 path 一致。
// 无权限码的顶级菜单需要唯一业务键，故 Code 显式写 "menu:workbench"（参考内置「导出中心」的 menu:jobs）。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "menu:workbench", Type: "menu", Title: "workbench.menu", Icon: "LayoutGrid",
			Path: "/workbench", Component: "workbench/WorkbenchPage", Sort: 12, KeepAlive: true},
	})
	return err
}
