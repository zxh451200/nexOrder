package stock

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// ---- 物料清单 ----

type BOMItemView struct {
	ID            idgen.ID `json:"id"`
	LineNo        int      `json:"lineNo"`
	GoodsID       idgen.ID `json:"goodsId"`
	GoodsCode     string   `json:"goodsCode"`
	GoodsName     string   `json:"goodsName"`
	QtyMilli      int64    `json:"qtyMilli"`
	LossRateMicro int64    `json:"lossRateMicro"`
	Remark        string   `json:"remark"`
}

type BOMView struct {
	ID             idgen.ID      `json:"id"`
	Code           string        `json:"code"`
	GoodsID        idgen.ID      `json:"goodsId"`
	GoodsName      string        `json:"goodsName"`
	Name           string        `json:"name"`
	OutputQtyMilli int64         `json:"outputQtyMilli"`
	Enabled        bool          `json:"enabled"`
	Remark         string        `json:"remark"`
	Items          []BOMItemView `json:"items"`
	CreatedAt      time.Time     `json:"createdAt"`
	UpdatedAt      time.Time     `json:"updatedAt"`
}

type BOMItemForm struct {
	ID            idgen.ID `json:"id"`
	GoodsID       idgen.ID `json:"goodsId" binding:"required"`
	QtyMilli      int64    `json:"qtyMilli" binding:"required"`
	LossRateMicro int64    `json:"lossRateMicro"`
	Remark        string   `json:"remark"`
}

type BOMForm struct {
	Code           string        `json:"code"`
	GoodsID        idgen.ID      `json:"goodsId" binding:"required"`
	Name           string        `json:"name"`
	OutputQtyMilli int64         `json:"outputQtyMilli" binding:"required"`
	Enabled        bool          `json:"enabled"`
	Remark         string        `json:"remark"`
	Items          []BOMItemForm `json:"items" binding:"required,min=1"`
}

// ---- 组装 / 拆装 ----

type AssemblyItemView struct {
	ID            idgen.ID `json:"id"`
	LineNo        int      `json:"lineNo"`
	Direction     string   `json:"direction"`
	GoodsID       idgen.ID `json:"goodsId"`
	GoodsName     string   `json:"goodsName"`
	BatchID       idgen.ID `json:"batchId"`
	BatchNo       string   `json:"batchNo"`
	QtyMilli      int64    `json:"qtyMilli"`
	UnitCostMicro int64    `json:"unitCostMicro"`
	AmountCent    int64    `json:"amountCent"`
	Remark        string   `json:"remark"`
}

type AssemblyView struct {
	ID              idgen.ID           `json:"id"`
	Code            string             `json:"code"`
	DocType         string             `json:"docType"`
	DocDate         *Date              `json:"docDate"`
	Status          string             `json:"status"`
	OwnerID         idgen.ID           `json:"ownerId"`
	DeptID          idgen.ID           `json:"deptId"`
	Period          string             `json:"period"`
	WarehouseID     idgen.ID           `json:"warehouseId"`
	WarehouseName   string             `json:"warehouseName"`
	LocationID      idgen.ID           `json:"locationId"`
	LocationName    string             `json:"locationName"`
	BOMID           idgen.ID           `json:"bomId"`
	BOMCode         string             `json:"bomCode"`
	ProductID       idgen.ID           `json:"productId"`
	ProductName     string             `json:"productName"`
	BatchID         idgen.ID           `json:"batchId"`
	BatchNo         string             `json:"batchNo"`
	QtyMilli        int64              `json:"qtyMilli"`
	TotalQtyMilli   int64              `json:"totalQtyMilli"`
	TotalAmountCent int64              `json:"totalAmountCent"`
	Remark          string             `json:"remark"`
	Items           []AssemblyItemView `json:"items"`
	AllowedActions  []string           `json:"allowedActions"`
	CreatedAt       time.Time          `json:"createdAt"`
	UpdatedAt       time.Time          `json:"updatedAt"`
}

