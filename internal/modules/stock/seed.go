package stock

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 补齐库存目录的菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在一律不动。
//
// 库存是「一个目录 + 六个页面」，不是一个大页面：单据、结存、流水、盘点、批次与序列号的
// 使用者（仓库员 / 主管 / 财务）与刷新频率都不同，混在一页里谁都找不到自己要的。
// 目录用 MenuItem{Type:"dir"}，页面 perm 统一 stock:list，按钮权限按动作细分。
//
// 每条 menu 的 Path 必须在 web/src/pages/stock/route.tsx 里有同名路由，
// 否则框架的 buildMenuFromServer 会以「前端没有这个页面」把它隐藏，
// 而库里已经插入的行不会自己消失（种子是「缺才插、已存在不动」）。这条约束由
// internal/dbcheck/menu_contract_test.go 的 TestSeededMenusHaveFrontendPages 守着。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "stock:dir", Type: "dir", Title: "stock.dir", Icon: "Boxes", Path: "/stock", Sort: 120},

		{Parent: "stock:dir", Code: "stock:list", Type: "menu", Title: "stock.docMenu", Icon: "FileText",
			Path: "/stock", Component: "stock/StockDocPage", Perm: "stock:list", Sort: 10, KeepAlive: true},
		{Parent: "stock:list", Code: "stock:edit", Type: "button", Title: "common.edit", Perm: "stock:edit", Sort: 10},
		{Parent: "stock:list", Code: "stock:delete", Type: "button", Title: "common.delete", Perm: "stock:delete", Sort: 20},
		{Parent: "stock:list", Code: "stock:submit", Type: "button", Title: "stock.action.submit", Perm: "stock:submit", Sort: 30},
		{Parent: "stock:list", Code: "stock:approve", Type: "button", Title: "stock.action.approve", Perm: "stock:approve", Sort: 40},
		{Parent: "stock:list", Code: "stock:reject", Type: "button", Title: "stock.action.reject", Perm: "stock:reject", Sort: 50},
		{Parent: "stock:list", Code: "stock:unapprove", Type: "button", Title: "stock.action.unapprove", Perm: "stock:unapprove", Sort: 60},
		{Parent: "stock:list", Code: "stock:finish", Type: "button", Title: "stock.action.finish", Perm: "stock:finish", Sort: 70},
		{Parent: "stock:list", Code: "stock:receive", Type: "button", Title: "stock.action.receive", Perm: "stock:receive", Sort: 75},
		{Parent: "stock:list", Code: "stock:void", Type: "button", Title: "stock.action.void", Perm: "stock:void", Sort: 80},
		{Parent: "stock:list", Code: "stock:reverse", Type: "button", Title: "stock.action.reverse", Perm: "stock:reverse", Sort: 90},

		{Parent: "stock:dir", Code: "stock:balance", Type: "menu", Title: "stock.balanceMenu", Icon: "Package",
			Path: "/stock/balance", Component: "stock/BalancePage", Perm: "stock:list", Sort: 20, KeepAlive: true},
		{Parent: "stock:dir", Code: "stock:ledger", Type: "menu", Title: "stock.ledgerMenu", Icon: "History",
			Path: "/stock/ledger", Component: "stock/LedgerPage", Perm: "stock:list", Sort: 30, KeepAlive: true},
		{Parent: "stock:dir", Code: "stock:stocktake", Type: "menu", Title: "stock.stocktakeMenu", Icon: "ClipboardList",
			Path: "/stock/stocktake", Component: "stock/StocktakePage", Perm: "stock:list", Sort: 40, KeepAlive: true},
		{Parent: "stock:stocktake", Code: "stock:stocktake:edit", Type: "button", Title: "common.edit", Perm: "stock:edit", Sort: 10},
		{Parent: "stock:stocktake", Code: "stock:stocktake:audit", Type: "button", Title: "stock.action.approve", Perm: "stock:approve", Sort: 20},
		{Parent: "stock:stocktake", Code: "stock:stocktake:reverse", Type: "button", Title: "stock.action.reverse", Perm: "stock:reverse", Sort: 30},
		{Parent: "stock:dir", Code: "stock:batch", Type: "menu", Title: "stock.batchMenu", Icon: "Layers",
			Path: "/stock/batch", Component: "stock/BatchPage", Perm: "stock:list", Sort: 50, KeepAlive: true},
		{Parent: "stock:dir", Code: "stock:serial", Type: "menu", Title: "stock.serialMenu", Icon: "ScanLine",
			Path: "/stock/serial", Component: "stock/SerialPage", Perm: "stock:list", Sort: 60, KeepAlive: true},

		{Parent: "stock:dir", Code: "stock:assembly", Type: "menu", Title: "stock.assemblyMenu", Icon: "Boxes",
			Path: "/stock/assembly", Component: "stock/AssemblyPage", Perm: "stock:list", Sort: 70, KeepAlive: true},
		{Parent: "stock:assembly", Code: "stock:assembly:edit", Type: "button", Title: "common.edit", Perm: "stock:edit", Sort: 10},
		{Parent: "stock:assembly", Code: "stock:assembly:delete", Type: "button", Title: "common.delete", Perm: "stock:delete", Sort: 20},
		{Parent: "stock:assembly", Code: "stock:assembly:submit", Type: "button", Title: "stock.action.submit", Perm: "stock:submit", Sort: 30},
		{Parent: "stock:assembly", Code: "stock:assembly:approve", Type: "button", Title: "stock.action.approve", Perm: "stock:approve", Sort: 40},
		{Parent: "stock:assembly", Code: "stock:assembly:reject", Type: "button", Title: "stock.action.reject", Perm: "stock:reject", Sort: 50},
		{Parent: "stock:assembly", Code: "stock:assembly:unapprove", Type: "button", Title: "stock.action.unapprove", Perm: "stock:unapprove", Sort: 60},
		{Parent: "stock:assembly", Code: "stock:assembly:void", Type: "button", Title: "stock.action.void", Perm: "stock:void", Sort: 70},
		{Parent: "stock:assembly", Code: "stock:assembly:reverse", Type: "button", Title: "stock.action.reverse", Perm: "stock:reverse", Sort: 80},

		{Parent: "stock:dir", Code: "stock:bom", Type: "menu", Title: "stock.bomMenu", Icon: "ListTree",
			Path: "/stock/bom", Component: "stock/BomPage", Perm: "stock:list", Sort: 80, KeepAlive: true},
		{Parent: "stock:bom", Code: "stock:bom:edit", Type: "button", Title: "common.edit", Perm: "stock:edit", Sort: 10},
		{Parent: "stock:bom", Code: "stock:bom:delete", Type: "button", Title: "common.delete", Perm: "stock:delete", Sort: 20},

		{Parent: "stock:dir", Code: "stock:costadjust", Type: "menu", Title: "stock.costAdjustMenu", Icon: "CircleDollarSign",
			Path: "/stock/cost-adjust", Component: "stock/CostAdjustPage", Perm: "stock:list", Sort: 90, KeepAlive: true},
		{Parent: "stock:costadjust", Code: "stock:costadjust:edit", Type: "button", Title: "common.edit", Perm: "stock:edit", Sort: 10},
		{Parent: "stock:costadjust", Code: "stock:costadjust:delete", Type: "button", Title: "common.delete", Perm: "stock:delete", Sort: 20},
		{Parent: "stock:costadjust", Code: "stock:costadjust:submit", Type: "button", Title: "stock.action.submit", Perm: "stock:submit", Sort: 30},
		{Parent: "stock:costadjust", Code: "stock:costadjust:approve", Type: "button", Title: "stock.action.approve", Perm: "stock:approve", Sort: 40},
		{Parent: "stock:costadjust", Code: "stock:costadjust:reject", Type: "button", Title: "stock.action.reject", Perm: "stock:reject", Sort: 50},
		{Parent: "stock:costadjust", Code: "stock:costadjust:unapprove", Type: "button", Title: "stock.action.unapprove", Perm: "stock:unapprove", Sort: 60},
		{Parent: "stock:costadjust", Code: "stock:costadjust:void", Type: "button", Title: "stock.action.void", Perm: "stock:void", Sort: 70},
		{Parent: "stock:costadjust", Code: "stock:costadjust:reverse", Type: "button", Title: "stock.action.reverse", Perm: "stock:reverse", Sort: 80},
	})
	return err
}
