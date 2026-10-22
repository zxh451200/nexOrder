package reportset

import "fmt"

// 本文件是数据集清单：进销存要报表的七张表，各自的维度 / 度量 / 过滤列在此定死。
//
// 三条口径（改这里之前先看）：
//  1. 表名与列名以 migrations/business 冻结的 DDL 为准，本包只做读取，不建列。
//     缺列就停下汇报，不要为了出一张报表去改迁移。
//  2. 明细表（*_item）与主表按 doc_id + tenant_id 连接，租户条件写在 ON 上：
//     跨租户的行连不上，也就不会被算进任何人的合计。
//  3. 一个数据集里**不混用两种粒度的 SUM**：连了明细表之后，主表金额会在每个明细行上重复，
//     所以单据级只用 COUNT(DISTINCT 主键)，行级金额只取明细表的列。
//     这条是报表最容易出错的地方，写在注册处让下次改动的人一眼看见。

func init() {
	registerSales()
	registerPurchase()
	registerStockBalance()
	registerStockLedger()
	registerBillAging()
	registerSalesReturn()
	registerPurchaseReturn()
	registerInvoice()
	registerAssembly()
	registerCostAdjust()
}

// 常用限定列（写一次，多处复用，避免手抄错列名）。
const (
	salesMain    = "biz_sales"
	purchaseMain = "biz_purchase"
	billMain     = "biz_bill"
	ledgerMain   = "biz_stock_ledger"
	stockMain    = "biz_stock"
	salesRet     = "biz_sales_return"
	purchaseRet  = "biz_purchase_return"
)

func col(table, c string) string { return table + "." + c }

// agingBucketExpr 账龄分档。两引擎各写一份：
// MySQL 用 DATEDIFF(今天, 到期日) 取逾期天数；PostgreSQL 里 date 相减本身就是整数天。
// 分档边界与 internal/modules/finance 的账龄表完全一致，两张报表对不上数就是事故。
func agingBucketExpr(due string) Expr {
	const head = "CASE WHEN %s IS NULL THEN 'not_due' WHEN %s <= 0 THEN 'not_due' WHEN %s <= 30 THEN '1_30' WHEN %s <= 60 THEN '31_60' WHEN %s <= 90 THEN '61_90' ELSE 'over_90' END"
	return func(e Engine) string {
		days := "DATEDIFF(CURDATE(), " + due + ")"
		if e == EnginePostgres {
			days = "(CURRENT_DATE - " + due + ")"
		}
		return fmt.Sprintf(head, due, days, days, days, days)
	}
}

