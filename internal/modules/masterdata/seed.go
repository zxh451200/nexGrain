package masterdata

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "masterdata:list", Type: "menu", Title: "masterdata.menu", Icon: "ListTree", Path: "/masterdata",
			Component: "masterdata/MasterdataPage", Perm: "masterdata:list", Sort: 100, KeepAlive: true},
		{Parent: "masterdata:list", Code: "masterdata:edit", Type: "button", Title: "common.edit", Perm: "masterdata:edit", Sort: 10},
		{Parent: "masterdata:list", Code: "masterdata:delete", Type: "button", Title: "common.delete", Perm: "masterdata:delete", Sort: 20},
	})
	return err
}
