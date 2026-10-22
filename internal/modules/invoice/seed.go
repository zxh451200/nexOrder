package invoice

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 把发票菜单挂到财务目录（finance 的目录 code 是 dir:/finance，Parent 写它的路径 /finance）。
//
// 菜单 code 就是列表权限 invoice:list：看得到菜单与调得通列表接口是同一个码。
// 按钮权限与模块路由上的 core.Perm 一一对应，perm_registry_test 会做交叉扫描。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Parent: "/finance", Code: PermList, Type: "menu", Title: "invoice.menu", Icon: "FileCheck",
			Path: "/invoice", Component: "invoice/InvoicePage", Perm: PermList, Sort: 60, KeepAlive: true},

		{Parent: PermList, Code: PermEdit, Type: "button", Title: "common.edit", Perm: PermEdit, Sort: 10},
		{Parent: PermList, Code: PermDelete, Type: "button", Title: "common.delete", Perm: PermDelete, Sort: 20},
		{Parent: PermList, Code: PermSubmit, Type: "button", Title: "invoice.action.submit", Perm: PermSubmit, Sort: 30},
		{Parent: PermList, Code: PermApprove, Type: "button", Title: "invoice.action.approve", Perm: PermApprove, Sort: 40},
		{Parent: PermList, Code: PermReject, Type: "button", Title: "invoice.action.reject", Perm: PermReject, Sort: 50},
		{Parent: PermList, Code: PermUnapprove, Type: "button", Title: "invoice.action.unapprove", Perm: PermUnapprove, Sort: 60},
		{Parent: PermList, Code: PermVoid, Type: "button", Title: "invoice.action.void", Perm: PermVoid, Sort: 70},
		{Parent: PermList, Code: PermReverse, Type: "button", Title: "invoice.action.reverse", Perm: PermReverse, Sort: 80},
		{Parent: PermList, Code: PermLink, Type: "button", Title: "invoice.link.add", Perm: PermLink, Sort: 90},
		{Parent: PermList, Code: PermIssue, Type: "button", Title: "invoice.issue", Perm: PermIssue, Sort: 95},
	})
	return err
}
