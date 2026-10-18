// Package sales 由 nexadmin add module 生成：Sales 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package sales

import (
	"time"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Sales 对应表 sales。
type Sales struct {
	database.TenantModel
	Code        string     `gorm:"column:code"`
	CustomerID  idgen.ID   `gorm:"column:customer_id"`
	DocDate     *time.Time `gorm:"column:doc_date"`
	WarehouseID idgen.ID   `gorm:"column:warehouse_id"`
	OwnerID     idgen.ID   `gorm:"column:owner_id"`
	Status      string     `gorm:"column:status"`
	Remark      string     `gorm:"column:remark"`
}

func (Sales) TableName() string { return "sales" }
