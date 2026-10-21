package expense

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Expense 对应 biz_expense：费用单 / 其他收入单共用一张表，kind 区分方向。
//
// 它不产生库存流水，也不直接改动往来账：审核通过后只是把「这笔钱花了/收了」记进费用统计。
// 收付款与核销仍由 finance 模块负责，本模块只登记业务事实。
type Expense struct {
	database.TenantModel
	Code       string         `gorm:"column:code"`
	Kind       string         `gorm:"column:kind"`
	Category   string         `gorm:"column:category"`
	PartnerID  idgen.ID       `gorm:"column:partner_id"`
	DocDate    time.Time      `gorm:"column:doc_date"`
	AmountCent int64          `gorm:"column:amount_cent"`
	Method     string         `gorm:"column:method"`
	Account    string         `gorm:"column:account"`
	Status     string         `gorm:"column:status"`
	OwnerID    idgen.ID       `gorm:"column:owner_id"`
	DeptID     idgen.ID       `gorm:"column:dept_id"`
	Period     string         `gorm:"column:period"`
	Remark     string         `gorm:"column:remark"`
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Expense) TableName() string { return "biz_expense" }
