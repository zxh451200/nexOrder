package attachment

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

// 附件入口在各单据详情页，不单独出菜单；但权限码必须进 sys_menu，
// 否则角色管理里授不到、非超管调用会直接 403。
// 隐藏菜单指向已有的库存单据页，只为承载按钮权限，不会渲染出来。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Code: "attachment:menu", Type: "menu", Title: "attachment.title", Path: "/stock",
			Component: "stock/StockDocPage", Perm: "attachment:list", Hidden: true, Sort: 999},
		{Parent: "attachment:menu", Code: "attachment:edit", Type: "button", Title: "common.edit", Perm: "attachment:edit", Sort: 10},
		{Parent: "attachment:menu", Code: "attachment:delete", Type: "button", Title: "common.delete", Perm: "attachment:delete", Sort: 20},
	})
	return err
}
