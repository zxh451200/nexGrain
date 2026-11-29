package workflow

import (
	"gorm.io/gorm"

	"nextgrain--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "workflow:list", Type: "menu", Title: "workflow.menu", Icon: "FileText", Path: "/workflow",
			Component: "workflow/WorkflowPage", Perm: "workflow:list", Sort: 100, KeepAlive: true},
		{Parent: "workflow:list", Code: "workflow:edit", Type: "button", Title: "common.edit", Perm: "workflow:edit", Sort: 10},
		{Parent: "workflow:list", Code: "workflow:submit", Type: "button", Title: "workflow.doc.submit", Perm: "workflow:submit", Sort: 15},
		{Parent: "workflow:list", Code: "workflow:approve", Type: "button", Title: "workflow.doc.approve", Perm: "workflow:approve", Sort: 16},
		{Parent: "workflow:list", Code: "workflow:reject", Type: "button", Title: "workflow.doc.reject", Perm: "workflow:reject", Sort: 17},
		{Parent: "workflow:list", Code: "workflow:delete", Type: "button", Title: "common.delete", Perm: "workflow:delete", Sort: 20},
		{Code: "workflow:def:list", Type: "menu", Title: "wfdesign.menu", Icon: "Share2", Path: "/wfdesign",
			Component: "wfdesign/WfDesignPage", Perm: "workflow:def:list", Sort: 101, KeepAlive: true},
		{Parent: "workflow:def:list", Code: "workflow:def:edit", Type: "button", Title: "common.edit", Perm: "workflow:def:edit", Sort: 10},
		{Parent: "workflow:def:list", Code: "workflow:def:delete", Type: "button", Title: "common.delete", Perm: "workflow:def:delete", Sort: 20},
		{Parent: "workflow:def:list", Code: "workflow:inst:list", Type: "button", Title: "common.actions", Perm: "workflow:inst:list", Sort: 30},
		{Parent: "workflow:def:list", Code: "workflow:inst:edit", Type: "button", Title: "common.add", Perm: "workflow:inst:edit", Sort: 40},
		{Parent: "workflow:def:list", Code: "workflow:inst:action", Type: "button", Title: "common.submit", Perm: "workflow:inst:action", Sort: 50},
	})
	return err
}
