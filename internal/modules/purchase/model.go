// Package purchase 由 nexadmin add module 生成：Purchase 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package purchase

import (
	"time"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Purchase 对应表 purchase。
type Purchase struct {
	database.TenantModel
	Code        string     `gorm:"column:code"`
	SupplierID  idgen.ID   `gorm:"column:supplier_id"`
	DocDate     *time.Time `gorm:"column:doc_date"`
	WarehouseID idgen.ID   `gorm:"column:warehouse_id"`
	OwnerID     idgen.ID   `gorm:"column:owner_id"`
	Status      string     `gorm:"column:status"`
	Remark      string     `gorm:"column:remark"`
}

func (Purchase) TableName() string { return "purchase" }
