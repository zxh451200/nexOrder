// Package finance 往来财务：应收/应付/预收/预付账单、收付款、核销、账龄、对账单、期末结账入口。
//
// 表结构来自 migrations/business/{mysql,postgres}/008_settlement.sql + 012_finance.sql（已冻结）：
//   - biz_bill     账单主表（四种方向同表，direction 区分）
//   - biz_bill_item 账单明细
//   - biz_payment  收付款单
//   - biz_settle   核销明细（biz_settle + biz_period 在 008 定稿，这里只是复用）
//
// 金额列一律 BIGINT 分（*_cent），本包不做浮点运算，见 money.go。
package finance

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Bill 对应表 biz_bill。
//
// amount_cent 是账单发生额（红字账单为负数），settled_cent 是「已核销」冗余列：
// 它的唯一真相是 biz_settle，本包只允许通过 adjustSettled 的条件更新来改动它，
// 不变式测试 TestSettledCentMatchesSettleSum 盯住两边不许分叉。
//
// total_amount_cent 是明细合计（沿用单据主表通用形态），核销与账龄只看 amount_cent / settled_cent。
type Bill struct {
	database.TenantModel
	Code            string     `gorm:"column:code"`
	DocDate         time.Time  `gorm:"column:doc_date"`
	Status          string     `gorm:"column:status"`
	OwnerID         idgen.ID   `gorm:"column:owner_id"`
	DeptID          idgen.ID   `gorm:"column:dept_id"`
	Period          string     `gorm:"column:period"`
	OriginDocType   string     `gorm:"column:origin_doc_type"`
	OriginDocID     idgen.ID   `gorm:"column:origin_doc_id"`
	TotalQtyMilli   int64      `gorm:"column:total_qty_milli"`
	TotalAmountCent int64      `gorm:"column:total_amount_cent"`
	PartnerID       idgen.ID   `gorm:"column:partner_id"`
	Direction       string     `gorm:"column:direction"`
	DueDate         *time.Time `gorm:"column:due_date"`
	Currency        string     `gorm:"column:currency"`
	AmountCent      int64      `gorm:"column:amount_cent"`
	SettledCent     int64      `gorm:"column:settled_cent"`
	IsOpening       bool       `gorm:"column:is_opening"`
	Remark          string     `gorm:"column:remark"`

	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Bill) TableName() string { return "biz_bill" }

// BillItem 对应表 biz_bill_item：账单明细行，随主单生死（无软删列）。
type BillItem struct {
	database.TenantModel
	DocID          idgen.ID `gorm:"column:doc_id"`
	LineNo         int      `gorm:"column:line_no"`
	GoodsID        idgen.ID `gorm:"column:goods_id"`
	SkuID          idgen.ID `gorm:"column:sku_id"`
	BatchID        idgen.ID `gorm:"column:batch_id"`
	Uom            string   `gorm:"column:uom"`
	QtyMilli       int64    `gorm:"column:qty_milli"`
	Uom2           string   `gorm:"column:uom2"`
	Qty2Milli      int64    `gorm:"column:qty2_milli"`
	UnitPriceMicro int64    `gorm:"column:unit_price_micro"`
	AmountCent     int64    `gorm:"column:amount_cent"`
	DiscountCent   int64    `gorm:"column:discount_cent"`
	TaxRateMicro   int64    `gorm:"column:tax_rate_micro"`
	TaxCent        int64    `gorm:"column:tax_cent"`
	CostMicro      int64    `gorm:"column:cost_micro"`
	Remark         string   `gorm:"column:remark"`
}

func (BillItem) TableName() string { return "biz_bill_item" }

// Payment 对应表 biz_payment：收付款单。
//
// 表上没有 settled_cent 列（012 定稿时就没有），所以「还剩多少可核销」= amount_cent − Σbiz_settle.amount_cent，
// 由 remainingOfPayment 实时算，不冗余，也就没有第二份要维护的真相。
type Payment struct {
	database.TenantModel
	Code            string    `gorm:"column:code"`
	DocDate         time.Time `gorm:"column:doc_date"`
	Status          string    `gorm:"column:status"`
	OwnerID         idgen.ID  `gorm:"column:owner_id"`
	DeptID          idgen.ID  `gorm:"column:dept_id"`
	Period          string    `gorm:"column:period"`
	OriginDocType   string    `gorm:"column:origin_doc_type"`
	OriginDocID     idgen.ID  `gorm:"column:origin_doc_id"`
	TotalQtyMilli   int64     `gorm:"column:total_qty_milli"`
	TotalAmountCent int64     `gorm:"column:total_amount_cent"`
	PartnerID       idgen.ID  `gorm:"column:partner_id"`
	Direction       string    `gorm:"column:direction"`
	AmountCent      int64     `gorm:"column:amount_cent"`
	Method          string    `gorm:"column:method"`
	Account         string    `gorm:"column:account"`
	Remark          string    `gorm:"column:remark"`

	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Payment) TableName() string { return "biz_payment" }

// Settle 对应表 biz_settle（008_settlement.sql）。无软删列：核销是账目事实，只能红冲不能删。
//
// reversal_of != 0 的行是反冲行，它的 amount_cent 是负数（等于原核销额的相反数），
// 于是「账单已核销 = Σ 触达它的所有核销行」这一条不变式在两个引擎上都是一句普通 SUM，
// 不需要为反冲写特例 SQL。
type Settle struct {
	database.TenantModel
	SettleType string    `gorm:"column:settle_type"`
	BillAID    idgen.ID  `gorm:"column:bill_a_id"`
	BillBID    idgen.ID  `gorm:"column:bill_b_id"`
	PaymentID  idgen.ID  `gorm:"column:payment_id"`
	AmountCent int64     `gorm:"column:amount_cent"`
	SettleDate time.Time `gorm:"column:settle_date"`
	Period     string    `gorm:"column:period"`
	ReversalOf idgen.ID  `gorm:"column:reversal_of"`
	OwnerID    idgen.ID  `gorm:"column:owner_id"`
	DeptID     idgen.ID  `gorm:"column:dept_id"`
	Remark     string    `gorm:"column:remark"`
}

func (Settle) TableName() string { return "biz_settle" }

// balance = 账单未核销余额（红字账单为负数，表示还应退回/冲减的额度）。
func (b *Bill) balance() int64 { return b.AmountCent - b.SettledCent }
