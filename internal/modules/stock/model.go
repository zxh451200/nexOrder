// Package stock 是进销存的库存内核：库存单据、盘点、台账与流水、成本计价、批次与序列号。
//
// 三张台账表（biz_stock / biz_stock_ledger / biz_stock_cost_layer）不做软删除，
// 唯一键因此能直接建在数据库层（uk_biz_stock、uk_biz_stock_ledger_idem），
// 「不超卖」与「幂等」这两条硬约束由数据库保证，而不是靠应用层自觉。
//
// 金额与数量一律 BIGINT 定点：qty_milli=1e-3、unit_cost_micro/unit_price_micro=1e-4 元、
// amount_cent=分。全链路整数运算，显式 half-up 舍入，不允许浮点中间量（见 fp.go）。
package stock

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// StockDoc 对应 biz_stock_doc：八类库存单据共用一张主表，doc_type 区分，调拨用 target_warehouse_id。
type StockDoc struct {
	database.TenantModel
	Code              string   `gorm:"column:code"`
	DocDate           Date     `gorm:"column:doc_date"`
	Status            string   `gorm:"column:status"`
	OwnerID           idgen.ID `gorm:"column:owner_id"`
	DeptID            idgen.ID `gorm:"column:dept_id"`
	Period            string   `gorm:"column:period"`
	OriginDocType     string   `gorm:"column:origin_doc_type"`
	OriginDocID       idgen.ID `gorm:"column:origin_doc_id"`
	TotalQtyMilli     int64    `gorm:"column:total_qty_milli"`
	TotalAmountCent   int64    `gorm:"column:total_amount_cent"`
	DocType           string   `gorm:"column:doc_type"`
	WarehouseID       idgen.ID `gorm:"column:warehouse_id"`
	TargetWarehouseID idgen.ID `gorm:"column:target_warehouse_id"`
	PartnerID         idgen.ID `gorm:"column:partner_id"`
	// Estimated 暂估入库：采购到票前先按订单价入库，到票结清时由 invoice 模块按差额重估成本。
	Estimated    bool           `gorm:"column:estimated"`
	InvoicedCent int64          `gorm:"column:invoiced_cent"`
	Remark       string         `gorm:"column:remark"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (StockDoc) TableName() string { return "biz_stock_doc" }

// StockDocItem 对应 biz_stock_doc_item。qty_milli 允许负数（红字与报损都靠它），库里没有 CHECK(qty>0)。
// 明细行随主单生死，不做软删除，所以 (doc_id, line_no) 直接建唯一索引。
type StockDocItem struct {
	database.TenantModel
	DocID      idgen.ID `gorm:"column:doc_id"`
	LineNo     int      `gorm:"column:line_no"`
	GoodsID    idgen.ID `gorm:"column:goods_id"`
	SKUID      idgen.ID `gorm:"column:sku_id"`
	BatchID    idgen.ID `gorm:"column:batch_id"`
	LocationID idgen.ID `gorm:"column:location_id"`
	// TargetLocationID 只对调拨单有意义：目标仓收货时落这个库位。
	TargetLocationID idgen.ID `gorm:"column:target_location_id"`
	UOM              string   `gorm:"column:uom"`
	QtyMilli         int64    `gorm:"column:qty_milli"`
	UOM2             string   `gorm:"column:uom2"`
	Qty2Milli        int64    `gorm:"column:qty2_milli"`
	UnitPriceMicro   int64    `gorm:"column:unit_price_micro"`
	AmountCent       int64    `gorm:"column:amount_cent"`
	DiscountCent     int64    `gorm:"column:discount_cent"`
	TaxRateMicro     int64    `gorm:"column:tax_rate_micro"`
	TaxCent          int64    `gorm:"column:tax_cent"`
	CostMicro        int64    `gorm:"column:cost_micro"`
	Remark           string   `gorm:"column:remark"`
}

func (StockDocItem) TableName() string { return "biz_stock_doc_item" }

// Stocktake 对应 biz_stocktake：盘点单。diff_* 在审核时按明细差异汇总写入。
type Stocktake struct {
	database.TenantModel
	Code            string   `gorm:"column:code"`
	DocDate         Date     `gorm:"column:doc_date"`
	Status          string   `gorm:"column:status"`
	OwnerID         idgen.ID `gorm:"column:owner_id"`
	DeptID          idgen.ID `gorm:"column:dept_id"`
	Period          string   `gorm:"column:period"`
	OriginDocType   string   `gorm:"column:origin_doc_type"`
	OriginDocID     idgen.ID `gorm:"column:origin_doc_id"`
	TotalQtyMilli   int64    `gorm:"column:total_qty_milli"`
	TotalAmountCent int64    `gorm:"column:total_amount_cent"`
	WarehouseID     idgen.ID `gorm:"column:warehouse_id"`
	DiffLines       int      `gorm:"column:diff_lines"`
	DiffAmountCent  int64    `gorm:"column:diff_amount_cent"`
	// ScopeType/CategoryID 记录「分量盘点」范围：all/category/goods。候选明细仍以 items 为准。
	ScopeType  string   `gorm:"column:scope_type"`
	CategoryID idgen.ID `gorm:"column:category_id"`
	// Blind 盲盘：为 true 时，草稿/已提交/已驳回阶段不向页面返回账面数量与差异（见 stocktakeViews），
	// 审核生效后才解密，避免盘点人照抄账面数。
	Blind     bool           `gorm:"column:blind"`
	Remark    string         `gorm:"column:remark"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Stocktake) TableName() string { return "biz_stocktake" }

