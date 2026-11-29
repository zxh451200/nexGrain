package patrol

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "patrol:list", Type: "menu", Title: "patrol.menu", Icon: "Route", Path: "/patrol",
			Component: "patrol/PatrolPage", Perm: "patrol:list", Sort: 105, KeepAlive: true},
		{Parent: "patrol:list", Code: "patrol:edit", Type: "button", Title: "common.edit", Perm: "patrol:edit", Sort: 10},
		{Parent: "patrol:list", Code: "patrol:delete", Type: "button", Title: "common.delete", Perm: "patrol:delete", Sort: 20},
	})
	return err
}
