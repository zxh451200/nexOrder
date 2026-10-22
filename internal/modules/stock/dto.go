package stock

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// ---- 库存单据 ----

// DocItemView 是明细行的返回结构。数量/金额/单价一律是定点整数（1e-3 / 分 / 1e-4 元），
// 前端负责换算显示，后端不做浮点运算。
type DocItemView struct {
	ID                 idgen.ID `json:"id"`
	DocID              idgen.ID `json:"docId"`
	LineNo             int      `json:"lineNo"`
	GoodsID            idgen.ID `json:"goodsId"`
	GoodsName          string   `json:"goodsName"`
	SKUID              idgen.ID `json:"skuId"`
	SkuCode            string   `json:"skuCode"`
	SkuSpec            string   `json:"skuSpec"`
	BatchID            idgen.ID `json:"batchId"`
	BatchNo            string   `json:"batchNo"`
	LocationID         idgen.ID `json:"locationId"`
	LocationName       string   `json:"locationName"`
	TargetLocationID   idgen.ID `json:"targetLocationId"`
	TargetLocationName string   `json:"targetLocationName"`
	UOM                string   `json:"uom"`
	QtyMilli           int64    `json:"qtyMilli"`
	UOM2               string   `json:"uom2"`
	Qty2Milli          int64    `json:"qty2Milli"`
	UnitPriceMicro     int64    `json:"unitPriceMicro"`
	AmountCent         int64    `json:"amountCent"`
	DiscountCent       int64    `json:"discountCent"`
	TaxRateMicro       int64    `json:"taxRateMicro"`
	TaxCent            int64    `json:"taxCent"`
	CostMicro          int64    `json:"costMicro"`
	Remark             string   `json:"remark"`
}

// DocView 是单据主表返回结构。View 带出名称，前端不必再拿裸 ID 反查。
type DocView struct {
	ID              idgen.ID `json:"id"`
	Code            string   `json:"code"`
	DocDate         *Date    `json:"docDate"`
	Status          string   `json:"status"`
	DocType         string   `json:"docType"`
	OwnerID         idgen.ID `json:"ownerId"`
	DeptID          idgen.ID `json:"deptId"`
	Period          string   `json:"period"`
	OriginDocType   string   `json:"originDocType"`
	OriginDocID     idgen.ID `json:"originDocId"`
	TotalQtyMilli   int64    `json:"totalQtyMilli"`
	TotalAmountCent int64    `json:"totalAmountCent"`
	// InTransitQtyMilli 调拨单仍在途的数量（已审核未收货）；非调拨单恒为 0。
	InTransitQtyMilli   int64    `json:"inTransitQtyMilli"`
	WarehouseID         idgen.ID `json:"warehouseId"`
	WarehouseName       string   `json:"warehouseName"`
	TargetWarehouseID   idgen.ID `json:"targetWarehouseId"`
	TargetWarehouseName string   `json:"targetWarehouseName"`
	PartnerID           idgen.ID `json:"partnerId"`
	PartnerName         string   `json:"partnerName"`
	// Estimated/InvoicedCent 供页面显示「暂估」徽标与开票进度；estimated 只对采购入库有意义。
	Estimated      bool          `json:"estimated"`
	InvoicedCent   int64         `json:"invoicedCent"`
	Remark         string        `json:"remark"`
	CreatedAt      time.Time     `json:"createdAt"`
	UpdatedAt      time.Time     `json:"updatedAt"`
	Items          []DocItemView `json:"items"`
	AllowedActions []string      `json:"allowedActions"`
}

// DocItemForm 是一条明细的入参。BatchNo 与 BatchID 二选一：给 BatchNo 时审核会建/找批次。
type DocItemForm struct {
	ID               idgen.ID `json:"id"`
	GoodsID          idgen.ID `json:"goodsId" binding:"required"`
	SKUID            idgen.ID `json:"skuId"`
	BatchID          idgen.ID `json:"batchId"`
	LocationID       idgen.ID `json:"locationId"`
	TargetLocationID idgen.ID `json:"targetLocationId"`
	BatchNo          string   `json:"batchNo"`
	ProdDate         string   `json:"prodDate"`
	ExpireDate       string   `json:"expireDate"`
	UOM              string   `json:"uom"`
	QtyMilli         int64    `json:"qtyMilli" binding:"required"`
	UOM2             string   `json:"uom2"`
	Qty2Milli        int64    `json:"qty2Milli"`
	UnitPriceMicro   int64    `json:"unitPriceMicro"`
	DiscountCent     int64    `json:"discountCent"`
	TaxRateMicro     int64    `json:"taxRateMicro"`
	CostMicro        int64    `json:"costMicro"`
	Serials          []string `json:"serials"`
	Remark           string   `json:"remark"`
}

