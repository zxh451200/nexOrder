package warehouse

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
	"nextorder--git/internal/pkg/bizmenu"
)

// seedMenus 补齐菜单与按钮权限：按业务键 code 匹配，不存在才插入，已存在（哪怕被改过）一律不动。
// 新增的菜单超管默认可见，普通角色需要到「角色管理」里分配。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		bizmenu.Master(),
		{Parent: "dir:/master", Code: "warehouse:list", Type: "menu", Title: "warehouse.menu", Icon: "FileText", Path: "/warehouse",
			Component: "warehouse/WarehousePage", Perm: "warehouse:list", Sort: 100, KeepAlive: true},
		{Parent: "dir:/master", Code: "warehouse:locations", Type: "menu", Title: "warehouse.locationMenu", Icon: "MapPin", Path: "/warehouse/locations",
			Component: "warehouse/LocationPage", Perm: "warehouse:list", Sort: 20, KeepAlive: true},
		{Parent: "warehouse:list", Code: "warehouse:edit", Type: "button", Title: "common.edit", Perm: "warehouse:edit", Sort: 10},
		{Parent: "warehouse:list", Code: "warehouse:delete", Type: "button", Title: "common.delete", Perm: "warehouse:delete", Sort: 20},
	})
	return err
}
