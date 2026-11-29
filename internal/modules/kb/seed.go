package kb

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "kb:list", Type: "menu", Title: "kb.menu", Icon: "Library", Path: "/kb",
			Component: "kb/KbPage", Perm: "kb:list", Sort: 104, KeepAlive: true},
		{Parent: "kb:list", Code: "kb:edit", Type: "button", Title: "common.edit", Perm: "kb:edit", Sort: 10},
		{Parent: "kb:list", Code: "kb:delete", Type: "button", Title: "common.delete", Perm: "kb:delete", Sort: 20},
	})
	return err
}
