package graincond

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "graincond:list", Type: "menu", Title: "graincond.menu", Icon: "FileText", Path: "/graincond",
			Component: "graincond/GraincondPage", Perm: "graincond:list", Sort: 100, KeepAlive: true},
		{Parent: "graincond:list", Code: "graincond:edit", Type: "button", Title: "common.edit", Perm: "graincond:edit", Sort: 10},
		{Parent: "graincond:list", Code: "graincond:collect", Type: "button", Title: "graincond.action.collect", Perm: "graincond:collect", Sort: 15},
		{Parent: "graincond:list", Code: "graincond:delete", Type: "button", Title: "common.delete", Perm: "graincond:delete", Sort: 20},
	})
	return err
}
