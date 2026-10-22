package purchase

import (
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/pkg/idgen"
)

// View 是接口返回的采购订单。
//
// 关联字段除了裸 ID 还带出名称（supplierName / warehouseName / ownerName），
// 因为雪花 ID 在 JSON 里是字符串、前端拿它既没法显示也没法做数值运算，
// 只能再发一次请求去反查——那是把后端该做的 join 推给前端。
// ID 仍然保留：表单回填和跳转要用。
type View struct {
	ID              idgen.ID  `json:"id"`
	Code            string    `json:"code"`
	DocDate         time.Time `json:"docDate"`
	Status          string    `json:"status"`
	Period          string    `json:"period"`
	OwnerID         idgen.ID  `json:"ownerId"`
	OwnerName       string    `json:"ownerName"`
	DeptID          idgen.ID  `json:"deptId"`
	SupplierID      idgen.ID  `json:"supplierId"`
	SupplierCode    string    `json:"supplierCode"`
	SupplierName    string    `json:"supplierName"`
	WarehouseID     idgen.ID  `json:"warehouseId"`
	WarehouseName   string    `json:"warehouseName"`
	OriginDocType   string    `json:"originDocType"`
	OriginDocID     idgen.ID  `json:"originDocId"`
	TotalQtyMilli   int64     `json:"totalQtyMilli"`
	TotalAmountCent int64     `json:"totalAmountCent"`
	DiscountCent    int64     `json:"discountCent"`
	TaxCent         int64     `json:"taxCent"`
	SettledCent     int64     `json:"settledCent"`
	Estimated       bool      `json:"estimated"`
	Remark          string    `json:"remark"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`

	// Actions 是当前状态下还能做的动作（来自 docflow.Allowed），前端据此只渲染可用按钮。
	Actions []string `json:"actions"`
	// Editable / Returnable 同样是后端给的判定结果。
	// 「哪些状态能改、哪些状态能退货」的规则在 editableStatus / returnableStatus 一处，
	// 让前端照抄状态字面量就会变成第二份规则，改一处漏一处。
	Editable   bool `json:"editable"`
	Returnable bool `json:"returnable"`

	// Items / Returns 只在详情里给，列表不带（列表一行带几十个子对象会把响应撑爆）。
	Items     []ItemView   `json:"items,omitempty"`
	Returns   []ReturnView `json:"returns,omitempty"`
	LineCount int          `json:"lineCount"`
}

// ItemView 是一行明细。金额与数量原样给定点整数，换算成元/件由前端显示层做。
type ItemView struct {
	ID             idgen.ID `json:"id"`
	DocID          idgen.ID `json:"docId"`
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
	CostMicro      int64    `json:"costMicro"`
	ReceivedMilli  int64    `json:"receivedMilli"`
	ReturnedMilli  int64    `json:"returnedMilli"`
	// RemainingQtyMilli = qty_milli - returned_milli，前端「按剩余可退数量」带出退货行要用它。
	RemainingQtyMilli int64    `json:"remainingQtyMilli"`
	OriginLineID      idgen.ID `json:"originLineId"`
	Remark            string   `json:"remark"`
}

// ReturnView 是一张退货单（含明细）。
type ReturnView struct {
	ID              idgen.ID         `json:"id"`
	Code            string           `json:"code"`
	DocDate         time.Time        `json:"docDate"`
	Status          string           `json:"status"`
	Reason          string           `json:"reason"`
	ReasonCode      string           `json:"reasonCode"`
	OriginDocID     idgen.ID         `json:"originDocId"`
	TotalQtyMilli   int64            `json:"totalQtyMilli"`
	TotalAmountCent int64            `json:"totalAmountCent"`
	SupplierID      idgen.ID         `json:"supplierId"`
	SupplierName    string           `json:"supplierName"`
	OriginDocCode   string           `json:"originDocCode"`
	WarehouseID     idgen.ID         `json:"warehouseId"`
	WarehouseName   string           `json:"warehouseName"`
	Remark          string           `json:"remark"`
	CreatedAt       time.Time        `json:"createdAt"`
	Items           []ReturnItemView `json:"items,omitempty"`
	// Actions 与其它单据一样，是 docflow.Allowed(status) 的结果：退货单现在也能自己走审核链
	// （POST /purchase-returns/:id/<动作>），前端照旧只渲染后端给的按钮，不自己抄一份状态机。
	Actions []string `json:"actions"`
}

