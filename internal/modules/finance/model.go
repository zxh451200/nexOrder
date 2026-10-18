// Package finance 由 nexadmin add module 生成：Finance 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package finance

import (
	"time"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Finance 对应表 finance。
type Finance struct {
	database.TenantModel
	Code      string     `gorm:"column:code"`
	PartnerID idgen.ID   `gorm:"column:partner_id"`
	Direction string     `gorm:"column:direction"`
	BillDate  *time.Time `gorm:"column:bill_date"`
	DueDate   *time.Time `gorm:"column:due_date"`
	OwnerID   idgen.ID   `gorm:"column:owner_id"`
	Status    string     `gorm:"column:status"`
	Remark    string     `gorm:"column:remark"`
}

func (Finance) TableName() string { return "finance" }
