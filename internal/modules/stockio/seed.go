package stockio

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "stockio:list", Type: "menu", Title: "stockio.menu", Icon: "FileText", Path: "/stockio",
			Component: "stockio/StockioPage", Perm: "stockio:list", Sort: 100, KeepAlive: true},
		{Parent: "stockio:list", Code: "stockio:edit", Type: "button", Title: "common.edit", Perm: "stockio:edit", Sort: 10},
		{Parent: "stockio:list", Code: "stockio:delete", Type: "button", Title: "common.delete", Perm: "stockio:delete", Sort: 20},
	})
	return err
}
