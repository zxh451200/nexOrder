// Package bizmenu 是业务侧「目录（dir）」菜单的唯一出处：主数据 / 采购 / 销售 / 打印。
//
// 为什么需要它：种子是「缺才插、已存在不动」，而目录行必须出现在每个使用它的模块的种子列表里
// （否则 parent 在本次调用里解析不到，子菜单会被跳过）。把目录行写在四个模块的种子里各一份，
// 标题/图标/排序就成了四个主人；这里只定义一次，各模块 seed 里写 bizmenu.Master() 这种引用。
//
// 库存 / 财务 / 审批 / 报表的目录由各模块自己种（早就有了），这里只管补齐缺的四组。
package bizmenu

import "nextorder--git/core/seed"

// Master 是主数据目录，子项：往来单位、商品分类、商品、仓库。
func Master() seed.MenuItem {
	return seed.MenuItem{
		Code: "dir:/master", Type: "dir", Title: "menu.master", Icon: "Folder",
		Path: "/master", Sort: 25,
	}
}

// Purchase 是采购目录，子项：采购订单。
func Purchase() seed.MenuItem {
	return seed.MenuItem{
		Code: "dir:/purchase", Type: "dir", Title: "menu.purchase", Icon: "ShoppingCart",
		Path: "/purchase", Sort: 35,
	}
}

// Sales 是销售目录，子项：销售订单。
func Sales() seed.MenuItem {
	return seed.MenuItem{
		Code: "dir:/sales", Type: "dir", Title: "menu.sales", Icon: "Truck",
		Path: "/sales", Sort: 36,
	}
}

// Print 是打印目录，子项：打印模板、打印记录。
func Print() seed.MenuItem {
	return seed.MenuItem{
		Code: "dir:/docprint", Type: "dir", Title: "menu.print", Icon: "Printer",
		Path: "/docprint", Sort: 37,
	}
}