// StocktakeItem 对应 biz_stocktake_item：book_milli 是录入时的账面快照，diff_milli 恒等于 actual-book。
type StocktakeItem struct {
	database.TenantModel
	DocID          idgen.ID `gorm:"column:doc_id"`
	LineNo         int      `gorm:"column:line_no"`
	GoodsID        idgen.ID `gorm:"column:goods_id"`
	BatchID        idgen.ID `gorm:"column:batch_id"`
	LocationID     idgen.ID `gorm:"column:location_id"`
	BookMilli      int64    `gorm:"column:book_milli"`
	ActualMilli    int64    `gorm:"column:actual_milli"`
	DiffMilli      int64    `gorm:"column:diff_milli"`
	UnitCostMicro  int64    `gorm:"column:unit_cost_micro"`
	DiffAmountCent int64    `gorm:"column:diff_amount_cent"`
	Remark         string   `gorm:"column:remark"`
}

func (StocktakeItem) TableName() string { return "biz_stocktake_item" }

// Stock 对应 biz_stock：库存台账（现存量）。唯一键 (tenant_id, warehouse_id, goods_id, batch_id)，
// 无批次时 batch_id=0。不软删除。
type Stock struct {
	database.TenantModel
	GoodsID          idgen.ID `gorm:"column:goods_id"`
	WarehouseID      idgen.ID `gorm:"column:warehouse_id"`
	BatchID          idgen.ID `gorm:"column:batch_id"`
	QtyMilli         int64    `gorm:"column:qty_milli"`
	AvgUnitCostMicro int64    `gorm:"column:avg_unit_cost_micro"`
}

func (Stock) TableName() string { return "biz_stock" }

// StockLedger 对应 biz_stock_ledger：库存流水。qty_milli 允许负数（红冲、报损）。
// idem_key 用 NULL 表示「无幂等键」——NULL 在 MySQL 与 PG 的唯一索引里都互不相等，
// 所以无键的流水可以并存，带键的流水同键只能有一条（uk_biz_stock_ledger_idem）。
type StockLedger struct {
	database.TenantModel
	DocType       string   `gorm:"column:doc_type"`
	DocID         idgen.ID `gorm:"column:doc_id"`
	DocCode       string   `gorm:"column:doc_code"`
	LineID        idgen.ID `gorm:"column:line_id"`
	GoodsID       idgen.ID `gorm:"column:goods_id"`
	WarehouseID   idgen.ID `gorm:"column:warehouse_id"`
	BatchID       idgen.ID `gorm:"column:batch_id"`
	LocationID    idgen.ID `gorm:"column:location_id"`
	QtyMilli      int64    `gorm:"column:qty_milli"`
	BeforeMilli   int64    `gorm:"column:before_milli"`
	AfterMilli    int64    `gorm:"column:after_milli"`
	UnitCostMicro int64    `gorm:"column:unit_cost_micro"`
	AmountCent    int64    `gorm:"column:amount_cent"`
	OriginDocType string   `gorm:"column:origin_doc_type"`
	OriginDocID   idgen.ID `gorm:"column:origin_doc_id"`
	// IdemKey 是指针：nil 落 NULL，空串不是本表的「无键」表示法。
	IdemKey *string  `gorm:"column:idem_key"`
	OwnerID idgen.ID `gorm:"column:owner_id"`
	DeptID  idgen.ID `gorm:"column:dept_id"`
}

func (StockLedger) TableName() string { return "biz_stock_ledger" }

