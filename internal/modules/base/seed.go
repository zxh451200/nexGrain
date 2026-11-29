package base

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "base:list", Type: "menu", Title: "base.menu", Icon: "FileText", Path: "/base",
			Component: "base/BasePage", Perm: "base:list", Sort: 100, KeepAlive: true},
		{Parent: "base:list", Code: "base:edit", Type: "button", Title: "common.edit", Perm: "base:edit", Sort: 10},
		{Parent: "base:list", Code: "base:delete", Type: "button", Title: "common.delete", Perm: "base:delete", Sort: 20},
	})
	return err
}