// ReturnItemView 是退货明细行；originLineId 指回原采购行。
type ReturnItemView struct {
	ID             idgen.ID `json:"id"`
	DocID          idgen.ID `json:"docId"`
	LineNo         int      `json:"lineNo"`
	GoodsID        idgen.ID `json:"goodsId"`
	GoodsCode      string   `json:"goodsCode"`
	GoodsName      string   `json:"goodsName"`
	UOM            string   `json:"uom"`
	QtyMilli       int64    `json:"qtyMilli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	AmountCent     int64    `json:"amountCent"`
	DiscountCent   int64    `json:"discountCent"`
	TaxRateMicro   int64    `json:"taxRateMicro"`
	TaxCent        int64    `json:"taxCent"`
	OriginLineID   idgen.ID `json:"originLineId"`
	Remark         string   `json:"remark"`
}

// ItemForm 是明细行的请求体。
// 行上的金额（amount_cent / tax_cent）与合计一律后端重算，请求里给了也不采用，
// 否则前端一个四舍五入差异就能把库里的金额和明细对不上。
type ItemForm struct {
	ID             idgen.ID `json:"id"`
	GoodsID        idgen.ID `json:"goodsId"`
	SkuID          idgen.ID `json:"skuId"`
	BatchID        idgen.ID `json:"batchId"`
	UOM            string   `json:"uom" binding:"max=64"`
	QtyMilli       int64    `json:"qtyMilli"`
	UOM2           string   `json:"uom2" binding:"max=64"`
	Qty2Milli      int64    `json:"qty2Milli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	DiscountCent   int64    `json:"discountCent"`
	TaxRateMicro   int64    `json:"taxRateMicro"`
	CostMicro      int64    `json:"costMicro"`
	Remark         string   `json:"remark"`
}

// Form 是新增 / 修改的请求体。
//
// 两个刻意的变化（相对生成器骨架）：
//   - code 不再 required：新建留空时由 bizdoc 在同一事务里取号，避免前端自己编号撞车；
//   - status 不接受供应商端传入：状态只能由 submit/approve/... 这些动作路由推进。
type Form struct {
	Code         string   `json:"code" binding:"max=64"`
	DocDate      *string  `json:"docDate"`
	SupplierID   idgen.ID `json:"supplierId"`
	WarehouseID  idgen.ID `json:"warehouseId"`
	OwnerID      idgen.ID `json:"ownerId"`
	DiscountCent int64    `json:"discountCent"`
	// Estimated 用指针区分「没传」与「传了 false」：新建不传即非暂估；
	// 编辑不传则保持原值，避免旧前端把已到票的单据改回暂估。
	Estimated *bool      `json:"estimated"`
	Remark    string     `json:"remark"`
	Items     []ItemForm `json:"items"`
}

// ReturnLine 是一行退货请求：指向原单行 + 本次退多少。
type ReturnLine struct {
	LineID   idgen.ID `json:"lineId"`
	QtyMilli int64    `json:"qtyMilli"`
}

// ReturnForm 是 POST /purchases/:id/returns 的请求体。
// supplier/warehouse 留空则沿用原单。
type ReturnForm struct {
	DocDate     *string      `json:"docDate"`
	Reason      string       `json:"reason" binding:"max=255"`
	ReasonCode  string       `json:"reasonCode" binding:"max=64"`
	Remark      string       `json:"remark"`
	SupplierID  idgen.ID     `json:"supplierId"`
	WarehouseID idgen.ID     `json:"warehouseId"`
	Lines       []ReturnLine `json:"lines"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
// Scope 是操作者的数据范围，nil 表示不裁剪（只给内部调用，HTTP 入口必须先解析）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Scope    *datascope.Scope
	Page     int
	PageSize int
}

// Actor 是执行本次请求的人。owner_id 缺省时落成操作者，dept_id 跟着 owner 的部门走，
// 数据范围裁剪靠这两列，所以它们必须在服务层显式确定而不是靠前端传。
type Actor struct {
	UserID   idgen.ID
	TenantID idgen.ID
	Username string
}