// StockTransit 对应 biz_stock_transit：调拨单审核后、目标仓收货前的在途货物。
type StockTransit struct {
	database.TenantModel
	DocID           idgen.ID   `gorm:"column:doc_id"`
	LineID          idgen.ID   `gorm:"column:line_id"`
	GoodsID         idgen.ID   `gorm:"column:goods_id"`
	BatchID         idgen.ID   `gorm:"column:batch_id"`
	FromWarehouseID idgen.ID   `gorm:"column:from_warehouse_id"`
	ToWarehouseID   idgen.ID   `gorm:"column:to_warehouse_id"`
	QtyMilli        int64      `gorm:"column:qty_milli"`
	UnitCostMicro   int64      `gorm:"column:unit_cost_micro"`
	AmountCent      int64      `gorm:"column:amount_cent"`
	Status          string     `gorm:"column:status"`
	ReceivedAt      *time.Time `gorm:"column:received_at"`
	OwnerID         idgen.ID   `gorm:"column:owner_id"`
	DeptID          idgen.ID   `gorm:"column:dept_id"`
}

func (StockTransit) TableName() string { return "biz_stock_transit" }

const (
	transitInTransit = "in_transit"
	transitReceived  = "received"
	transitCancelled = "cancelled"
)

// CostLayer 对应 biz_stock_cost_layer：FIFO / 个别计价的成本层。按 seq 顺序消耗 qty_left_milli。
type CostLayer struct {
	database.TenantModel
	GoodsID       idgen.ID `gorm:"column:goods_id"`
	WarehouseID   idgen.ID `gorm:"column:warehouse_id"`
	BatchID       idgen.ID `gorm:"column:batch_id"`
	QtyInMilli    int64    `gorm:"column:qty_in_milli"`
	QtyLeftMilli  int64    `gorm:"column:qty_left_milli"`
	UnitCostMicro int64    `gorm:"column:unit_cost_micro"`
	SrcDocType    string   `gorm:"column:src_doc_type"`
	SrcDocID      idgen.ID `gorm:"column:src_doc_id"`
	Seq           int64    `gorm:"column:seq"`
}

func (CostLayer) TableName() string { return "biz_stock_cost_layer" }

// Batch 对应 biz_batch：批次档案 + 批次现存数量。qty 与 biz_stock(batch_id) 同步维护。
type Batch struct {
	database.TenantModel
	GoodsID    idgen.ID `gorm:"column:goods_id"`
	BatchNo    string   `gorm:"column:batch_no"`
	ProdDate   *Date    `gorm:"column:prod_date"`
	ExpireDate *Date    `gorm:"column:expire_date"`
	QtyMilli   int64    `gorm:"column:qty_milli"`
	SrcDocType string   `gorm:"column:src_doc_type"`
	SrcDocID   idgen.ID `gorm:"column:src_doc_id"`
	Remark     string   `gorm:"column:remark"`
}

func (Batch) TableName() string { return "biz_batch" }

// Serial 对应 biz_serial：序列号。status 取字典 biz_serial_status（in_stock/sold/returned）。
type Serial struct {
	database.TenantModel
	GoodsID     idgen.ID `gorm:"column:goods_id"`
	SN          string   `gorm:"column:sn"`
	WarehouseID idgen.ID `gorm:"column:warehouse_id"`
	BatchID     idgen.ID `gorm:"column:batch_id"`
	Status      string   `gorm:"column:status"`
	SrcDocType  string   `gorm:"column:src_doc_type"`
	SrcDocID    idgen.ID `gorm:"column:src_doc_id"`
	SaleDocID   idgen.ID `gorm:"column:sale_doc_id"`
	Remark      string   `gorm:"column:remark"`
}

func (Serial) TableName() string { return "biz_serial" }

// goodsRow 只读引用商品档案（biz_goods）：取 cost_method / shelf_life_days / name。
// 不 import goods 包（并行泳道），列对齐 migrations/business/mysql/004_goods.sql。
type goodsRow struct {
	database.TenantModel
	Code          string         `gorm:"column:code"`
	Name          string         `gorm:"column:name"`
	Spec          string         `gorm:"column:spec"`
	Unit          string         `gorm:"column:unit"`
	CategoryID    idgen.ID       `gorm:"column:category_id"`
	CostMethod    string         `gorm:"column:cost_method"`
	ShelfLifeDays int            `gorm:"column:shelf_life_days"`
	Status        string         `gorm:"column:status"`
	DeletedAt     gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (goodsRow) TableName() string { return "biz_goods" }

// nowUTC 统一取 UTC 时间：期间换算与流水时间戳都用它，避免机器时区影响 period 归属。
func nowUTC() time.Time { return time.Now().UTC() }
