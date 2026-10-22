// Package purchase 是采购单据链：采购订单（主子表）、金额后端重算、单号、状态机、数据范围裁剪、采购退货。
// 表结构以 migrations/business/mysql/010_purchase.sql 为唯一事实来源，本文件逐列对齐。
//
// 金额与数量一律 BIGINT 定点，Go 侧都是 int64，前端只做显示换算、合计一律后端算：
//   - *_cent   = 分（1e-2 元）
//   - *_milli  = 数量（1e-3）
//   - *_micro  = 单价（1e-4 元），税率为 1e-6（13% -> 130000）
package purchase

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// Purchase 对应表 biz_purchase（采购订单主表）。
// 软删除表不建 DB 唯一索引（与内置 sys_user 同规格），重复单号由服务层 Save 拦截。
type Purchase struct {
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
	SupplierID      idgen.ID  `gorm:"column:supplier_id"`
	WarehouseID     idgen.ID  `gorm:"column:warehouse_id"`
	DiscountCent    int64     `gorm:"column:discount_cent"`
	TaxCent         int64     `gorm:"column:tax_cent"`
	SettledCent     int64     `gorm:"column:settled_cent"`
	// Estimated 暂估入库：采购到票前先按订单价入库，到票后由 invoice 模块按差额重估。
	Estimated bool           `gorm:"column:estimated"`
	Remark    string         `gorm:"column:remark"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`

	Items   []PurchaseItem   `gorm:"-"`
	Returns []PurchaseReturn `gorm:"-"`
}

func (Purchase) TableName() string { return "biz_purchase" }

// PurchaseItem 对应表 biz_purchase_item（明细行）。明细行随主单生死，不做软删除，
// 因此 (doc_id, line_no) 在库层有唯一索引，写入时必须保证同单内行号不重复。
type PurchaseItem struct {
	database.TenantModel
	DocID          idgen.ID `gorm:"column:doc_id"`
	LineNo         int      `gorm:"column:line_no"`
	GoodsID        idgen.ID `gorm:"column:goods_id"`
	SkuID          idgen.ID `gorm:"column:sku_id"`
	BatchID        idgen.ID `gorm:"column:batch_id"`
	UOM            string   `gorm:"column:uom"`
	QtyMilli       int64    `gorm:"column:qty_milli"`
	UOM2           string   `gorm:"column:uom2"`
	Qty2Milli      int64    `gorm:"column:qty2_milli"`
	UnitPriceMicro int64    `gorm:"column:unit_price_micro"`
	AmountCent     int64    `gorm:"column:amount_cent"`
	DiscountCent   int64    `gorm:"column:discount_cent"`
	TaxRateMicro   int64    `gorm:"column:tax_rate_micro"`
	TaxCent        int64    `gorm:"column:tax_cent"`
	CostMicro      int64    `gorm:"column:cost_micro"`
	ReceivedMilli  int64    `gorm:"column:received_milli"`
	ReturnedMilli  int64    `gorm:"column:returned_milli"`
	OriginLineID   idgen.ID `gorm:"column:origin_line_id"`
	Remark         string   `gorm:"column:remark"`

	GoodsCode string `gorm:"-"`
	GoodsName string `gorm:"-"`
}

func (PurchaseItem) TableName() string { return "biz_purchase_item" }

// PurchaseReturn 对应表 biz_purchase_return（采购退货单）。
// 与主表同构但方向相反：退货要回写库存、冲减应收并走自己的审批，所以独立建表。
// 注意这张表没有 discount_cent / tax_cent / settled_cent，整单折让只体现在明细行上。
type PurchaseReturn struct {
	database.TenantModel
	Code            string         `gorm:"column:code"`
	DocDate         time.Time      `gorm:"column:doc_date"`
	Status          string         `gorm:"column:status"`
	OwnerID         idgen.ID       `gorm:"column:owner_id"`
	DeptID          idgen.ID       `gorm:"column:dept_id"`
	Period          string         `gorm:"column:period"`
	OriginDocType   string         `gorm:"column:origin_doc_type"`
	OriginDocID     idgen.ID       `gorm:"column:origin_doc_id"`
	TotalQtyMilli   int64          `gorm:"column:total_qty_milli"`
	TotalAmountCent int64          `gorm:"column:total_amount_cent"`
	SupplierID      idgen.ID       `gorm:"column:supplier_id"`
	WarehouseID     idgen.ID       `gorm:"column:warehouse_id"`
	Reason          string         `gorm:"column:reason"`
	ReasonCode      string         `gorm:"column:reason_code"`
	Remark          string         `gorm:"column:remark"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at"`

	Items []PurchaseReturnItem `gorm:"-"`
}

func (PurchaseReturn) TableName() string { return "biz_purchase_return" }

// PurchaseReturnItem 对应表 biz_purchase_return_item（退货明细行）。
// OriginLineID 指回原采购行，QtyMilli 是本行退了多少，累加写回原行的 returned_milli。
type PurchaseReturnItem struct {
	database.TenantModel
	DocID          idgen.ID `gorm:"column:doc_id"`
	LineNo         int      `gorm:"column:line_no"`
	GoodsID        idgen.ID `gorm:"column:goods_id"`
	SkuID          idgen.ID `gorm:"column:sku_id"`
	BatchID        idgen.ID `gorm:"column:batch_id"`
	UOM            string   `gorm:"column:uom"`
	QtyMilli       int64    `gorm:"column:qty_milli"`
	UOM2           string   `gorm:"column:uom2"`
	Qty2Milli      int64    `gorm:"column:qty2_milli"`
	UnitPriceMicro int64    `gorm:"column:unit_price_micro"`
	AmountCent     int64    `gorm:"column:amount_cent"`
	DiscountCent   int64    `gorm:"column:discount_cent"`
	TaxRateMicro   int64    `gorm:"column:tax_rate_micro"`
	TaxCent        int64    `gorm:"column:tax_cent"`
	CostMicro      int64    `gorm:"column:cost_micro"`
	OriginLineID   idgen.ID `gorm:"column:origin_line_id"`
	Remark         string   `gorm:"column:remark"`

	GoodsCode string `gorm:"-"`
	GoodsName string `gorm:"-"`
}

func (PurchaseReturnItem) TableName() string { return "biz_purchase_return_item" }

// docType / originDocType 用字典 biz_doc_type 的取值，取号时用同一套 key。
const (
	docTypeOrder  = "purchase_order"
	docTypeReturn = "purchase_return"
	originDocType = "purchase_order"
	tableDoc      = "biz_purchase"
	tableDocItem  = "biz_purchase_item"
)

// 可编辑状态：草稿与已驳回。其余状态一改就绕过审批，必须先反审核退回草稿。
var editableStatus = map[string]bool{
	docflow.StatusDraft: true, docflow.StatusRejected: true,
}

// 可退货状态：只有审核通过之后的单据才有货可以退。名单就是「已生效」那三档，取 docflow 的那一份。
var returnableStatus = docflow.StatusSet(docflow.EffectiveStatuses...)

// 单据状态取值全部来自 internal/pkg/docflow（也就是字典 biz_doc_status 的全集），
// 本包不许再抄一份字面量，否则状态机和字典就变成两个主人。
