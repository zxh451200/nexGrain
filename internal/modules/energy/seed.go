package energy

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "energy:list", Type: "menu", Title: "energy.menu", Icon: "Leaf", Path: "/energy",
			Component: "energy/EnergyPage", Perm: "energy:list", Sort: 103, KeepAlive: true},
		{Parent: "energy:list", Code: "energy:edit", Type: "button", Title: "common.edit", Perm: "energy:edit", Sort: 10},
		{Parent: "energy:list", Code: "energy:delete", Type: "button", Title: "common.delete", Perm: "energy:delete", Sort: 20},
	})
	return err
}