// registerSales 销售汇总：主表 biz_sales，明细 biz_sales_item。
func registerSales() {
	item := "si"
	Register(Dataset{
		Name: "sales_summary", Title: "销售汇总", Main: salesMain,
		Joins: []Join{{Table: "biz_sales_item", Alias: item,
			On:   item + ".doc_id = " + col(salesMain, "id") + " AND " + item + ".tenant_id = " + col(salesMain, "tenant_id"),
			Left: true}},
		SoftDelete: true,
		OwnerCol:   col(salesMain, "owner_id"), DeptCol: col(salesMain, "dept_id"),
		Dims: []Dim{
			{Name: "customer", Ref: col(salesMain, "customer_id"), Alias: "customer_id", Label: "report.dim.customer", Lookup: "partner", Kind: KindInt},
			{Name: "warehouse", Ref: col(salesMain, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "owner", Ref: col(salesMain, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(salesMain, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "status", Ref: col(salesMain, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "period", Ref: col(salesMain, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: "doc_month", Expr: MonthBucket(col(salesMain, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "doc_day", Expr: DayBucket(col(salesMain, "doc_date")), Alias: "doc_day", Label: "report.dim.docDay", Kind: KindBucket},
			{Name: "goods", Ref: col(item, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "uom", Ref: col(item, "uom"), Alias: "uom", Label: "report.dim.uom", Kind: KindText},
		},
		Metrics: []Metric{
			{Name: "amount_cent", Expr: Sum(col(item, "amount_cent")), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "tax_cent", Expr: Sum(col(item, "tax_cent")), Alias: "tax_cent", Label: "report.metric.tax", Unit: UnitCent},
			{Name: "discount_cent", Expr: Sum(col(item, "discount_cent")), Alias: "discount_cent", Label: "report.metric.discount", Unit: UnitCent},
			{Name: "gross_cent", Expr: Sum(col(item, "amount_cent") + " + " + col(item, "tax_cent") + " - " + col(item, "discount_cent")),
				Alias: "gross_cent", Label: "report.metric.gross", Unit: UnitCent},
			{Name: "qty_milli", Expr: Sum(col(item, "qty_milli")), Alias: "qty_milli", Label: "report.metric.qty", Unit: UnitMilli},
			{Name: "delivered_milli", Expr: Sum(col(item, "delivered_milli")), Alias: "delivered_milli", Label: "report.metric.delivered", Unit: UnitMilli},
			{Name: "doc_count", Expr: CountDocs(col(salesMain, "id")), Alias: "doc_count", Label: "report.metric.docCount", Unit: UnitCount},
			{Name: "line_count", Expr: CountRows(col(item, "id")), Alias: "line_count", Label: "report.metric.lineCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(salesMain, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "period", Ref: col(salesMain, "period"), Kind: KindCode, Label: "report.filter.period"},
			{Name: "status", Ref: col(salesMain, "status"), Kind: KindCode, Label: "report.filter.status"},
			{Name: "customer", Ref: col(salesMain, "customer_id"), Kind: KindInt, Label: "report.dim.customer"},
			{Name: "warehouse", Ref: col(salesMain, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "owner", Ref: col(salesMain, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "goods", Ref: col(item, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "line_amount", Ref: col(item, "amount_cent"), Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}

// registerPurchase 采购汇总：与销售的形状一致，只把客户换成供应商。
// 两条链同构是这套白名单能复用维度的前提。
func registerPurchase() {
	item := "pi"
	Register(Dataset{
		Name: "purchase_summary", Title: "采购汇总", Main: purchaseMain,
		Joins: []Join{{Table: "biz_purchase_item", Alias: item,
			On:   item + ".doc_id = " + col(purchaseMain, "id") + " AND " + item + ".tenant_id = " + col(purchaseMain, "tenant_id"),
			Left: true}},
		SoftDelete: true,
		OwnerCol:   col(purchaseMain, "owner_id"), DeptCol: col(purchaseMain, "dept_id"),
		Dims: []Dim{
			{Name: "supplier", Ref: col(purchaseMain, "supplier_id"), Alias: "supplier_id", Label: "report.dim.supplier", Lookup: "partner", Kind: KindInt},
			{Name: "warehouse", Ref: col(purchaseMain, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "owner", Ref: col(purchaseMain, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(purchaseMain, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "status", Ref: col(purchaseMain, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "period", Ref: col(purchaseMain, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: "doc_month", Expr: MonthBucket(col(purchaseMain, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "doc_day", Expr: DayBucket(col(purchaseMain, "doc_date")), Alias: "doc_day", Label: "report.dim.docDay", Kind: KindBucket},
			{Name: "goods", Ref: col(item, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "uom", Ref: col(item, "uom"), Alias: "uom", Label: "report.dim.uom", Kind: KindText},
		},
		Metrics: []Metric{
			{Name: "amount_cent", Expr: Sum(col(item, "amount_cent")), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "tax_cent", Expr: Sum(col(item, "tax_cent")), Alias: "tax_cent", Label: "report.metric.tax", Unit: UnitCent},
			{Name: "discount_cent", Expr: Sum(col(item, "discount_cent")), Alias: "discount_cent", Label: "report.metric.discount", Unit: UnitCent},
			{Name: "received_milli", Expr: Sum(col(item, "received_milli")), Alias: "received_milli", Label: "report.metric.received", Unit: UnitMilli},
			{Name: "qty_milli", Expr: Sum(col(item, "qty_milli")), Alias: "qty_milli", Label: "report.metric.qty", Unit: UnitMilli},
			{Name: "doc_count", Expr: CountDocs(col(purchaseMain, "id")), Alias: "doc_count", Label: "report.metric.docCount", Unit: UnitCount},
			{Name: "line_count", Expr: CountRows(col(item, "id")), Alias: "line_count", Label: "report.metric.lineCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(purchaseMain, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "period", Ref: col(purchaseMain, "period"), Kind: KindCode, Label: "report.filter.period"},
			{Name: "status", Ref: col(purchaseMain, "status"), Kind: KindCode, Label: "report.filter.status"},
			{Name: "supplier", Ref: col(purchaseMain, "supplier_id"), Kind: KindInt, Label: "report.dim.supplier"},
			{Name: "warehouse", Ref: col(purchaseMain, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "owner", Ref: col(purchaseMain, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "goods", Ref: col(item, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "line_amount", Ref: col(item, "amount_cent"), Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}

// registerStockBalance 库存结存。
//
// 注意：biz_stock 是**当前快照**（按 goods/warehouse/batch 一行），表里没有 owner_id/dept_id，
// 也没有单据日期，因此这个数据集无法按操作者的数据范围裁剪（Scoped() 为 false）。
// 这是表结构决定的事实，接口会把它如实回给前端，不假装裁过。
func registerStockBalance() {
	batch := "b"
	Register(Dataset{
		Name: "stock_balance", Title: "库存结存", Main: stockMain,
		Joins: []Join{{Table: "biz_batch", Alias: batch,
			On:   batch + ".id = " + col(stockMain, "batch_id") + " AND " + batch + ".tenant_id = " + col(stockMain, "tenant_id"),
			Left: true}},
		Dims: []Dim{
			{Name: "goods", Ref: col(stockMain, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "warehouse", Ref: col(stockMain, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "batch", Ref: col(stockMain, "batch_id"), Alias: "batch_id", Label: "report.dim.batch", Lookup: "batch", Kind: KindInt},
			{Name: "batch_no", Ref: col(batch, "batch_no"), Alias: "batch_no", Label: "report.dim.batchNo", Kind: KindText},
		},
		Metrics: []Metric{
			{Name: "qty_milli", Expr: Sum(col(stockMain, "qty_milli")), Alias: "qty_milli", Label: "report.metric.qty", Unit: UnitMilli},
			// 库存金额 = Σ(数量 × 移动加权成本)。分子先乘后除，只在最后做一次整数除，
			// 避免逐行除带来的累积截断；MySQL 用 DIV、PostgreSQL 用 / 保证不出现 decimal 中间量。
			{Name: "value_cent", Expr: intDiv("SUM("+col(stockMain, "qty_milli")+"*"+col(stockMain, "avg_unit_cost_micro")+")", 100000),
				Alias: "value_cent", Label: "report.metric.stockValue", Unit: UnitCent},
			{Name: "sku_count", Expr: CountDocs(col(stockMain, "goods_id")), Alias: "sku_count", Label: "report.metric.skuCount", Unit: UnitCount},
			{Name: "line_count", Expr: CountRows(col(stockMain, "id")), Alias: "line_count", Label: "report.metric.lineCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "goods", Ref: col(stockMain, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "warehouse", Ref: col(stockMain, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "batch", Ref: col(stockMain, "batch_id"), Kind: KindInt, Label: "report.dim.batch"},
			{Name: "qty", Ref: col(stockMain, "qty_milli"), Kind: KindNum, Label: "report.filter.qty"},
		},
	})
}

// registerStockLedger 出入库流水：biz_stock_ledger 每行一笔库存变动，带 owner_id/dept_id，
// 因此这张表可以按数据范围裁剪（先裁剪、后聚合在这里是真发生的）。
func registerStockLedger() {
	Register(Dataset{
		Name: "stock_ledger_flow", Title: "出入库流水", Main: ledgerMain,
		OwnerCol: col(ledgerMain, "owner_id"), DeptCol: col(ledgerMain, "dept_id"),
		Dims: []Dim{
			{Name: "doc_type", Ref: col(ledgerMain, "doc_type"), Alias: "doc_type", Label: "report.dim.docType", Dict: "biz_stock_doc_type", Kind: KindCode},
			{Name: "origin_doc_type", Ref: col(ledgerMain, "origin_doc_type"), Alias: "origin_doc_type", Label: "report.dim.originDocType", Dict: "biz_doc_type", Kind: KindCode},
			{Name: "goods", Ref: col(ledgerMain, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "warehouse", Ref: col(ledgerMain, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "batch", Ref: col(ledgerMain, "batch_id"), Alias: "batch_id", Label: "report.dim.batch", Lookup: "batch", Kind: KindInt},
			{Name: "owner", Ref: col(ledgerMain, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(ledgerMain, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			// 流水表只有 created_at（过账时刻）没有 doc_date，分桶按过账时间。
			{Name: "flow_month", Expr: MonthBucket(col(ledgerMain, "created_at")), Alias: "flow_month", Label: "report.dim.flowMonth", Kind: KindBucket},
			{Name: "flow_day", Expr: DayBucket(col(ledgerMain, "created_at")), Alias: "flow_day", Label: "report.dim.flowDay", Kind: KindBucket},
			// 方向不是列，是数量的符号：流水用正负数表示进出（红字冲销也是负数）。
			{Name: "sign", Expr: func(e Engine) string {
				return "CASE WHEN " + col(ledgerMain, "qty_milli") + " >= 0 THEN 'in' ELSE 'out' END"
			}, Alias: "direction", Label: "report.dim.direction", Kind: KindCode},
		},
		Metrics: []Metric{
			{Name: "in_milli", Expr: SumCase(col(ledgerMain, "qty_milli")+" > 0", col(ledgerMain, "qty_milli")),
				Alias: "in_milli", Label: "report.metric.inQty", Unit: UnitMilli},
			{Name: "out_milli", Expr: SumCase(col(ledgerMain, "qty_milli")+" < 0", "-"+col(ledgerMain, "qty_milli")),
				Alias: "out_milli", Label: "report.metric.outQty", Unit: UnitMilli},
			{Name: "net_milli", Expr: Sum(col(ledgerMain, "qty_milli")), Alias: "net_milli", Label: "report.metric.netQty", Unit: UnitMilli},
			{Name: "amount_cent", Expr: Sum(col(ledgerMain, "amount_cent")), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "flow_count", Expr: CountRows(col(ledgerMain, "id")), Alias: "flow_count", Label: "report.metric.flowCount", Unit: UnitCount},
			{Name: "doc_count", Expr: CountDocs(col(ledgerMain, "doc_id")), Alias: "doc_count", Label: "report.metric.docCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "created_at", Ref: col(ledgerMain, "created_at"), Kind: KindDate, Label: "report.filter.createdAt"},
			{Name: "doc_type", Ref: col(ledgerMain, "doc_type"), Kind: KindCode, Label: "report.dim.docType"},
			{Name: "goods", Ref: col(ledgerMain, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "warehouse", Ref: col(ledgerMain, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "owner", Ref: col(ledgerMain, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "doc", Ref: col(ledgerMain, "doc_id"), Kind: KindInt, Label: "report.filter.doc"},
			{Name: "qty", Ref: col(ledgerMain, "qty_milli"), Kind: KindNum, Label: "report.filter.qty"},
		},
	})
}

// registerBillAging 往来账龄：biz_bill 一张表里放应收/应付/预收/预付，direction 区分。
// 未核销余额用 SUM(amount_cent - settled_cent)，与 internal/modules/finance 的账龄表同一口径。
func registerBillAging() {
	Register(Dataset{
		Name: "bill_aging", Title: "往来账龄", Main: billMain,
		SoftDelete: true,
		OwnerCol:   col(billMain, "owner_id"), DeptCol: col(billMain, "dept_id"),
		Dims: []Dim{
			{Name: "partner", Ref: col(billMain, "partner_id"), Alias: "partner_id", Label: "report.dim.partner", Lookup: "partner", Kind: KindInt},
			{Name: "direction", Ref: col(billMain, "direction"), Alias: "direction", Label: "report.dim.direction", Dict: "biz_finance_direction", Kind: KindCode},
			{Name: "status", Ref: col(billMain, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "currency", Ref: col(billMain, "currency"), Alias: "currency", Label: "report.dim.currency", Kind: KindText},
			{Name: "period", Ref: col(billMain, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: "owner", Ref: col(billMain, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(billMain, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "doc_month", Expr: MonthBucket(col(billMain, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "due_month", Expr: MonthBucket(col(billMain, "due_date")), Alias: "due_month", Label: "report.dim.dueMonth", Kind: KindBucket},
			{Name: "aging_bucket", Expr: agingBucketExpr(col(billMain, "due_date")), Alias: "aging_bucket", Label: "report.dim.agingBucket", Kind: KindCode},
		},
		Metrics: []Metric{
			{Name: "amount_cent", Expr: Sum(col(billMain, "amount_cent")), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "settled_cent", Expr: Sum(col(billMain, "settled_cent")), Alias: "settled_cent", Label: "report.metric.settled", Unit: UnitCent},
			{Name: "open_cent", Expr: Sum(col(billMain, "amount_cent") + " - " + col(billMain, "settled_cent")),
				Alias: "open_cent", Label: "report.metric.open", Unit: UnitCent},
			{Name: "bill_count", Expr: CountDocs(col(billMain, "id")), Alias: "bill_count", Label: "report.metric.billCount", Unit: UnitCount},
			// 逾期笔数：CASE 条件里的日期差本身分方言，所以整个度量按引擎给两份。
			{Name: "overdue_count", Expr: func(e Engine) string {
				return "SUM(CASE WHEN " + col(billMain, "due_date") + " IS NOT NULL AND " +
					daysOverdueExpr(col(billMain, "due_date"), e) + " > 0 THEN 1 ELSE 0 END)"
			}, Alias: "overdue_count", Label: "report.metric.overdueCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(billMain, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "due_date", Ref: col(billMain, "due_date"), Kind: KindDate, Label: "report.filter.dueDate"},
			{Name: "direction", Ref: col(billMain, "direction"), Kind: KindCode, Label: "report.dim.direction"},
			{Name: "status", Ref: col(billMain, "status"), Kind: KindCode, Label: "report.filter.settledStatus"},
			{Name: "partner", Ref: col(billMain, "partner_id"), Kind: KindInt, Label: "report.dim.partner"},
			{Name: "owner", Ref: col(billMain, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "amount", Ref: col(billMain, "amount_cent"), Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}

// daysOverdueExpr 逾期天数表达式（只给注册表内部拼装条件用，不对外暴露）。
func daysOverdueExpr(due string, e Engine) string {
	if e == EnginePostgres {
		return "(CURRENT_DATE - " + due + ")"
	}
	return "DATEDIFF(CURDATE(), " + due + ")"
}

// registerInvoice 发票汇总：主表 biz_invoice，无明细，金额即价税合计。
func registerInvoice() {
	const main = "biz_invoice"
	Register(Dataset{
		Name: "invoice_summary", Title: "发票汇总", Main: main,
		SoftDelete: true,
		OwnerCol:   col(main, "owner_id"), DeptCol: col(main, "dept_id"),
		Dims: []Dim{
			{Name: "partner", Ref: col(main, "partner_id"), Alias: "partner_id", Label: "report.dim.partner", Lookup: "partner", Kind: KindInt},
			{Name: "direction", Ref: col(main, "direction"), Alias: "direction", Label: "report.dim.direction", Dict: "biz_invoice_direction", Kind: KindCode},
			{Name: "status", Ref: col(main, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "period", Ref: col(main, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: "owner", Ref: col(main, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(main, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "doc_month", Expr: MonthBucket(col(main, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "doc_day", Expr: DayBucket(col(main, "doc_date")), Alias: "doc_day", Label: "report.dim.docDay", Kind: KindBucket},
		},
		Metrics: []Metric{
			{Name: "amount_cent", Expr: Sum(col(main, "amount_cent")), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "tax_cent", Expr: Sum(col(main, "tax_cent")), Alias: "tax_cent", Label: "report.metric.tax", Unit: UnitCent},
			{Name: "doc_count", Expr: CountDocs(col(main, "id")), Alias: "doc_count", Label: "report.metric.docCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(main, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "direction", Ref: col(main, "direction"), Kind: KindCode, Label: "report.dim.direction"},
			{Name: "status", Ref: col(main, "status"), Kind: KindCode, Label: "report.filter.status"},
			{Name: "partner", Ref: col(main, "partner_id"), Kind: KindInt, Label: "report.dim.partner"},
			{Name: "owner", Ref: col(main, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "amount", Ref: col(main, "amount_cent"), Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}

// registerAssembly 组装/拆装汇总：按组件明细统计用量与成本，主表按成品/单据聚合。
func registerAssembly() {
	const main = "biz_assembly"
	item := "ai"
	Register(Dataset{
		Name: "assembly_summary", Title: "组装汇总", Main: main,
		Joins: []Join{{Table: "biz_assembly_item", Alias: item,
			On:   item + ".doc_id = " + col(main, "id") + " AND " + item + ".tenant_id = " + col(main, "tenant_id"),
			Left: true}},
		SoftDelete: true,
		OwnerCol:   col(main, "owner_id"), DeptCol: col(main, "dept_id"),
		Dims: []Dim{
			{Name: "doc_type", Ref: col(main, "doc_type"), Alias: "doc_type", Label: "report.dim.docType", Dict: "biz_assembly_type", Kind: KindCode},
			{Name: "product", Ref: col(main, "product_id"), Alias: "product_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "warehouse", Ref: col(main, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "owner", Ref: col(main, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(main, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "status", Ref: col(main, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "period", Ref: col(main, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: "doc_month", Expr: MonthBucket(col(main, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "goods", Ref: col(item, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "direction", Ref: col(item, "direction"), Alias: "direction", Label: "report.dim.direction", Kind: KindCode},
		},
		Metrics: []Metric{
			{Name: "qty_milli", Expr: Sum(col(item, "qty_milli")), Alias: "qty_milli", Label: "report.metric.qty", Unit: UnitMilli},
			{Name: "amount_cent", Expr: Sum(col(item, "amount_cent")), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "cost_cent", Expr: intDiv("SUM("+col(item, "qty_milli")+"*"+col(item, "unit_cost_micro")+")", 100000),
				Alias: "cost_cent", Label: "report.metric.cost", Unit: UnitCent},
			{Name: "doc_count", Expr: CountDocs(col(main, "id")), Alias: "doc_count", Label: "report.metric.docCount", Unit: UnitCount},
			{Name: "line_count", Expr: CountRows(col(item, "id")), Alias: "line_count", Label: "report.metric.lineCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(main, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "doc_type", Ref: col(main, "doc_type"), Kind: KindCode, Label: "report.dim.docType"},
			{Name: "status", Ref: col(main, "status"), Kind: KindCode, Label: "report.filter.status"},
			{Name: "product", Ref: col(main, "product_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "warehouse", Ref: col(main, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "owner", Ref: col(main, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "goods", Ref: col(item, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "line_amount", Ref: col(item, "amount_cent"), Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}

// registerCostAdjust 成本调价汇总：只统计已生效的调价明细，金额为调整额（可为负）。
func registerCostAdjust() {
	const main = "biz_cost_adjust"
	item := "ci"
	Register(Dataset{
		Name: "cost_adjust_summary", Title: "成本调价汇总", Main: main,
		Joins: []Join{{Table: "biz_cost_adjust_item", Alias: item,
			On:   item + ".doc_id = " + col(main, "id") + " AND " + item + ".tenant_id = " + col(main, "tenant_id"),
			Left: true}},
		SoftDelete: true,
		OwnerCol:   col(main, "owner_id"), DeptCol: col(main, "dept_id"),
		Dims: []Dim{
			{Name: "warehouse", Ref: col(main, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "owner", Ref: col(main, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(main, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "status", Ref: col(main, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "period", Ref: col(main, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: "doc_month", Expr: MonthBucket(col(main, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "reason", Ref: col(main, "reason"), Alias: "reason", Label: "report.dim.reason", Kind: KindText},
			{Name: "goods", Ref: col(item, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "batch", Ref: col(item, "batch_id"), Alias: "batch_id", Label: "report.dim.batch", Lookup: "batch", Kind: KindInt},
		},
		Metrics: []Metric{
			{Name: "adjust_cent", Expr: Sum(col(item, "adjust_cent")), Alias: "adjust_cent", Label: "report.metric.adjust", Unit: UnitCent},
			{Name: "qty_milli", Expr: Sum(col(item, "qty_milli")), Alias: "qty_milli", Label: "report.metric.qty", Unit: UnitMilli},
			{Name: "doc_count", Expr: CountDocs(col(main, "id")), Alias: "doc_count", Label: "report.metric.docCount", Unit: UnitCount},
			{Name: "line_count", Expr: CountRows(col(item, "id")), Alias: "line_count", Label: "report.metric.lineCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(main, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "status", Ref: col(main, "status"), Kind: KindCode, Label: "report.filter.status"},
			{Name: "warehouse", Ref: col(main, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "owner", Ref: col(main, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "goods", Ref: col(item, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "batch", Ref: col(item, "batch_id"), Kind: KindInt, Label: "report.dim.batch"},
			{Name: "reason", Ref: col(main, "reason"), Kind: KindText, Label: "report.dim.reason"},
			{Name: "adjust_amount", Ref: col(item, "adjust_cent"), Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}

// registerSalesReturn 销售退货汇总。
func registerSalesReturn() {
	registerReturnDoc(salesRet, "sales_return_summary", "销售退货汇总", "customer_id", "customer",
		"biz_sales_return_item", "sri")
}

// registerPurchaseReturn 采购退货汇总。
func registerPurchaseReturn() {
	registerReturnDoc(purchaseRet, "purchase_return_summary", "采购退货汇总", "supplier_id", "supplier",
		"biz_purchase_return_item", "pri")
}

// registerReturnDoc 两张退货单同构，用一份定义生成，避免列名抄漏一处（返工项里最常见的那种分叉）。
// 往来回写在 biz_partner（customer/supplier 都由 roles 标记），所以两种维度的名称解析种类相同。
// reason 是两张退货单都有的列（VARCHAR(255) NOT NULL），故写死在这里而不是当参数传。
func registerReturnDoc(main, name, title, partnerCol, partnerDim, itemTable, itemAlias string) {
	const reasonCol = "reason"
	ic := col(itemAlias, "id")
	iq := col(itemAlias, "qty_milli")
	ia := col(itemAlias, "amount_cent")
	Register(Dataset{
		Name: name, Title: title, Main: main,
		Joins: []Join{{Table: itemTable, Alias: itemAlias,
			On:   itemAlias + ".doc_id = " + col(main, "id") + " AND " + itemAlias + ".tenant_id = " + col(main, "tenant_id"),
			Left: true}},
		SoftDelete: true,
		OwnerCol:   col(main, "owner_id"), DeptCol: col(main, "dept_id"),
		Dims: []Dim{
			{Name: partnerDim, Ref: col(main, partnerCol), Alias: partnerCol, Label: "report.dim." + partnerDim, Lookup: "partner", Kind: KindInt},
			{Name: "warehouse", Ref: col(main, "warehouse_id"), Alias: "warehouse_id", Label: "report.dim.warehouse", Lookup: "warehouse", Kind: KindInt},
			{Name: "owner", Ref: col(main, "owner_id"), Alias: "owner_id", Label: "report.dim.owner", Lookup: "user", Kind: KindInt},
			{Name: "dept", Ref: col(main, "dept_id"), Alias: "dept_id", Label: "report.dim.dept", Lookup: "dept", Kind: KindInt},
			{Name: "status", Ref: col(main, "status"), Alias: "status", Label: "report.dim.status", Dict: "biz_doc_status", Kind: KindCode},
			{Name: "period", Ref: col(main, "period"), Alias: "period", Label: "report.dim.period", Kind: KindCode},
			{Name: reasonCol, Ref: col(main, reasonCol), Alias: reasonCol, Label: "report.dim.returnReason", Kind: KindText},
			{Name: "reason_code", Ref: col(main, "reason_code"), Alias: "reason_code", Label: "report.dim.returnReasonCode", Dict: "biz_return_reason", Kind: KindCode},
			{Name: "doc_month", Expr: MonthBucket(col(main, "doc_date")), Alias: "doc_month", Label: "report.dim.docMonth", Kind: KindBucket},
			{Name: "doc_day", Expr: DayBucket(col(main, "doc_date")), Alias: "doc_day", Label: "report.dim.docDay", Kind: KindBucket},
			{Name: "goods", Ref: col(itemAlias, "goods_id"), Alias: "goods_id", Label: "report.dim.goods", Lookup: "goods", Kind: KindInt},
			{Name: "uom", Ref: col(itemAlias, "uom"), Alias: "uom", Label: "report.dim.uom", Kind: KindText},
		},
		Metrics: []Metric{
			{Name: "amount_cent", Expr: Sum(ia), Alias: "amount_cent", Label: "report.metric.amount", Unit: UnitCent},
			{Name: "tax_cent", Expr: Sum(col(itemAlias, "tax_cent")), Alias: "tax_cent", Label: "report.metric.tax", Unit: UnitCent},
			{Name: "qty_milli", Expr: Sum(iq), Alias: "qty_milli", Label: "report.metric.qty", Unit: UnitMilli},
			{Name: "return_count", Expr: CountDocs(col(main, "id")), Alias: "return_count", Label: "report.metric.docCount", Unit: UnitCount},
			{Name: "line_count", Expr: CountRows(ic), Alias: "line_count", Label: "report.metric.lineCount", Unit: UnitCount},
		},
		Filters: []Filter{
			{Name: "doc_date", Ref: col(main, "doc_date"), Kind: KindDate, Label: "report.filter.docDate"},
			{Name: "period", Ref: col(main, "period"), Kind: KindCode, Label: "report.filter.period"},
			{Name: "status", Ref: col(main, "status"), Kind: KindCode, Label: "report.filter.status"},
			{Name: partnerDim, Ref: col(main, partnerCol), Kind: KindInt, Label: "report.dim." + partnerDim},
			{Name: "warehouse", Ref: col(main, "warehouse_id"), Kind: KindInt, Label: "report.dim.warehouse"},
			{Name: "owner", Ref: col(main, "owner_id"), Kind: KindInt, Label: "report.dim.owner"},
			{Name: "reason_code", Ref: col(main, "reason_code"), Kind: KindCode, Label: "report.dim.returnReasonCode"},
			{Name: "goods", Ref: col(itemAlias, "goods_id"), Kind: KindInt, Label: "report.dim.goods"},
			{Name: "line_amount", Ref: ia, Kind: KindNum, Label: "report.filter.lineAmount"},
		},
	})
}
