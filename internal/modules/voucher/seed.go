package voucher

import (
	"gorm.io/gorm"

	"nextorder--git/core/seed"
)

func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		{Parent: "/finance", Code: PermList, Type: "menu", Title: "voucher.menu", Icon: "BookOpen",
			Path: "/voucher", Component: "voucher/VoucherPage", Perm: PermList, Sort: 70, KeepAlive: true},
		{Parent: PermList, Code: PermEdit, Type: "button", Title: "voucher.generate", Perm: PermEdit, Sort: 10},
		{Parent: PermList, Code: PermExport, Type: "button", Title: "voucher.export", Perm: PermExport, Sort: 20},
		{Parent: PermList, Code: PermApprove, Type: "button", Title: "voucher.approve", Perm: PermApprove, Sort: 25},
		{Parent: PermList, Code: PermDelete, Type: "button", Title: "common.delete", Perm: PermDelete, Sort: 30},
	})
	return err
}
