package finance

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// ---- 视图（ID 一律字符串；金额一律「分」，元只是前端展示层的换算）----

// BillItemView 是账单明细行。
type BillItemView struct {
	ID             idgen.ID `json:"id"`
	LineNo         int      `json:"lineNo"`
	GoodsID        idgen.ID `json:"goodsId"`
	SkuID          idgen.ID `json:"skuId"`
	Uom            string   `json:"uom"`
	QtyMilli       int64    `json:"qtyMilli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	AmountCent     int64    `json:"amountCent"`
	DiscountCent   int64    `json:"discountCent"`
	TaxRateMicro   int64    `json:"taxRateMicro"`
	TaxCent        int64    `json:"taxCent"`
	TotalCent      int64    `json:"totalCent"`
	Remark         string   `json:"remark"`
}

// SettleView 是一条核销（反冲行的 amountCent 为负）。
type SettleView struct {
	ID          idgen.ID  `json:"id"`
	SettleType  string    `json:"settleType"`
	BillAID     idgen.ID  `json:"billAId"`
	BillACode   string    `json:"billACode"`
	BillBID     idgen.ID  `json:"billBId"`
	BillBCode   string    `json:"billBCode"`
	PaymentID   idgen.ID  `json:"paymentId"`
	PaymentCode string    `json:"paymentCode"`
	AmountCent  int64     `json:"amountCent"`
	SettleDate  string    `json:"settleDate"`
	Period      string    `json:"period"`
	ReversalOf  idgen.ID  `json:"reversalOf"`
	Remark      string    `json:"remark"`
	CreatedAt   time.Time `json:"createdAt"`
}

// BillView 是账单列表/详情行，带出往来单位名与经手人名，前端不拿裸雪花 ID。
type BillView struct {
	ID              idgen.ID  `json:"id"`
	Code            string    `json:"code"`
	DocDate         string    `json:"docDate"`
	Period          string    `json:"period"`
	Status          string    `json:"status"`
	OwnerID         idgen.ID  `json:"ownerId"`
	OwnerName       string    `json:"ownerName"`
	DeptID          idgen.ID  `json:"deptId"`
	PartnerID       idgen.ID  `json:"partnerId"`
	PartnerName     string    `json:"partnerName"`
	Direction       string    `json:"direction"`
	Currency        string    `json:"currency"`
	AmountCent      int64     `json:"amountCent"`
	SettledCent     int64     `json:"settledCent"`
	BalanceCent     int64     `json:"balanceCent"`
	DueDate         *string   `json:"dueDate"`
	IsOpening       bool      `json:"isOpening"`
	OriginDocType   string    `json:"originDocType"`
	OriginDocID     idgen.ID  `json:"originDocId"`
	OriginCode      string    `json:"originCode"`
	TotalAmountCent int64     `json:"totalAmountCent"`
	TotalQtyMilli   int64     `json:"totalQtyMilli"`
	Actions         []string  `json:"actions"`
	Remark          string    `json:"remark"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`

	Items   []BillItemView `json:"items,omitempty"`
	Settles []SettleView   `json:"settles,omitempty"`
}

// PaymentView 是收付款单。settledCent 不落冗余列，实时由 Σbiz_settle 得出。
type PaymentView struct {
	ID            idgen.ID  `json:"id"`
	Code          string    `json:"code"`
	DocDate       string    `json:"docDate"`
	Period        string    `json:"period"`
	Status        string    `json:"status"`
	OwnerID       idgen.ID  `json:"ownerId"`
	OwnerName     string    `json:"ownerName"`
	DeptID        idgen.ID  `json:"deptId"`
	PartnerID     idgen.ID  `json:"partnerId"`
	PartnerName   string    `json:"partnerName"`
	Direction     string    `json:"direction"`
	AmountCent    int64     `json:"amountCent"`
	SettledCent   int64     `json:"settledCent"`
	RemainingCent int64     `json:"remainingCent"`
	Method        string    `json:"method"`
	Account       string    `json:"account"`
	Actions       []string  `json:"actions"`
	Remark        string    `json:"remark"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`

	Settles []SettleView `json:"settles,omitempty"`
}

// AgingRowView 是一个「往来单位 × 方向」的账龄分档合计。
type AgingRowView struct {
	PartnerID   idgen.ID `json:"partnerId"`
	PartnerName string   `json:"partnerName"`
	Direction   string   `json:"direction"`
	BillCount   int64    `json:"billCount"`
	NotDueCent  int64    `json:"notDueCent"`
	D1To30Cent  int64    `json:"d1To30Cent"`
	D31To60Cent int64    `json:"d31To60Cent"`
	D61To90Cent int64    `json:"d61To90Cent"`
	Over90Cent  int64    `json:"over90Cent"`
	TotalCent   int64    `json:"totalCent"`
}

// AgingView 是账龄表。
type AgingView struct {
	AsOf  string         `json:"asOf"`
	Rows  []AgingRowView `json:"rows"`
	Total AgingRowView   `json:"total"`
}

// StatementRowView 是往来对账单的一行流水。
type StatementRowView struct {
	DocDate     string `json:"docDate"`
	Kind        string `json:"kind"` // bill / payment / settle
	Code        string `json:"code"`
	Direction   string `json:"direction"`
	Subject     string `json:"subject"`
	InCent      int64  `json:"inCent"`  // 增加本方往来余额的发生额
	OutCent     int64  `json:"outCent"` // 减少余额的发生额
	BalanceCent int64  `json:"balanceCent"`
	Remark      string `json:"remark"`
}

// StatementView 是某往来单位期间内的发生额与余额。
type StatementView struct {
	PartnerID     idgen.ID           `json:"partnerId"`
	PartnerName   string             `json:"partnerName"`
	Family        string             `json:"family"` // recv / pay
	From          string             `json:"from"`
	To            string             `json:"to"`
	OpeningCent   int64              `json:"openingCent"`
	BillInCent    int64              `json:"billInCent"`
	BillOutCent   int64              `json:"billOutCent"`
	PayInCent     int64              `json:"payInCent"`
	PayOutCent    int64              `json:"payOutCent"`
	ClosingCent   int64              `json:"closingCent"`
	UnsettledCent int64              `json:"unsettledCent"`
	Rows          []StatementRowView `json:"rows"`
}

// PeriodView 是会计期间行。
type PeriodView struct {
	Period       string   `json:"period"`
	Status       string   `json:"status"`
	ClosedBy     idgen.ID `json:"closedBy"`
	ClosedByName string   `json:"closedByName"`
	ClosedAt     *string  `json:"closedAt"`
}

// PeriodsView 是期间列表 + 当前开账期间（前端横幅）。
type PeriodsView struct {
	OpenPeriod string       `json:"openPeriod"`
	Rows       []PeriodView `json:"rows"`
}

// ---- 请求体 ----

// BillItemForm 是账单明细入参。金额字段允许只给单价与数量，由服务层整数换算。
type BillItemForm struct {
	LineNo         int      `json:"lineNo"`
	GoodsID        idgen.ID `json:"goodsId"`
	SkuID          idgen.ID `json:"skuId"`
	Uom            string   `json:"uom"`
	QtyMilli       int64    `json:"qtyMilli"`
	UnitPriceMicro int64    `json:"unitPriceMicro"`
	AmountCent     int64    `json:"amountCent"`
	DiscountCent   int64    `json:"discountCent"`
	TaxRateMicro   int64    `json:"taxRateMicro"`
	TaxCent        int64    `json:"taxCent"`
	Remark         string   `json:"remark"`
}

// BillForm 是账单新增/修改入参。amountCent 是「分」，前端负责元↔分换算。
type BillForm struct {
	PartnerID  idgen.ID       `json:"partnerId"`
	Direction  string         `json:"direction"`
	DocDate    *string        `json:"docDate"`
	DueDate    *string        `json:"dueDate"`
	Currency   string         `json:"currency"`
	AmountCent int64          `json:"amountCent"`
	IsOpening  bool           `json:"isOpening"`
	Remark     string         `json:"remark"`
	Items      []BillItemForm `json:"items"`
}

// PaymentForm 是收付款单入参。
type PaymentForm struct {
	PartnerID  idgen.ID `json:"partnerId"`
	Direction  string   `json:"direction"`
	DocDate    *string  `json:"docDate"`
	AmountCent int64    `json:"amountCent"`
	Method     string   `json:"method"`
	Account    string   `json:"account"`
	Remark     string   `json:"remark"`
}

// SettleForm 是核销入参。
type SettleForm struct {
	SettleType string   `json:"settleType"`
	BillAID    idgen.ID `json:"billAId"`
	BillBID    idgen.ID `json:"billBId"`
	PaymentID  idgen.ID `json:"paymentId"`
	AmountCent int64    `json:"amountCent"`
	SettleDate *string  `json:"settleDate"`
	Remark     string   `json:"remark"`
}

// GenerateForm 是「从单据生成账单」入参：一张源单据最多生成一张账单。
type GenerateForm struct {
	DocType string     `json:"docType"`
	DocIDs  []idgen.ID `json:"docIds"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	From     *time.Time
	To       *time.Time
	AsOf     *time.Time
	Partner  idgen.ID
	Family   string
	Page     int
	PageSize int
}

// AgingAlertRow 是账龄报警簿的一行：一张已生效、未结清且逾期超过阈值的账单。
type AgingAlertRow struct {
	ID          idgen.ID `json:"id"`
	Code        string   `json:"code"`
	PartnerID   idgen.ID `json:"partnerId"`
	PartnerName string   `json:"partnerName"`
	Direction   string   `json:"direction"`
	DocDate     string   `json:"docDate"`
	DueDate     *string  `json:"dueDate"`
	OverdueDays int      `json:"overdueDays"`
	BalanceCent int64    `json:"balanceCent"`
	Period      string   `json:"period"`
}

// AgingAlertView 是账龄报警簿的汇总 + 明细。
type AgingAlertView struct {
	AsOf        string          `json:"asOf"`
	OverdueDays int             `json:"overdueDays"`
	Rows        []AgingAlertRow `json:"rows"`
	TotalCent   int64           `json:"totalCent"`
	Count       int             `json:"count"`
	OldestDays  int             `json:"oldestDays"`
}
