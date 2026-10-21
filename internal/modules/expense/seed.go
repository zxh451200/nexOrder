package expense

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 种入「费用收支」目录、费用单菜单与按钮权限；标题 key 在费用单页面的语言包里。
//
// 目录用 Type:"dir"（业务键 code = "dir:"+路径），子菜单 Parent 直接写这个路径。
// 页面读权限就是菜单自己的权限码 expense:list，拿到菜单就一定能调通列表接口。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "dir:/expense", Type: "dir", Title: "expense.dir", Icon: "ReceiptText", Path: "/expense", Sort: 42},

		{Parent: "/expense", Code: "expense:list", Type: "menu", Title: "expense.menu", Icon: "FileText",
			Path: "/expenses", Component: "expense/ExpensePage", Perm: "expense:list", Sort: 10, KeepAlive: true},
		{Parent: "expense:list", Code: "expense:edit", Type: "button", Title: "common.edit", Perm: "expense:edit", Sort: 10},
		{Parent: "expense:list", Code: "expense:delete", Type: "button", Title: "common.delete", Perm: "expense:delete", Sort: 20},
		{Parent: "expense:list", Code: "expense:submit", Type: "button", Title: "expense.action.submit", Perm: "expense:submit", Sort: 30},
		{Parent: "expense:list", Code: "expense:approve", Type: "button", Title: "expense.action.approve", Perm: "expense:approve", Sort: 40},
		{Parent: "expense:list", Code: "expense:reject", Type: "button", Title: "expense.action.reject", Perm: "expense:reject", Sort: 50},
		{Parent: "expense:list", Code: "expense:unapprove", Type: "button", Title: "expense.action.unapprove", Perm: "expense:unapprove", Sort: 60},
		{Parent: "expense:list", Code: "expense:void", Type: "button", Title: "expense.action.void", Perm: "expense:void", Sort: 70},
	})
	return err
}
