package docprint

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
	"nextorder--git/internal/pkg/bizmenu"
)

// seedMenus 补齐打印相关菜单与按钮权限：按业务键 code 匹配，缺才插，已存在（哪怕被改过）不动。
//
// 菜单标题是 i18n key（docprint.menuTemplates / docprint.menuLogs），
// 文案在 web/src/pages/docprint/locales 的 zh-CN 与 en-US 两份里，标题键与 route.tsx 保持一致，
// 否则菜单会显示成裸 key。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		bizmenu.Print(),
		{Parent: "dir:/docprint", Code: PermList, Type: "menu", Title: "docprint.menuTemplates", Icon: "Printer", Path: "/docprint",
			Component: "docprint/TemplatesPage", Perm: PermList, Sort: 400, KeepAlive: true},
		{Parent: PermList, Code: "docprint:edit", Type: "button", Title: "common.edit", Perm: PermEdit, Sort: 10},
		{Parent: PermList, Code: "docprint:design", Type: "button", Title: "docprint.action.design", Perm: PermDesign, Sort: 20},

		{Parent: "dir:/docprint", Code: "docprint:logs", Type: "menu", Title: "docprint.menuLogs", Icon: "ScrollText", Path: "/docprint/logs",
			Component: "docprint/LogsPage", Perm: PermList, Sort: 401, KeepAlive: true},
	})
	return err
}
