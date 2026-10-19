package report

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// perm 拼权限码（report:list / report:run 之类）。前缀固定用模块名，与内置模块不重名。
func perm(suffix string) string { return "report:" + suffix }

// seedMenus 补齐报表菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
//
// 目录用 Type:"dir"（code = "dir:"+路径），子菜单的 Parent 写这个路径。
// 详情页是隐藏路由（不进菜单），但要占一个按钮权限位，否则前端 Can 无从判断；
// 它的权限就是 report:list —— 能看到定义的人才能看到它的结果，运行另算一档。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "dir:/report", Type: "dir", Title: "report.group", Icon: "BarChart3", Path: "/report", Sort: 70},

		{Parent: "/report", Code: perm("list"), Type: "menu", Title: "report.menu", Icon: "FileBarChart",
			Path: "/report", Component: "report/ReportPage", Perm: perm("list"), Sort: 10, KeepAlive: true},

		{Parent: perm("list"), Code: perm("edit"), Type: "button", Title: "common.edit", Perm: perm("edit"), Sort: 10},
		{Parent: perm("list"), Code: perm("delete"), Type: "button", Title: "common.delete", Perm: perm("delete"), Sort: 20},
		{Parent: perm("list"), Code: perm("run"), Type: "button", Title: "report.btn.run", Perm: perm("run"), Sort: 30},
		{Parent: perm("list"), Code: perm("detail"), Type: "button", Title: "report.btn.detail", Perm: perm("list"), Sort: 40, Hidden: true},
	})
	return err
}
