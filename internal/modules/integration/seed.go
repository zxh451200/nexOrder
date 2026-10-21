package integration

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// 外部对接没有业务菜单，权限点挂在一条隐藏菜单上（与附件模块同一做法），
// 只在角色管理里可见、可分配，不污染侧边栏。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "integration:menu", Type: "menu", Title: "integration.title", Path: "/stock",
			Component: "stock/StockDocPage", Perm: "integration:list", Hidden: true, Sort: 998},
		{Parent: "integration:menu", Code: "integration:probe", Type: "button", Title: "integration.probe", Perm: "integration:probe", Sort: 10},
	})
	return err
}
