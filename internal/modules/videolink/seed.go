package videolink

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "videolink:list", Type: "menu", Title: "videolink.menu", Icon: "FileText", Path: "/videolink",
			Component: "videolink/VideolinkPage", Perm: "videolink:list", Sort: 100, KeepAlive: true},
		{Parent: "videolink:list", Code: "videolink:edit", Type: "button", Title: "common.edit", Perm: "videolink:edit", Sort: 10},
		{Parent: "videolink:list", Code: "videolink:delete", Type: "button", Title: "common.delete", Perm: "videolink:delete", Sort: 20},
	})
	return err
}
