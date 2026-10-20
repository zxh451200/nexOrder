package purchase

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
	"nextorder--git/internal/pkg/bizmenu"
)

// docActions 是状态机动作与它们的按钮标题 key（键名与 web/src/pages/purchase/locales 里的
// action.<名> 一一对应，两份产物要能对上）。
var docActions = []struct{ name, icon string }{
	{"submit", "Send"},
	{"approve", "Check"},
	{"reject", "X"},
	{"unapprove", "Undo2"},
	{"void", "Ban"},
	{"reverse", "RotateCcw"},
	{"finish", "Flag"},
}

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
//
// 动作权限码由 docflow.PermFor 拼，和路由上挂的是同一个来源；
// 状态机将来加一个动作，这里与 module.go 都只改那张动作表一处。
func seedMenus(db *gorm.DB) error {
	items := []seed.MenuItem{
		bizmenu.Purchase(),
		{Parent: "dir:/purchase", Code: perm("list"), Type: "menu", Title: "purchase.menu", Icon: "FileText", Path: "/purchase",
			Component: "purchase/PurchasePage", Perm: perm("list"), Sort: 100, KeepAlive: true},
		{Parent: perm("list"), Code: perm("edit"), Type: "button", Title: "common.edit", Perm: perm("edit"), Sort: 10},
		{Parent: perm("list"), Code: perm("delete"), Type: "button", Title: "common.delete", Perm: perm("delete"), Sort: 20},
		{Parent: perm("list"), Code: perm("return"), Type: "button", Title: "purchase.action.return", Perm: perm("return"), Sort: 30},
		{Parent: "dir:/purchase", Code: "purchase:returns", Type: "menu", Title: "purchase.returnMenu", Icon: "Undo2",
			Path: "/purchase/returns", Component: "purchase/ReturnListPage", Perm: perm("list"), Sort: 110, KeepAlive: true},
	}
	for i, a := range docActions {
		items = append(items, seed.MenuItem{
			Parent: perm("list"), Code: perm(a.name), Type: "button",
			Title: "purchase.action." + a.name, Icon: a.icon, Perm: perm(a.name), Sort: 40 + (i+1)*10,
		})
	}
	_, err := seed.Menus(db, items)
	return err
}
