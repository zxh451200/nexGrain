package duty

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "duty:list", Type: "menu", Title: "duty.menu", Icon: "FileText", Path: "/duty",
			Component: "duty/DutyPage", Perm: "duty:list", Sort: 100, KeepAlive: true},
		{Parent: "duty:list", Code: "duty:edit", Type: "button", Title: "common.edit", Perm: "duty:edit", Sort: 10},
		{Parent: "duty:list", Code: "duty:delete", Type: "button", Title: "common.delete", Perm: "duty:delete", Sort: 20},
	})
	return err
}
