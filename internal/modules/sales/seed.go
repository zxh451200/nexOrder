package sales

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "sales:list", Type: "menu", Title: "sales.menu", Icon: "FileText", Path: "/sales",
			Component: "sales/SalesPage", Perm: "sales:list", Sort: 100, KeepAlive: true},
		{Parent: "sales:list", Code: "sales:edit", Type: "button", Title: "common.edit", Perm: "sales:edit", Sort: 10},
		{Parent: "sales:list", Code: "sales:delete", Type: "button", Title: "common.delete", Perm: "sales:delete", Sort: 20},
	})
	return err
}
