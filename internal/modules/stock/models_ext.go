package stock

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// WarehouseLocation 是 biz_warehouse_location 的只读映射：库位主数据由 warehouse 模块维护，
// stock 在保存单据时校验「库位存在且属于该仓库」，在视图里带出库位名。
type WarehouseLocation struct {
	database.TenantModel
	WarehouseID idgen.ID       `gorm:"column:warehouse_id"`
	Code        string         `gorm:"column:code"`
	Name        string         `gorm:"column:name"`
	Zone        string         `gorm:"column:zone"`
	Sort        int            `gorm:"column:sort"`
	Status      string         `gorm:"column:status"`
	Remark      string         `gorm:"column:remark"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (WarehouseLocation) TableName() string { return "biz_warehouse_location" }

// GoodsBOM 是物料清单头：一个成品 + 产出数量，组件在明细行。
type GoodsBOM struct {
	database.TenantModel
	Code           string         `gorm:"column:code"`
	GoodsID        idgen.ID       `gorm:"column:goods_id"`
	Name           string         `gorm:"column:name"`
	OutputQtyMilli int64          `gorm:"column:output_qty_milli"`
	Enabled        bool           `gorm:"column:enabled"`
	Remark         string         `gorm:"column:remark"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (GoodsBOM) TableName() string { return "biz_goods_bom" }

type GoodsBOMItem struct {
	database.TenantModel
	BOMID         idgen.ID `gorm:"column:bom_id"`
	LineNo        int      `gorm:"column:line_no"`
	GoodsID       idgen.ID `gorm:"column:goods_id"`
	QtyMilli      int64    `gorm:"column:qty_milli"`
	LossRateMicro int64    `gorm:"column:loss_rate_micro"`
	Remark        string   `gorm:"column:remark"`
}

func (GoodsBOMItem) TableName() string { return "biz_goods_bom_item" }

// Assembly 是组装/拆装单：doc_type 取 assembly 或 disassembly。
// 明细 direction 为 out（组件出/成品入）或 in，按数量与成本驱动库存。
type Assembly struct {
	database.TenantModel
	Code            string         `gorm:"column:code"`
	DocType         string         `gorm:"column:doc_type"`
	DocDate         Date           `gorm:"column:doc_date"`
	Status          string         `gorm:"column:status"`
	OwnerID         idgen.ID       `gorm:"column:owner_id"`
	DeptID          idgen.ID       `gorm:"column:dept_id"`
	Period          string         `gorm:"column:period"`
	WarehouseID     idgen.ID       `gorm:"column:warehouse_id"`
	LocationID      idgen.ID       `gorm:"column:location_id"`
	BOMID           idgen.ID       `gorm:"column:bom_id"`
	ProductID       idgen.ID       `gorm:"column:product_id"`
	BatchID         idgen.ID       `gorm:"column:batch_id"`
	QtyMilli        int64          `gorm:"column:qty_milli"`
	TotalQtyMilli   int64          `gorm:"column:total_qty_milli"`
	TotalAmountCent int64          `gorm:"column:total_amount_cent"`
	Remark          string         `gorm:"column:remark"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Assembly) TableName() string { return "biz_assembly" }

type AssemblyItem struct {
	database.TenantModel
	DocID         idgen.ID `gorm:"column:doc_id"`
	LineNo        int      `gorm:"column:line_no"`
	Direction     string   `gorm:"column:direction"`
	GoodsID       idgen.ID `gorm:"column:goods_id"`
	BatchID       idgen.ID `gorm:"column:batch_id"`
	QtyMilli      int64    `gorm:"column:qty_milli"`
	UnitCostMicro int64    `gorm:"column:unit_cost_micro"`
	AmountCent    int64    `gorm:"column:amount_cent"`
	Remark        string   `gorm:"column:remark"`
}

func (AssemblyItem) TableName() string { return "biz_assembly_item" }

// CostAdjust 是成本调价单：只改库存价值，不改数量。
type CostAdjust struct {
	database.TenantModel
	Code            string         `gorm:"column:code"`
	DocDate         Date           `gorm:"column:doc_date"`
	Status          string         `gorm:"column:status"`
	OwnerID         idgen.ID       `gorm:"column:owner_id"`
	DeptID          idgen.ID       `gorm:"column:dept_id"`
	Period          string         `gorm:"column:period"`
	WarehouseID     idgen.ID       `gorm:"column:warehouse_id"`
	Reason          string         `gorm:"column:reason"`
	TotalAdjustCent int64          `gorm:"column:total_adjust_cent"`
	Remark          string         `gorm:"column:remark"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (CostAdjust) TableName() string { return "biz_cost_adjust" }

type CostAdjustItem struct {
	database.TenantModel
	DocID        idgen.ID `gorm:"column:doc_id"`
	LineNo       int      `gorm:"column:line_no"`
	GoodsID      idgen.ID `gorm:"column:goods_id"`
	BatchID      idgen.ID `gorm:"column:batch_id"`
	QtyMilli     int64    `gorm:"column:qty_milli"`
	OldCostMicro int64    `gorm:"column:old_cost_micro"`
	NewCostMicro int64    `gorm:"column:new_cost_micro"`
	AdjustCent   int64    `gorm:"column:adjust_cent"`
	Remark       string   `gorm:"column:remark"`
}

func (CostAdjustItem) TableName() string { return "biz_cost_adjust_item" }
