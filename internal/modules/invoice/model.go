package invoice

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Invoice 对应 biz_invoice：进项（input）与销项（output）发票共用一张表。
//
// invoice_no 是对方票号（手填），code 是本系统单号（bizdoc 按日取号）。
// 金额一律是分，本模块不做浮点运算。
type Invoice struct {
	database.TenantModel
	Code       string    `gorm:"column:code"`
	InvoiceNo  string    `gorm:"column:invoice_no"`
	Direction  string    `gorm:"column:direction"`
	PartnerID  idgen.ID  `gorm:"column:partner_id"`
	DocDate    time.Time `gorm:"column:doc_date"`
	AmountCent int64     `gorm:"column:amount_cent"`
	TaxCent    int64     `gorm:"column:tax_cent"`
	Status     string    `gorm:"column:status"`
	OwnerID    idgen.ID  `gorm:"column:owner_id"`
	DeptID     idgen.ID  `gorm:"column:dept_id"`
	Period     string    `gorm:"column:period"`
	Remark     string    `gorm:"column:remark"`
	// 销项发票开票结果：真实适配器返回后落库，空串表示未开票。
	IssueStatus  string         `gorm:"column:issue_status"`
	IssuedNo     string         `gorm:"column:issued_no"`
	IssuedAt     *time.Time     `gorm:"column:issued_at"`
	IssueMessage string         `gorm:"column:issue_message"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Invoice) TableName() string { return "biz_invoice" }

// Link 对应 biz_invoice_link：一张发票勾一张出入库单的一条关系。
//
// amount_cent 是本次勾稽金额；adjust_cent 是审核时因暂估结清而写入的成本调整合计；
// was_estimated 记录审核时该单据是否为暂估，反审核/红冲据此把 estimated 置回 true。
type Link struct {
	database.TenantModel
	InvoiceID    idgen.ID `gorm:"column:invoice_id"`
	DocType      string   `gorm:"column:doc_type"`
	DocID        idgen.ID `gorm:"column:doc_id"`
	DocCode      string   `gorm:"column:doc_code"`
	AmountCent   int64    `gorm:"column:amount_cent"`
	AdjustCent   int64    `gorm:"column:adjust_cent"`
	CogsCent     int64    `gorm:"column:cogs_cent"`
	WasEstimated bool     `gorm:"column:was_estimated"`
	// Settle 是「本次到票结清暂估」的显式标记：只有它允许金额突破未开票余额，
	// 普通部分勾稽仍按剩余额度校验。
	Settle bool `gorm:"column:settle"`
}

func (Link) TableName() string { return "biz_invoice_link" }

// Adjust 对应 biz_invoice_adjust：暂估结清时按库存明细分摊出来的成本差额。
// 没有软删列：反审核/红冲时逐条反向调成本后直接删除。
type Adjust struct {
	database.TenantModel
	InvoiceID   idgen.ID `gorm:"column:invoice_id"`
	LinkID      idgen.ID `gorm:"column:link_id"`
	GoodsID     idgen.ID `gorm:"column:goods_id"`
	WarehouseID idgen.ID `gorm:"column:warehouse_id"`
	BatchID     idgen.ID `gorm:"column:batch_id"`
	AmountCent  int64    `gorm:"column:amount_cent"`
	// CogsCent 是同一行差额里「已售部分」的调整额；AmountCent 只含仍在库的部分。
	CogsCent int64 `gorm:"column:cogs_cent"`
}

func (Adjust) TableName() string { return "biz_invoice_adjust" }

// stockDocLite 是 biz_stock_doc 在本模块只读视图。
//
// 项目规则不允许业务模块互相 import，库存单据的列在这里按迁移 011 + 034 显式声明；
// 本模块只在事务里按表更新 invoiced_cent / estimated，不碰库存数量与流水。
type stockDocLite struct {
	ID              int64     `gorm:"column:id"`
	Code            string    `gorm:"column:code"`
	DocType         string    `gorm:"column:doc_type"`
	DocDate         time.Time `gorm:"column:doc_date"`
	Status          string    `gorm:"column:status"`
	PartnerID       int64     `gorm:"column:partner_id"`
	WarehouseID     int64     `gorm:"column:warehouse_id"`
	TotalAmountCent int64     `gorm:"column:total_amount_cent"`
	InvoicedCent    int64     `gorm:"column:invoiced_cent"`
	Estimated       bool      `gorm:"column:estimated"`
}

// stockItemLite 是 biz_stock_doc_item 在本模块只读视图，用于暂估差额按明细金额分摊。
type stockItemLite struct {
	ID         int64 `gorm:"column:id"`
	GoodsID    int64 `gorm:"column:goods_id"`
	BatchID    int64 `gorm:"column:batch_id"`
	AmountCent int64 `gorm:"column:amount_cent"`
	QtyMilli   int64 `gorm:"column:qty_milli"`
}
