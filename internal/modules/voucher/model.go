package voucher

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Voucher 是一张凭证草稿：来源单据 + 借贷明细，导出后标记 exported。
type Voucher struct {
	database.TenantModel
	Code            string         `gorm:"column:code"`
	VoucherDate     time.Time      `gorm:"column:voucher_date"`
	Period          string         `gorm:"column:period"`
	Status          string         `gorm:"column:status"`
	SourceType      string         `gorm:"column:source_type"`
	SourceID        idgen.ID       `gorm:"column:source_id"`
	SourceCode      string         `gorm:"column:source_code"`
	Summary         string         `gorm:"column:summary"`
	TotalDebitCent  int64          `gorm:"column:total_debit_cent"`
	TotalCreditCent int64          `gorm:"column:total_credit_cent"`
	OwnerID         idgen.ID       `gorm:"column:owner_id"`
	DeptID          idgen.ID       `gorm:"column:dept_id"`
	ExportedAt      *time.Time     `gorm:"column:exported_at"`
	Remark          string         `gorm:"column:remark"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Voucher) TableName() string { return "biz_voucher" }

type VoucherItem struct {
	database.TenantModel
	VoucherID   idgen.ID `gorm:"column:voucher_id"`
	LineNo      int      `gorm:"column:line_no"`
	Summary     string   `gorm:"column:summary"`
	AccountCode string   `gorm:"column:account_code"`
	AccountName string   `gorm:"column:account_name"`
	DebitCent   int64    `gorm:"column:debit_cent"`
	CreditCent  int64    `gorm:"column:credit_cent"`
	AuxType     string   `gorm:"column:aux_type"`
	AuxID       idgen.ID `gorm:"column:aux_id"`
	AuxName     string   `gorm:"column:aux_name"`
}

func (VoucherItem) TableName() string { return "biz_voucher_item" }
