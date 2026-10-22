package gl

import (
	"nextorder--git/core/database"
)

type Opening struct {
	database.TenantModel
	AccountCode string `gorm:"column:account_code"`
	Period      string `gorm:"column:period"`
	DebitCent   int64  `gorm:"column:debit_cent"`
	CreditCent  int64  `gorm:"column:credit_cent"`
	Remark      string `gorm:"column:remark"`
}

func (Opening) TableName() string { return "biz_gl_opening" }
