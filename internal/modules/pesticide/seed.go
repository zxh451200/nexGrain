package pesticide

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "pesticide:list", Type: "menu", Title: "pesticide.menu", Icon: "FileText", Path: "/pesticide",
			Component: "pesticide/PesticidePage", Perm: "pesticide:list", Sort: 100, KeepAlive: true},
		{Parent: "pesticide:list", Code: "pesticide:edit", Type: "button", Title: "common.edit", Perm: "pesticide:edit", Sort: 10},
		{Parent: "pesticide:list", Code: "pesticide:delete", Type: "button", Title: "common.delete", Perm: "pesticide:delete", Sort: 20},
	})
	return err
}