// DocForm 是新建/修改库存单据的入参。单号由后端取号，请求里的 code 一律忽略。
type DocForm struct {
	DocDate           Date     `json:"docDate" binding:"required"`
	DocType           string   `json:"docType" binding:"required"`
	WarehouseID       idgen.ID `json:"warehouseId" binding:"required"`
	TargetWarehouseID idgen.ID `json:"targetWarehouseId"`
	PartnerID         idgen.ID `json:"partnerId"`
	OwnerID           idgen.ID `json:"ownerId"`
	// Estimated 只允许采购入库单标记暂估；其它类型传 true 会被服务层拒绝。
	Estimated bool          `json:"estimated"`
	Remark    string        `json:"remark"`
	Items     []DocItemForm `json:"items" binding:"required,min=1"`
}

// ---- 库存台账与流水 ----

// BalanceView 是一条现存量（biz_stock  joined 名称）。
type BalanceView struct {
	ID            idgen.ID  `json:"id"`
	GoodsID       idgen.ID  `json:"goodsId"`
	GoodsName     string    `json:"goodsName"`
	WarehouseID   idgen.ID  `json:"warehouseId"`
	WarehouseName string    `json:"warehouseName"`
	BatchID       idgen.ID  `json:"batchId"`
	BatchNo       string    `json:"batchNo"`
	QtyMilli      int64     `json:"qtyMilli"`
	AvgCostMicro  int64     `json:"avgCostMicro"`
	AmountCent    int64     `json:"amountCent"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// LedgerView 是一条库存流水。
type LedgerView struct {
	ID            idgen.ID  `json:"id"`
	DocType       string    `json:"docType"`
	DocID         idgen.ID  `json:"docId"`
	DocCode       string    `json:"docCode"`
	LineID        idgen.ID  `json:"lineId"`
	GoodsID       idgen.ID  `json:"goodsId"`
	GoodsName     string    `json:"goodsName"`
	WarehouseID   idgen.ID  `json:"warehouseId"`
	WarehouseName string    `json:"warehouseName"`
	BatchID       idgen.ID  `json:"batchId"`
	BatchNo       string    `json:"batchNo"`
	LocationID    idgen.ID  `json:"locationId"`
	LocationName  string    `json:"locationName"`
	QtyMilli      int64     `json:"qtyMilli"`
	BeforeMilli   int64     `json:"beforeMilli"`
	AfterMilli    int64     `json:"afterMilli"`
	UnitCostMicro int64     `json:"unitCostMicro"`
	AmountCent    int64     `json:"amountCent"`
	OriginDocType string    `json:"originDocType"`
	OriginDocID   idgen.ID  `json:"originDocId"`
	IdemKey       string    `json:"idemKey"`
	CreatedAt     time.Time `json:"createdAt"`
}

// ---- 批次与序列号 ----

// BatchView 是批次档案 + 现存量 + 临期信息。
type BatchView struct {
	ID           idgen.ID `json:"id"`
	GoodsID      idgen.ID `json:"goodsId"`
	GoodsName    string   `json:"goodsName"`
	BatchNo      string   `json:"batchNo"`
	ProdDate     *Date    `json:"prodDate"`
	ExpireDate   *Date    `json:"expireDate"`
	QtyMilli     int64    `json:"qtyMilli"`
	SrcDocType   string   `json:"srcDocType"`
	SrcDocID     idgen.ID `json:"srcDocId"`
	Remark       string   `json:"remark"`
	ExpireInDays int64    `json:"expireInDays"`
	Expired      bool     `json:"expired"`
	Warning      bool     `json:"warning"`
}

// SerialView 是一个序列号。
type SerialView struct {
	ID            idgen.ID `json:"id"`
	GoodsID       idgen.ID `json:"goodsId"`
	GoodsName     string   `json:"goodsName"`
	SN            string   `json:"sn"`
	WarehouseID   idgen.ID `json:"warehouseId"`
	WarehouseName string   `json:"warehouseName"`
	BatchID       idgen.ID `json:"batchId"`
	BatchNo       string   `json:"batchNo"`
	Status        string   `json:"status"`
	SrcDocType    string   `json:"srcDocType"`
	SrcDocID      idgen.ID `json:"srcDocId"`
	SaleDocID     idgen.ID `json:"saleDocId"`
	Remark        string   `json:"remark"`
}

// ---- 盘点 ----

// StocktakeItemView 是盘点明细：账面只读、差异由后端算。
type StocktakeItemView struct {
	ID             idgen.ID `json:"id"`
	DocID          idgen.ID `json:"docId"`
	LineNo         int      `json:"lineNo"`
	GoodsID        idgen.ID `json:"goodsId"`
	GoodsName      string   `json:"goodsName"`
	BatchID        idgen.ID `json:"batchId"`
	BatchNo        string   `json:"batchNo"`
	LocationID     idgen.ID `json:"locationId"`
	LocationName   string   `json:"locationName"`
	BookMilli      int64    `json:"bookMilli"`
	ActualMilli    int64    `json:"actualMilli"`
	DiffMilli      int64    `json:"diffMilli"`
	UnitCostMicro  int64    `json:"unitCostMicro"`
	DiffAmountCent int64    `json:"diffAmountCent"`
	// Hidden 盲盘未审核时由后端置为 true，账面/差异字段已被清零，前端据此不渲染这几列。
	Hidden bool   `json:"hidden"`
	Remark string `json:"remark"`
}

// StocktakeView 是盘点单。
type StocktakeView struct {
	ID              idgen.ID `json:"id"`
	Code            string   `json:"code"`
	DocDate         *Date    `json:"docDate"`
	Status          string   `json:"status"`
	OwnerID         idgen.ID `json:"ownerId"`
	DeptID          idgen.ID `json:"deptId"`
	Period          string   `json:"period"`
	WarehouseID     idgen.ID `json:"warehouseId"`
	WarehouseName   string   `json:"warehouseName"`
	TotalQtyMilli   int64    `json:"totalQtyMilli"`
	TotalAmountCent int64    `json:"totalAmountCent"`
	DiffLines       int      `json:"diffLines"`
	DiffAmountCent  int64    `json:"diffAmountCent"`
	ScopeType       string   `json:"scopeType"`
	CategoryID      idgen.ID `json:"categoryId"`
	Blind           bool     `json:"blind"`
	// BlindHidden 盲盘且尚未审核生效：明细的 bookMilli/diffMilli/diffAmountCent 与
	// 汇总的 diffLines/diffAmountCent 已由后端清零，前端不得渲染这些值。
	BlindHidden    bool                `json:"blindHidden"`
	Remark         string              `json:"remark"`
	CreatedAt      time.Time           `json:"createdAt"`
	UpdatedAt      time.Time           `json:"updatedAt"`
	Items          []StocktakeItemView `json:"items"`
	AllowedActions []string            `json:"allowedActions"`
}

// StocktakeItemForm 是盘点明细入参：账面数量不接受请求值，由后端在保存时快照。
type StocktakeItemForm struct {
	ID          idgen.ID `json:"id"`
	GoodsID     idgen.ID `json:"goodsId" binding:"required"`
	BatchID     idgen.ID `json:"batchId"`
	LocationID  idgen.ID `json:"locationId"`
	ActualMilli int64    `json:"actualMilli" binding:"required"`
	Remark      string   `json:"remark"`
}

// StocktakeForm 是盘点单入参。
type StocktakeForm struct {
	DocDate     Date     `json:"docDate" binding:"required"`
	WarehouseID idgen.ID `json:"warehouseId" binding:"required"`
	OwnerID     idgen.ID `json:"ownerId"`
	// Blind 盲盘开关：保存后生效，草稿/已提交/已驳回期间后端不返回账面与差异。
	Blind      bool                `json:"blind"`
	ScopeType  string              `json:"scopeType"`
	CategoryID idgen.ID            `json:"categoryId"`
	Remark     string              `json:"remark"`
	Items      []StocktakeItemForm `json:"items" binding:"required,min=1"`
}

// ---- 上游单据生成 ----

// UpstreamLineView 是一条「可出库 / 可入库」的上游明细。
type UpstreamLineView struct {
	OriginDocType  string   `json:"originDocType"`
	OriginDocID    idgen.ID `json:"originDocId"`
	OriginCode     string   `json:"originCode"`
	OriginLineID   idgen.ID `json:"originLineId"`
	LineNo         int      `json:"lineNo"`
	GoodsID        idgen.ID `json:"goodsId"`
	GoodsName      string   `json:"goodsName"`
	WarehouseID    idgen.ID `json:"warehouseId"`
	PartnerID      idgen.ID `json:"partnerId"`
	UOM            string   `json:"uom"`
	QtyMilli       int64    `json:"qtyMilli"`
	DoneMilli      int64    `json:"doneMilli"`
	RemainingMilli int64    `json:"remainingMilli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	GeneratedDocID idgen.ID `json:"generatedDocId"`
	// Estimated 上游采购单是否为暂估；生成采购入库单时原样带过去。
	Estimated bool `json:"estimated"`
}

// GenerateForm 是「从上游单据生成库存单」的入参。
type GenerateForm struct {
	OriginDocType string   `json:"originDocType" binding:"required"`
	OriginDocID   idgen.ID `json:"originDocId" binding:"required"`
	WarehouseID   idgen.ID `json:"warehouseId"`
}

// ActionForm 是审核类动作的可选请求体。
type ActionForm struct {
	Remark string `json:"remark"`
}
