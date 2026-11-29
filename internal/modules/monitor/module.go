// Package monitor 不落地业务表：它只为「监控大屏」类纯前端页面（粮情大屏 / 三维温度场）
// 种入**后端菜单与权限点**，使它们在侧边栏出现、并可分配给角色。
//
// 背景：侧边栏由后端菜单树生成（见 web/src/framework/router/discover.ts 的 buildMenuFromServer，
// 只展示「后端有菜单行 + 前端有同 path 路由」的页面）。纯前端页面若没有菜单行，
// 即使写了 route.tsx 也不会出现在菜单里 —— 所以这里补上菜单种子。
package monitor

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core"
	"nextgrain--git/core/auth"
	"nextgrain--git/core/seed"
)

// PermScreen 是大屏类页面的统一权限点：菜单可见 + 前端路由放行都用它。
const PermScreen = "monitor:screen"

// PermExtensions 是「技术选型与授权台账」页面的权限点：该页为纯前端页面，权限点仅用于菜单可见与前端路由放行。
const PermExtensions = "monitor:extensions"

func init() {
	core.RegisterBuiltin(module{})
	auth.RegisterPerm(PermScreen)
	auth.RegisterPerm(PermExtensions)
}

type module struct{}

// Name 模块名（全局唯一）。
func (module) Name() string { return "monitor" }

// Register 本模块暂时没有后端接口：大屏数据在 P0/P1 由前端 *.mock.ts 提供，
// 将来换成真实数据时，把接口加在这里（路径前缀用 /monitors，权限码仍用 monitor:*）。
func (module) Register(_ *gin.RouterGroup, _ *core.Deps) {}

// Seed 种入菜单（初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// seedMenus 幂等种入两个菜单：路径必须与 web/src/pages 下 route.tsx 的 path 一致。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "monitor:screen", Type: "menu", Title: "screen.menu", Icon: "Monitor", Path: "/screen",
			Component: "screen/ScreenPage", Perm: PermScreen, Sort: 20, KeepAlive: true},
		{Code: "monitor:thermal3d", Type: "menu", Title: "thermal3d.menu", Icon: "Box", Path: "/thermal3d",
			Component: "thermal3d/Thermal3DPage", Perm: PermScreen, Sort: 30, KeepAlive: true},
		{Code: "monitor:extensions", Type: "menu", Title: "extensions.menu", Icon: "Package", Path: "/extensions",
			Component: "extensions/ExtensionsPage", Perm: PermExtensions, Sort: 40, KeepAlive: true},
	})
	return err
}
