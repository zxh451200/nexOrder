package quotation

import (
	"time"

	"nextorder--git/pkg/idgen"
)

type ItemForm struct {
	ID             idgen.ID `json:"id"`
	GoodsID        idgen.ID `json:"goodsId"`
	SkuID          idgen.ID `json:"skuId"`
	BatchID        idgen.ID `json:"batchId"`
	UOM            string   `json:"uom"`
	QtyMilli       int64    `json:"qtyMilli"`
	UOM2           string   `json:"uom2"`
	Qty2Milli      int64    `json:"qty2Milli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	DiscountCent   int64    `json:"discountCent"`
	TaxRateMicro   int64    `json:"taxRateMicro"`
	Remark         string   `json:"remark"`
}

type Form struct {
	Code         string     `json:"code" binding:"max=64"`
	DocDate      *string    `json:"docDate"`
	ValidUntil   *string    `json:"validUntil"`
	CustomerID   idgen.ID   `json:"customerId"`
	WarehouseID  idgen.ID   `json:"warehouseId"`
	OwnerID      idgen.ID   `json:"ownerId"`
	DiscountCent int64      `json:"discountCent"`
	Remark       string     `json:"remark"`
	Items        []ItemForm `json:"items"`
}

type ItemView struct {
	ID             idgen.ID `json:"id"`
	LineNo         int      `json:"lineNo"`
	GoodsID        idgen.ID `json:"goodsId"`
	GoodsCode      string   `json:"goodsCode"`
	GoodsName      string   `json:"goodsName"`
	SkuID          idgen.ID `json:"skuId"`
	SkuCode        string   `json:"skuCode"`
	SkuSpec        string   `json:"skuSpec"`
	BatchID        idgen.ID `json:"batchId"`
	UOM            string   `json:"uom"`
	QtyMilli       int64    `json:"qtyMilli"`
	UOM2           string   `json:"uom2"`
	Qty2Milli      int64    `json:"qty2Milli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	AmountCent     int64    `json:"amountCent"`
	DiscountCent   int64    `json:"discountCent"`
	TaxRateMicro   int64    `json:"taxRateMicro"`
	TaxCent        int64    `json:"taxCent"`
	TotalCent      int64    `json:"totalCent"`
	Remark         string   `json:"remark"`
}

type View struct {
	ID              idgen.ID   `json:"id"`
	Code            string     `json:"code"`
	CustomerID      idgen.ID   `json:"customerId"`
	CustomerCode    string     `json:"customerCode"`
	CustomerName    string     `json:"customerName"`
	WarehouseID     idgen.ID   `json:"warehouseId"`
	WarehouseName   string     `json:"warehouseName"`
	DocDate         time.Time  `json:"docDate"`
	ValidUntil      *string    `json:"validUntil"`
	Status          string     `json:"status"`
	OwnerID         idgen.ID   `json:"ownerId"`
	OwnerName       string     `json:"ownerName"`
	Period          string     `json:"period"`
	TotalQtyMilli   int64      `json:"totalQtyMilli"`
	TotalAmountCent int64      `json:"totalAmountCent"`
	DiscountCent    int64      `json:"discountCent"`
	TaxCent         int64      `json:"taxCent"`
	Remark          string     `json:"remark"`
	Actions         []string   `json:"actions"`
	Editable        bool       `json:"editable"`
	Items           []ItemView `json:"items"`
}

type ListQuery struct {
	Keyword  string
	Status   string
	Page     int
	PageSize int
}
