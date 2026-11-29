package safety

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "safety:list", Type: "menu", Title: "safety.menu", Icon: "FileText", Path: "/safety",
			Component: "safety/SafetyPage", Perm: "safety:list", Sort: 100, KeepAlive: true},
		{Parent: "safety:list", Code: "safety:edit", Type: "button", Title: "common.edit", Perm: "safety:edit", Sort: 10},
		{Parent: "safety:list", Code: "safety:delete", Type: "button", Title: "common.delete", Perm: "safety:delete", Sort: 20},
	})
	return err
}
