package voucher

// 科目映射是「业务单据 -> 财务科目」的唯一出处。
//
// 这里刻意不建科目表：中小企业常用的科目编码就这几组，做成配置表反而多一层维护；
// 需要按客户改科目时，改本文件（用户区）并重新构建即可，不碰框架区。
type account struct {
	Code string
	Name string
}

var (
	accInventory   = account{"1405", "库存商品"}
	accAP          = account{"2202", "应付账款"}
	accAR          = account{"1122", "应收账款"}
	accRevenue     = account{"6001", "主营业务收入"}
	accBank        = account{"1002", "银行存款"}
	accAdmin       = account{"6602", "管理费用"}
	accOtherIncome = account{"6051", "其他业务收入"}
	accCOGS        = account{"6401", "主营业务成本"}
)

// sourceMeta 是一种可生成凭证的业务单据。
type sourceMeta struct {
	Label string
	// Table 为空表示该类型需要特殊查询（到票调整）。
	Table string
}

var sources = map[string]sourceMeta{
	"purchase_in":     {Label: "采购入库", Table: "biz_stock_doc"},
	"sales_out":       {Label: "销售出库", Table: "biz_stock_doc"},
	"sales_return":    {Label: "销售退货", Table: "biz_sales_return"},
	"purchase_return": {Label: "采购退货", Table: "biz_purchase_return"},
	"payment":         {Label: "收付款", Table: "biz_payment"},
	"expense":         {Label: "费用/其他收入", Table: "biz_expense"},
	"invoice_adjust":  {Label: "到票成本调整"},
}
