package regreport

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "regreport:list", Type: "menu", Title: "regreport.menu", Icon: "FileText", Path: "/regreport",
			Component: "regreport/RegreportPage", Perm: "regreport:list", Sort: 100, KeepAlive: true},
		{Parent: "regreport:list", Code: "regreport:edit", Type: "button", Title: "common.edit", Perm: "regreport:edit", Sort: 10},
		{Parent: "regreport:list", Code: "regreport:send", Type: "button", Title: "regreport.action.send", Perm: "regreport:send", Sort: 15},
		{Parent: "regreport:list", Code: "regreport:delete", Type: "button", Title: "common.delete", Perm: "regreport:delete", Sort: 20},
	})
	return err
}
