package flow

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// seedMenus 补齐审批流菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在一律不动。
// 目录用 Type:"dir"，子菜单 Parent 写它的路径。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "dir:/flow", Type: "dir", Title: "flow.group", Icon: "GitPullRequest", Path: "/flow", Sort: 45},

		{Parent: "/flow", Code: "flow:list", Type: "menu", Title: "flow.defMenu", Icon: "Workflow",
			Path: "/flow/flows", Component: "flow/FlowPage", Perm: "flow:list", Sort: 10, KeepAlive: true},
		{Parent: "flow:list", Code: "flow:edit", Type: "button", Title: "common.edit", Perm: "flow:edit", Sort: 10},
		{Parent: "flow:list", Code: "flow:delete", Type: "button", Title: "common.delete", Perm: "flow:delete", Sort: 20},

		{Parent: "/flow", Code: "flow:todo", Type: "menu", Title: "flow.todoMenu", Icon: "Inbox",
			Path: "/flow/tasks", Component: "flow/TaskPage", Perm: "flow:list", Sort: 20, KeepAlive: true},
		{Parent: "flow:todo", Code: "flow:submit", Type: "button", Title: "flow.btn.submit", Perm: "flow:submit", Sort: 10},
		{Parent: "flow:todo", Code: "flow:approve", Type: "button", Title: "flow.btn.approve", Perm: "flow:approve", Sort: 20},
		{Parent: "flow:todo", Code: "flow:transfer", Type: "button", Title: "flow.btn.transfer", Perm: "flow:transfer", Sort: 30},
		{Parent: "flow:todo", Code: "flow:add_sign", Type: "button", Title: "flow.btn.addSign", Perm: "flow:add_sign", Sort: 40},
		{Parent: "flow:todo", Code: "flow:all", Type: "button", Title: "flow.btn.all", Perm: "flow:all", Sort: 50},

		{Parent: "/flow", Code: "flow:mine", Type: "menu", Title: "flow.mineMenu", Icon: "Send",
			Path: "/flow/docs", Component: "flow/MyDocPage", Perm: "flow:list", Sort: 30, KeepAlive: true},
		{Parent: "flow:mine", Code: "flow:withdraw", Type: "button", Title: "flow.btn.withdraw", Perm: "flow:withdraw", Sort: 10},
	})
	return err
}
