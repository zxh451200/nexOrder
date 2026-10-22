package gl

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Parent: "/finance", Code: PermList, Type: "menu", Title: "gl.menu", Icon: "Landmark",
			Path: "/gl", Component: "gl/GlPage", Perm: PermList, Sort: 80, KeepAlive: true},
		{Parent: PermList, Code: PermEdit, Type: "button", Title: "gl.openings", Perm: PermEdit, Sort: 10},
		{Parent: PermList, Code: PermClose, Type: "button", Title: "gl.close", Perm: PermClose, Sort: 20},
		{Parent: PermList, Code: PermClose + ":year", Type: "button", Title: "gl.yearClose", Perm: PermClose, Sort: 30},
	})
	return err
}
