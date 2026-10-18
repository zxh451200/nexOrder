// Package partner 由 nexadmin add module 生成：Partner 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package partner

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
)

// Partner 对应表 biz_partner。往来单位（客户/供应商同表，roles 区分）。软删除。
type Partner struct {
	database.TenantModel
	Code       string `gorm:"column:code"`
	Name       string `gorm:"column:name"`
	Roles      string `gorm:"column:roles"`
	Contact    string `gorm:"column:contact"`
	Phone      string `gorm:"column:phone"`
	TaxNo      string `gorm:"column:tax_no"`
	CreditCode string `gorm:"column:credit_code"`
	TermDays   int    `gorm:"column:term_days"`
	Status     string `gorm:"column:status"`

	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Partner) TableName() string { return "biz_partner" }
