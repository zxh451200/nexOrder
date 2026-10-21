package quotation

import (
	"time"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"

	"gorm.io/gorm"
)

// Quotation 对应 biz_quotation：价格承诺，不产生库存/往来变动。
type Quotation struct {
	database.TenantModel
	Code            string         `gorm:"column:code"`
	CustomerID      idgen.ID       `gorm:"column:customer_id"`
	WarehouseID     idgen.ID       `gorm:"column:warehouse_id"`
	DocDate         time.Time      `gorm:"column:doc_date"`
	ValidUntil      *time.Time     `gorm:"column:valid_until"`
	Status          string         `gorm:"column:status"`
	OwnerID         idgen.ID       `gorm:"column:owner_id"`
	DeptID          idgen.ID       `gorm:"column:dept_id"`
	Period          string         `gorm:"column:period"`
	TotalQtyMilli   int64          `gorm:"column:total_qty_milli"`
	TotalAmountCent int64          `gorm:"column:total_amount_cent"`
	DiscountCent    int64          `gorm:"column:discount_cent"`
	TaxCent         int64          `gorm:"column:tax_cent"`
	Remark          string         `gorm:"column:remark"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Quotation) TableName() string { return "biz_quotation" }

// QuotationItem 对应 biz_quotation_item：随主单删除，不做软删。
type QuotationItem struct {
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
	Remark         string   `gorm:"column:remark"`
}

func (QuotationItem) TableName() string { return "biz_quotation_item" }