type AssemblyForm struct {
	DocDate     Date     `json:"docDate" binding:"required"`
	DocType     string   `json:"docType" binding:"required"`
	WarehouseID idgen.ID `json:"warehouseId" binding:"required"`
	LocationID  idgen.ID `json:"locationId"`
	BOMID       idgen.ID `json:"bomId" binding:"required"`
	BatchID     idgen.ID `json:"batchId"`
	QtyMilli    int64    `json:"qtyMilli" binding:"required"`
	OwnerID     idgen.ID `json:"ownerId"`
	Remark      string   `json:"remark"`
}

// ---- 成本调价 ----

type CostAdjustItemView struct {
	ID           idgen.ID `json:"id"`
	LineNo       int      `json:"lineNo"`
	GoodsID      idgen.ID `json:"goodsId"`
	GoodsName    string   `json:"goodsName"`
	BatchID      idgen.ID `json:"batchId"`
	BatchNo      string   `json:"batchNo"`
	QtyMilli     int64    `json:"qtyMilli"`
	OldCostMicro int64    `json:"oldCostMicro"`
	NewCostMicro int64    `json:"newCostMicro"`
	AdjustCent   int64    `json:"adjustCent"`
	Remark       string   `json:"remark"`
}

type CostAdjustView struct {
	ID              idgen.ID             `json:"id"`
	Code            string               `json:"code"`
	DocDate         *Date                `json:"docDate"`
	Status          string               `json:"status"`
	OwnerID         idgen.ID             `json:"ownerId"`
	DeptID          idgen.ID             `json:"deptId"`
	Period          string               `json:"period"`
	WarehouseID     idgen.ID             `json:"warehouseId"`
	WarehouseName   string               `json:"warehouseName"`
	Reason          string               `json:"reason"`
	TotalAdjustCent int64                `json:"totalAdjustCent"`
	Remark          string               `json:"remark"`
	Items           []CostAdjustItemView `json:"items"`
	AllowedActions  []string             `json:"allowedActions"`
	CreatedAt       time.Time            `json:"createdAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
}

type CostAdjustItemForm struct {
	ID           idgen.ID `json:"id"`
	GoodsID      idgen.ID `json:"goodsId" binding:"required"`
	BatchID      idgen.ID `json:"batchId"`
	NewCostMicro int64    `json:"newCostMicro"`
	Remark       string   `json:"remark"`
}

type CostAdjustForm struct {
	DocDate     Date                 `json:"docDate" binding:"required"`
	WarehouseID idgen.ID             `json:"warehouseId" binding:"required"`
	Reason      string               `json:"reason"`
	OwnerID     idgen.ID             `json:"ownerId"`
	Remark      string               `json:"remark"`
	Items       []CostAdjustItemForm `json:"items" binding:"required,min=1"`
}

// ---- 分量盘点候选 / 按库位结存 ----

type StocktakeCandidateView struct {
	GoodsID       idgen.ID `json:"goodsId"`
	GoodsCode     string   `json:"goodsCode"`
	GoodsName     string   `json:"goodsName"`
	Spec          string   `json:"spec"`
	BatchID       idgen.ID `json:"batchId"`
	BatchNo       string   `json:"batchNo"`
	QtyMilli      int64    `json:"qtyMilli"`
	UnitCostMicro int64    `json:"unitCostMicro"`
}

type LocationBalanceView struct {
	GoodsID       idgen.ID `json:"goodsId"`
	GoodsName     string   `json:"goodsName"`
	WarehouseID   idgen.ID `json:"warehouseId"`
	WarehouseName string   `json:"warehouseName"`
	LocationID    idgen.ID `json:"locationId"`
	LocationName  string   `json:"locationName"`
	BatchID       idgen.ID `json:"batchId"`
	BatchNo       string   `json:"batchNo"`
	QtyMilli      int64    `json:"qtyMilli"`
	AmountCent    int64    `json:"amountCent"`
}
