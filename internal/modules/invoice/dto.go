package invoice

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// Form 是新增 / 修改发票的请求体。金额是分，前端负责元→分换算。
// code 不接受请求：单号由 bizdoc 在服务端按日取号。
type Form struct {
	Direction  string   `json:"direction" binding:"max=16"`
	InvoiceNo  string   `json:"invoiceNo" binding:"max=64"`
	PartnerID  idgen.ID `json:"partnerId"`
	DocDate    *string  `json:"docDate"`
	AmountCent int64    `json:"amountCent"`
	TaxCent    int64    `json:"taxCent"`
	OwnerID    idgen.ID `json:"ownerId"`
	Remark     string   `json:"remark"`
}

// LinkForm 是新增勾稽关系的请求体。docType 可省略，省略时按发票方向推导。
type LinkForm struct {
	DocType    string   `json:"docType" binding:"max=32"`
	DocID      idgen.ID `json:"docId"`
	AmountCent int64    `json:"amountCent"`
	// Settle 由前端在暂估入库单上显式勾选；为 true 时允许金额与暂估价不同并触发成本回冲。
	Settle bool `json:"settle"`
}

// ListQuery 是列表筛选条件；From / To 均为闭区间。
type ListQuery struct {
	Keyword   string
	Direction string
	PartnerID idgen.ID
	Status    string
	From      *time.Time
	To        *time.Time
	Page      int
	PageSize  int
}

// View 是列表与详情共用的返回体；ID 一律字符串。
type View struct {
	ID           idgen.ID     `json:"id"`
	Code         string       `json:"code"`
	InvoiceNo    string       `json:"invoiceNo"`
	Direction    string       `json:"direction"`
	PartnerID    idgen.ID     `json:"partnerId"`
	PartnerCode  string       `json:"partnerCode"`
	PartnerName  string       `json:"partnerName"`
	DocDate      time.Time    `json:"docDate"`
	AmountCent   int64        `json:"amountCent"`
	TaxCent      int64        `json:"taxCent"`
	Status       string       `json:"status"`
	OwnerID      idgen.ID     `json:"ownerId"`
	OwnerName    string       `json:"ownerName"`
	Period       string       `json:"period"`
	Remark       string       `json:"remark"`
	IssueStatus  string       `json:"issueStatus"`
	IssuedNo     string       `json:"issuedNo"`
	IssuedAt     *time.Time   `json:"issuedAt,omitempty"`
	IssueMessage string       `json:"issueMessage"`
	LinkedCent   int64        `json:"linkedCent"`
	LinkCount    int          `json:"linkCount"`
	Actions      []string     `json:"actions"`
	Editable     bool         `json:"editable"`
	Links        []LinkView   `json:"links,omitempty"`
	Adjustments  []AdjustView `json:"adjustments,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

// LinkView 是勾稽行的展示视图，附带被勾单据的当前开票进度（只读回查 biz_stock_doc）。
type LinkView struct {
	ID              idgen.ID  `json:"id"`
	DocType         string    `json:"docType"`
	DocID           idgen.ID  `json:"docId"`
	DocCode         string    `json:"docCode"`
	DocDate         time.Time `json:"docDate"`
	AmountCent      int64     `json:"amountCent"`
	AdjustCent      int64     `json:"adjustCent"`
	CogsCent        int64     `json:"cogsCent"`
	WasEstimated    bool      `json:"wasEstimated"`
	Settle          bool      `json:"settle"`
	TotalAmountCent int64     `json:"totalAmountCent"`
	InvoicedCent    int64     `json:"invoicedCent"`
	RemainingCent   int64     `json:"remainingCent"`
	Estimated       bool      `json:"estimated"`
}

// AdjustView 是暂估成本差额的展示视图。
type AdjustView struct {
	ID            idgen.ID `json:"id"`
	LinkID        idgen.ID `json:"linkId"`
	GoodsID       idgen.ID `json:"goodsId"`
	GoodsName     string   `json:"goodsName"`
	WarehouseID   idgen.ID `json:"warehouseId"`
	WarehouseName string   `json:"warehouseName"`
	BatchID       idgen.ID `json:"batchId"`
	BatchNo       string   `json:"batchNo"`
	AmountCent    int64    `json:"amountCent"`
	CogsCent      int64    `json:"cogsCent"`
}

// AvailableDocView 是可勾稽的出入库单候选。
type AvailableDocView struct {
	ID              idgen.ID  `json:"id"`
	Code            string    `json:"code"`
	DocType         string    `json:"docType"`
	DocDate         time.Time `json:"docDate"`
	PartnerID       idgen.ID  `json:"partnerId"`
	PartnerName     string    `json:"partnerName"`
	TotalAmountCent int64     `json:"totalAmountCent"`
	InvoicedCent    int64     `json:"invoicedCent"`
	RemainingCent   int64     `json:"remainingCent"`
	Estimated       bool      `json:"estimated"`
}
