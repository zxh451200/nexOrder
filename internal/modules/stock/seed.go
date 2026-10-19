package stock

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 补齐库存目录的菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在一律不动。
//
// 库存是「一个目录 + 五个页面」，不是一个大页面：单据、台账、流水、盘点、批次序列号的
// 使用者（仓库员 / 主管 / 财务）与刷新频率都不同，混在一页里谁都找不到自己要的。
// 目录用 MenuItem{Type:"dir"}，页面 perm 统一 stock:list，按钮权限按动作细分。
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
		{Parent: "stock:list", Code: "stock:void", Type: "button", Title: "stock.action.void", Perm: "stock:void", Sort: 80},
		{Parent: "stock:list", Code: "stock:reverse", Type: "button", Title: "stock.action.reverse", Perm: "stock:reverse", Sort: 90},

		// 以下 5 个菜单入口对应**尚未写完的页面**（作者中断处），与 web/src/pages/stock/route.tsx
		// 里注释掉的路由严格一一对应。种子框架是「缺才插、已存在不动」，所以这里注释掉之后，
		// 老库里已插入的行不会自动消失——启动时由 prunePendingMenus 清掉这 5 个 code。
		// 页面补齐后连同 route.tsx 一起恢复；留着它们只会让用户点出白屏组件。
	})
	if err := prunePendingMenus(db); err != nil {
		return err
	}
	return err
}

// pendingMenuCodes 是没有对应页面的菜单入口，必须从库里清掉。
var pendingMenuCodes = []string{
	"stock:balance", "stock:ledger", "stock:stocktake",
	"stock:stocktake:edit", "stock:stocktake:audit", "stock:stocktake:reverse",
	"stock:batch", "stock:serial",
}

// prunePendingMenus 删除指向未实现页面的菜单行。
// 只按这一组写死的 code 删，不接受任何外部输入，也不碰别的模块的菜单。
func prunePendingMenus(db *gorm.DB) error {
	if len(pendingMenuCodes) == 0 {
		return nil
	}
	return db.Where("code IN ?", pendingMenuCodes).Delete(&menuRow{}).Error
}

// menuRow 只用于按 code 删除，字段取 core/seed 的同名写法（不 import 内置菜单模块）。
type menuRow struct {
	ID   int64  `gorm:"column:id"`
	Code string `gorm:"column:code"`
}

func (menuRow) TableName() string { return "sys_menu" }

/*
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
*/
