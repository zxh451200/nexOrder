package finance

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 补齐财务菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
//
// 目录用 Type:"dir"（业务键 code = "dir:"+路径），子菜单的 Parent 直接写这个路径。
// 每个页面的读权限就是它自己的菜单权限，所以「看得到菜单」与「调得到接口」是同一码，
// 不存在给了菜单却打不开页面的角色。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "dir:/finance", Type: "dir", Title: "finance.group", Icon: "Wallet", Path: "/finance", Sort: 40},

		{Parent: "/finance", Code: "finance:list", Type: "menu", Title: "finance.billMenu", Icon: "FileText",
			Path: "/finance/bills", Component: "finance/BillPage", Perm: "finance:list", Sort: 10, KeepAlive: true},
		{Parent: "finance:list", Code: "finance:edit", Type: "button", Title: "common.edit", Perm: "finance:edit", Sort: 10},
		{Parent: "finance:list", Code: "finance:delete", Type: "button", Title: "common.delete", Perm: "finance:delete", Sort: 20},
		{Parent: "finance:list", Code: "finance:submit", Type: "button", Title: "finance.btn.submit", Perm: "finance:submit", Sort: 30},
		{Parent: "finance:list", Code: "finance:approve", Type: "button", Title: "finance.btn.approve", Perm: "finance:approve", Sort: 40},
		{Parent: "finance:list", Code: "finance:reject", Type: "button", Title: "finance.btn.reject", Perm: "finance:reject", Sort: 50},
		{Parent: "finance:list", Code: "finance:unapprove", Type: "button", Title: "finance.btn.unapprove", Perm: "finance:unapprove", Sort: 60},
		{Parent: "finance:list", Code: "finance:void", Type: "button", Title: "finance.btn.void", Perm: "finance:void", Sort: 70},
		{Parent: "finance:list", Code: "finance:reverse", Type: "button", Title: "finance.btn.reverse", Perm: "finance:reverse", Sort: 80},

		{Parent: "/finance", Code: "finance:payment", Type: "menu", Title: "finance.paymentMenu", Icon: "Banknote",
			Path: "/finance/payments", Component: "finance/PaymentPage", Perm: "finance:payment", Sort: 20, KeepAlive: true},
		{Parent: "/finance", Code: "finance:settle", Type: "menu", Title: "finance.settleMenu", Icon: "Link2",
			Path: "/finance/settles", Component: "finance/SettlePage", Perm: "finance:settle", Sort: 30, KeepAlive: true},
		{Parent: "/finance", Code: "finance:aging", Type: "menu", Title: "finance.agingMenu", Icon: "Clock",
			Path: "/finance/aging", Component: "finance/AgingPage", Perm: "finance:aging", Sort: 40, KeepAlive: true},
		{Parent: "/finance", Code: "finance:agingAlert", Type: "menu", Title: "finance.agingAlertMenu", Icon: "BellRing",
			Path: "/finance/aging-alerts", Component: "finance/AgingAlertPage", Perm: "finance:aging", Sort: 45, KeepAlive: true},
		{Parent: "/finance", Code: "finance:statement", Type: "menu", Title: "finance.statementMenu", Icon: "Receipt",
			Path: "/finance/statement", Component: "finance/StatementPage", Perm: "finance:statement", Sort: 50, KeepAlive: true},

		{Parent: "/finance", Code: "finance:period", Type: "menu", Title: "finance.periodMenu", Icon: "CalendarCheck",
			Path: "/finance/periods", Component: "finance/PeriodPage", Perm: "finance:period", Sort: 60, KeepAlive: true},
		// 结账与反结账是两个危险等级：反结账把封账的数据重新打开，必须单独授权 + 审计 + 限流。
		{Parent: "finance:period", Code: "finance:close", Type: "button", Title: "finance.btn.close", Perm: "finance:close", Sort: 10},
		{Parent: "finance:period", Code: "finance:reopen", Type: "button", Title: "finance.btn.reopen", Perm: "finance:reopen", Sort: 20},

		// 详情是隐藏路由（不在菜单里），但要有可分配的按钮权限位，否则前端 Can 无从判断。
		{Parent: "finance:list", Code: "finance:billDetail", Type: "button", Title: "finance.btn.detail", Perm: "finance:list", Sort: 90, Hidden: true},
		{Parent: "finance:payment", Code: "finance:paymentDetail", Type: "button", Title: "finance.btn.detail", Perm: "finance:payment", Sort: 90, Hidden: true},
	})
	return err
}
