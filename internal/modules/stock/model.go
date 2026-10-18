// Package stock 由 nexadmin add module 生成：Stock 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package stock

import (
	"time"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Stock 对应表 stock。
type Stock struct {
	database.TenantModel
	Code        string     `gorm:"column:code"`
	DocType     string     `gorm:"column:doc_type"`
	DocDate     *time.Time `gorm:"column:doc_date"`
	WarehouseID idgen.ID   `gorm:"column:warehouse_id"`
	PartnerID   idgen.ID   `gorm:"column:partner_id"`
	OwnerID     idgen.ID   `gorm:"column:owner_id"`
	Status      string     `gorm:"column:status"`
	Remark      string     `gorm:"column:remark"`
}

func (Stock) TableName() string { return "stock" }
