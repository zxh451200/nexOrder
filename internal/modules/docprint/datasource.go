package docprint

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 打印数据源注册表。
//
// 为什么不 import sales/purchase/stock/finance 这些模块去拿数据：
// 打印要的是「单据长什么样」，不是「单据怎么算」，跨泳道 import 会把三条并行链路缝在一起，
// 任何一边重构都会打断打印。所以这里只读 biz_ 表，字段与倍率按 migrations/business 的定稿写死。
//
// 为什么字段要写成注册表而不是让模板随便填列名：
// 模板是用户在后台配的。列名/表达式若来自请求，就是 SQL 注入的入口；
// 元素只能引用这里注册过的 key，SQL 里出现的表达式全部出自本文件。
type Field struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Kind   Kind   `json:"kind"`
	Col    string `json:"-"` // SQL 表达式（注册表写死）
	Weight int    `json:"weight"`
}

type tableSpec struct {
	Table      string
	Joins      []string
	Filter     string // 附加条件（写死，如 d.doc_type = 'sales_out'）
	SoftDelete bool   // 主表/明细是否带 deleted_at（单据主表都有，明细随主单生死不过滤）
	Fields     []Field
}

func (t tableSpec) keys() []string {
	out := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		out = append(out, f.Key)
	}
	return out
}

// DocMeta 是一种可打印单据的数据形状。
type DocMeta struct {
	DocType string      `json:"docType"`
	Title   string      `json:"title"`
	Main    tableSpec   `json:"-"`
	Lines   *tableSpec  `json:"-"`
	Agg     []Field     `json:"agg"`
	Fields  []FieldView `json:"main"` // 给设计器展示：main / lines / agg 三个命名空间
}

// FieldView 是设计器里的一个可选字段。
type FieldView struct {
	Namespace string `json:"namespace"` // main | lines | agg
	Key       string `json:"key"`
	Label     string `json:"label"`
	Kind      Kind   `json:"kind"`
}

func mainFields(s tableSpec) []FieldView {
	out := make([]FieldView, 0, len(s.Fields))
	for _, f := range s.Fields {
		out = append(out, FieldView{Namespace: "main", Key: f.Key, Label: f.Label, Kind: f.Kind})
	}
	return out
}

func lineFields(s *tableSpec) []FieldView {
	if s == nil {
		return nil
	}
	out := make([]FieldView, 0, len(s.Fields))
	for _, f := range s.Fields {
		out = append(out, FieldView{Namespace: "lines", Key: f.Key, Label: f.Label, Kind: f.Kind})
	}
	return out
}

func aggFields(fs []Field) []FieldView {
	out := make([]FieldView, 0, len(fs))
	for _, f := range fs {
		out = append(out, FieldView{Namespace: "agg", Key: f.Key, Label: f.Label, Kind: f.Kind})
	}
	return out
}

// 公共字段：所有单据主表都有（列名见 009~012 各迁移）。
func commonMainFields(extra ...Field) []Field {
	base := []Field{
		{Key: "code", Label: "单号", Kind: KindText, Col: "d.code"},
		{Key: "doc_date", Label: "单据日期", Kind: KindDate, Col: "d.doc_date"},
		{Key: "status", Label: "状态", Kind: KindText, Col: "d.status"},
		{Key: "period", Label: "会计期间", Kind: KindText, Col: "d.period"},
		{Key: "total_qty", Label: "总数量", Kind: KindQty, Col: "d.total_qty_milli"},
		{Key: "total_amount", Label: "总金额", Kind: KindMoney, Col: "d.total_amount_cent"},
		{Key: "owner_name", Label: "制单人", Kind: KindText, Col: "u.nickname"},
		{Key: "created_at", Label: "创建时间", Kind: KindTime, Col: "d.created_at"},
		{Key: "remark", Label: "备注", Kind: KindText, Col: "d.remark"},
	}
	return append(base, extra...)
}

// joinOwner 不带租户条件：sys_user 是平台表（用户 id 全局唯一），其余 JOIN 一律把
// tenant_id 写在 ON 上，避免跨租户同主键记录被拼进打印件。
const joinOwner = "LEFT JOIN sys_user u ON u.id = d.owner_id"

// joinOn 生成「按主表某列关联往来单位/仓库」的 JOIN 子句。列名出自本文件的注册表，不来自请求。
func joinOn(target, col, alias string) string {
	return fmt.Sprintf("LEFT JOIN %s %s ON %s.id = d.%s AND %s.tenant_id = d.tenant_id", target, alias, alias, col, alias)
}

const (
	joinGoods = "LEFT JOIN biz_goods g ON g.id = i.goods_id AND g.tenant_id = i.tenant_id"
	joinCat   = "LEFT JOIN biz_category c ON c.id = g.category_id AND c.tenant_id = g.tenant_id"
	joinSku   = "LEFT JOIN biz_goods_sku k ON k.id = i.sku_id AND k.tenant_id = i.tenant_id"
)

func partnerFields(prefix, label string) []Field {
	return []Field{
		{Key: prefix + "_code", Label: label + "编码", Kind: KindText, Col: "p.code"},
		{Key: prefix + "_name", Label: label + "名称", Kind: KindText, Col: "p.name"},
		{Key: prefix + "_contact", Label: label + "联系人", Kind: KindText, Col: "p.contact"},
		{Key: prefix + "_phone", Label: label + "电话", Kind: KindText, Col: "p.phone"},
		{Key: prefix + "_tax_no", Label: label + "税号", Kind: KindText, Col: "p.tax_no"},
		{Key: prefix + "_credit_code", Label: label + "统一社会信用代码", Kind: KindText, Col: "p.credit_code"},
	}
}

func warehouseFields() []Field {
	return []Field{
		{Key: "warehouse_code", Label: "仓库编码", Kind: KindText, Col: "w.code"},
		{Key: "warehouse_name", Label: "仓库名称", Kind: KindText, Col: "w.name"},
	}
}

// itemFields 是明细行的公共列（009~012 的 *_item 表结构一致）。
func itemFields(extra ...Field) []Field {
	base := []Field{
		{Key: "line_no", Label: "行号", Kind: KindInt, Col: "i.line_no", Weight: 1},
		{Key: "goods_code", Label: "商品编码", Kind: KindText, Col: "g.code", Weight: 3},
		{Key: "goods_name", Label: "商品名称", Kind: KindText, Col: "g.name", Weight: 5},
		{Key: "goods_spec", Label: "商品规格", Kind: KindText, Col: "g.spec", Weight: 3},
		{Key: "sku_code", Label: "规格编码", Kind: KindText, Col: "k.code", Weight: 2},
		{Key: "sku_spec", Label: "规格", Kind: KindText, Col: "k.spec", Weight: 3},
		{Key: "bar_code", Label: "条码", Kind: KindText, Col: "g.bar_code", Weight: 3},
		{Key: "category_name", Label: "分类", Kind: KindText, Col: "c.name", Weight: 3},
		{Key: "uom", Label: "单位", Kind: KindText, Col: "i.uom", Weight: 1},
		{Key: "qty", Label: "数量", Kind: KindQty, Col: "i.qty_milli", Weight: 2},
		{Key: "unit_price", Label: "单价", Kind: KindPrice, Col: "i.unit_price_micro", Weight: 2},
		{Key: "amount", Label: "金额", Kind: KindMoney, Col: "i.amount_cent", Weight: 3},
		{Key: "discount", Label: "折让", Kind: KindMoney, Col: "i.discount_cent", Weight: 2},
		{Key: "tax_rate", Label: "税率", Kind: KindRate, Col: "i.tax_rate_micro", Weight: 1},
		{Key: "tax", Label: "税额", Kind: KindMoney, Col: "i.tax_cent", Weight: 2},
		{Key: "line_remark", Label: "行备注", Kind: KindText, Col: "i.remark", Weight: 3},
	}
	return append(base, extra...)
}

// aggFor 是明细的服务端聚合：跨页合计与大写金额都从这里取，不由模板算表达式。
func aggFor(hasLines bool) []Field {
	fs := []Field{
		{Key: "total_amount", Label: "单据总金额", Kind: KindMoney},
		{Key: "total_qty", Label: "单据总数量", Kind: KindQty},
		{Key: "doc_count", Label: "单据数（批量时为 1）", Kind: KindInt},
		{Key: "amount_upper", Label: "总金额大写", Kind: KindText},
	}
	if hasLines {
		fs = append(fs,
			Field{Key: "line_count", Label: "行数", Kind: KindInt},
			Field{Key: "lines_amount", Label: "明细金额合计", Kind: KindMoney},
			Field{Key: "lines_tax", Label: "明细税额合计", Kind: KindMoney},
			Field{Key: "lines_qty", Label: "明细数量合计", Kind: KindQty},
		)
	}
	return fs
}

func docMeta(docType, title, mainTable, filter string, main []Field, lines *tableSpec) DocMeta {
	m := DocMeta{
		DocType: docType,
		Title:   title,
		Main:    tableSpec{Table: mainTable, Filter: filter, Fields: main, Joins: []string{joinOwner}, SoftDelete: true},
		Lines:   lines,
	}
	m.Agg = aggFor(lines != nil)
	m.Fields = append(mainFields(m.Main), lineFields(lines)...)
	m.Fields = append(m.Fields, aggFields(m.Agg)...)
	return m
}

// stockLineDoc 把 8 种库存单据收敛到 biz_stock_doc 一张表上（doc_type 区分），
// 明细共用 biz_stock_doc_item，所以字段注册表只写一份。
func stockLineDoc(docType, title string) DocMeta {
	main := commonMainFields(
		Field{Key: "doc_type", Label: "单据类型", Kind: KindText, Col: "d.doc_type"},
	)
	main = append(main, partnerFields("partner", "往来单位")...)
	main = append(main, warehouseFields()...)
	main = append(main,
		Field{Key: "target_warehouse_name", Label: "目标仓库", Kind: KindText, Col: "w2.name"},
	)
	m := docMeta(docType, title, "biz_stock_doc", "d.doc_type = '"+docType+"'", main,
		&tableSpec{Table: "biz_stock_doc_item", Joins: []string{joinGoods, joinCat, joinSku}, Fields: itemFields()})
	m.Main.Joins = append(m.Main.Joins,
		joinOn("biz_partner", "partner_id", "p"), joinOn("biz_warehouse", "warehouse_id", "w"), joinOn("biz_warehouse", "target_warehouse_id", "w2"))
	return m
}

// assemblyItemSpec 是组装/拆装明细的打印列：数量、成本与批次。
func assemblyItemSpec() *tableSpec {
	return &tableSpec{
		Table: "biz_assembly_item",
		Joins: []string{joinGoods, joinCat, "LEFT JOIN biz_batch bt ON bt.id = i.batch_id AND bt.tenant_id = i.tenant_id"},
		Fields: []Field{
			{Key: "line_no", Label: "行号", Kind: KindInt, Col: "i.line_no", Weight: 1},
			{Key: "direction", Label: "方向", Kind: KindText, Col: "i.direction", Weight: 2},
			{Key: "goods_code", Label: "商品编码", Kind: KindText, Col: "g.code", Weight: 3},
			{Key: "goods_name", Label: "商品名称", Kind: KindText, Col: "g.name", Weight: 5},
			{Key: "goods_spec", Label: "规格", Kind: KindText, Col: "g.spec", Weight: 3},
			{Key: "uom", Label: "单位", Kind: KindText, Col: "g.unit", Weight: 1},
			{Key: "qty", Label: "数量", Kind: KindQty, Col: "i.qty_milli", Weight: 2},
			{Key: "unit_cost", Label: "单位成本", Kind: KindPrice, Col: "i.unit_cost_micro", Weight: 2},
			{Key: "amount", Label: "金额", Kind: KindMoney, Col: "i.amount_cent", Weight: 3},
			{Key: "batch_no", Label: "批次", Kind: KindText, Col: "bt.batch_no", Weight: 3},
			{Key: "line_remark", Label: "行备注", Kind: KindText, Col: "i.remark", Weight: 3},
		},
	}
}

// costAdjustItemSpec 是成本调价明细的打印列：原成本、新成本与调整额。
func costAdjustItemSpec() *tableSpec {
	return &tableSpec{
		Table: "biz_cost_adjust_item",
		Joins: []string{joinGoods, joinCat, "LEFT JOIN biz_batch bt ON bt.id = i.batch_id AND bt.tenant_id = i.tenant_id"},
		Fields: []Field{
			{Key: "line_no", Label: "行号", Kind: KindInt, Col: "i.line_no", Weight: 1},
			{Key: "goods_code", Label: "商品编码", Kind: KindText, Col: "g.code", Weight: 3},
			{Key: "goods_name", Label: "商品名称", Kind: KindText, Col: "g.name", Weight: 5},
			{Key: "goods_spec", Label: "规格", Kind: KindText, Col: "g.spec", Weight: 3},
			{Key: "uom", Label: "单位", Kind: KindText, Col: "g.unit", Weight: 1},
			{Key: "qty", Label: "数量", Kind: KindQty, Col: "i.qty_milli", Weight: 2},
			{Key: "old_cost", Label: "原成本", Kind: KindPrice, Col: "i.old_cost_micro", Weight: 2},
			{Key: "new_cost", Label: "新成本", Kind: KindPrice, Col: "i.new_cost_micro", Weight: 2},
			{Key: "amount", Label: "调整金额", Kind: KindMoney, Col: "i.adjust_cent", Weight: 3},
			{Key: "batch_no", Label: "批次", Kind: KindText, Col: "bt.batch_no", Weight: 3},
			{Key: "line_remark", Label: "行备注", Kind: KindText, Col: "i.remark", Weight: 3},
		},
	}
}

var registry = buildRegistry()

func buildRegistry() map[string]DocMeta {
	out := map[string]DocMeta{}
	add := func(m DocMeta) { out[m.DocType] = m }

	// 销售链
	salesMain := append(partnerFields("customer", "客户"), warehouseFields()...)
	salesMain = append(salesMain,
		Field{Key: "discount", Label: "整单折让", Kind: KindMoney, Col: "d.discount_cent"},
		Field{Key: "tax", Label: "税额", Kind: KindMoney, Col: "d.tax_cent"},
		Field{Key: "settled", Label: "已核销金额", Kind: KindMoney, Col: "d.settled_cent"},
	)
	m := docMeta("sales_order", "销售订单", "biz_sales", "", commonMainFields(salesMain...),
		&tableSpec{Table: "biz_sales_item", Joins: []string{joinGoods, joinCat, joinSku},
			Fields: itemFields(
				Field{Key: "delivered", Label: "已发货数量", Kind: KindQty, Col: "i.delivered_milli", Weight: 2},
				Field{Key: "returned", Label: "已退货数量", Kind: KindQty, Col: "i.returned_milli", Weight: 2},
			)})
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "customer_id", "p"), joinOn("biz_warehouse", "warehouse_id", "w"))
	add(m)

	srMain := append(partnerFields("customer", "客户"), warehouseFields()...)
	srMain = append(srMain, Field{Key: "reason", Label: "退货原因", Kind: KindText, Col: "d.reason"})
	m = docMeta("sales_return", "销售退货单", "biz_sales_return", "", commonMainFields(srMain...),
		&tableSpec{Table: "biz_sales_return_item", Joins: []string{joinGoods, joinCat, joinSku}, Fields: itemFields()})
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "customer_id", "p"), joinOn("biz_warehouse", "warehouse_id", "w"))
	add(m)

	// 采购链
	poMain := append(partnerFields("supplier", "供应商"), warehouseFields()...)
	poMain = append(poMain,
		Field{Key: "discount", Label: "整单折让", Kind: KindMoney, Col: "d.discount_cent"},
		Field{Key: "tax", Label: "税额", Kind: KindMoney, Col: "d.tax_cent"},
		Field{Key: "settled", Label: "已核销金额", Kind: KindMoney, Col: "d.settled_cent"},
	)
	m = docMeta("purchase_order", "采购订单", "biz_purchase", "", commonMainFields(poMain...),
		&tableSpec{Table: "biz_purchase_item", Joins: []string{joinGoods, joinCat, joinSku},
			Fields: itemFields(Field{Key: "received", Label: "已收货数量", Kind: KindQty, Col: "i.received_milli", Weight: 2})})
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "supplier_id", "p"), joinOn("biz_warehouse", "warehouse_id", "w"))
	add(m)

	prMain := append(partnerFields("supplier", "供应商"), warehouseFields()...)
	prMain = append(prMain, Field{Key: "reason", Label: "退货原因", Kind: KindText, Col: "d.reason"})
	m = docMeta("purchase_return", "采购退货单", "biz_purchase_return", "", commonMainFields(prMain...),
		&tableSpec{Table: "biz_purchase_return_item", Joins: []string{joinGoods, joinCat, joinSku}, Fields: itemFields()})
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "supplier_id", "p"), joinOn("biz_warehouse", "warehouse_id", "w"))
	add(m)

	// 库存单据（biz_stock_doc，doc_type 区分）
	for _, dt := range []struct{ key, title string }{
		{"purchase_in", "采购入库单"}, {"sales_out", "销售出库单"}, {"transfer", "调拨单"},
		{"other_in", "其他入库单"}, {"other_out", "其他出库单"}, {"loss", "报损单"},
		{"gain", "报溢单"}, {"opening", "期初建账"},
	} {
		add(stockLineDoc(dt.key, dt.title))
	}

	// 盘点单
	stMain := append(warehouseFields(),
		Field{Key: "diff_lines", Label: "差异行数", Kind: KindInt, Col: "d.diff_lines"},
		Field{Key: "diff_amount", Label: "差异金额", Kind: KindMoney, Col: "d.diff_amount_cent"},
	)
	m = docMeta("stocktake", "盘点单", "biz_stocktake", "", commonMainFields(stMain...),
		&tableSpec{Table: "biz_stocktake_item", Joins: []string{joinGoods, joinCat}, Fields: []Field{
			{Key: "line_no", Label: "行号", Kind: KindInt, Col: "i.line_no", Weight: 1},
			{Key: "goods_code", Label: "商品编码", Kind: KindText, Col: "g.code", Weight: 3},
			{Key: "goods_name", Label: "商品名称", Kind: KindText, Col: "g.name", Weight: 5},
			{Key: "uom", Label: "单位", Kind: KindText, Col: "g.unit", Weight: 1},
			{Key: "book_qty", Label: "账面数量", Kind: KindQty, Col: "i.book_milli", Weight: 2},
			{Key: "actual_qty", Label: "实盘数量", Kind: KindQty, Col: "i.actual_milli", Weight: 2},
			{Key: "diff_qty", Label: "差异数量", Kind: KindQty, Col: "i.diff_milli", Weight: 2},
			{Key: "unit_cost", Label: "单位成本", Kind: KindPrice, Col: "i.unit_cost_micro", Weight: 2},
			{Key: "diff_amount", Label: "差异金额", Kind: KindMoney, Col: "i.diff_amount_cent", Weight: 2},
			{Key: "line_remark", Label: "行备注", Kind: KindText, Col: "i.remark", Weight: 3},
		}})
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_warehouse", "warehouse_id", "w"))
	add(m)

	// 财务链
	billMain := append(partnerFields("partner", "往来单位"),
		Field{Key: "direction", Label: "往来方向", Kind: KindText, Col: "d.direction"},
		Field{Key: "currency", Label: "币种", Kind: KindText, Col: "d.currency"},
		Field{Key: "amount", Label: "账单金额", Kind: KindMoney, Col: "d.amount_cent"},
		Field{Key: "settled", Label: "已核销", Kind: KindMoney, Col: "d.settled_cent"},
		Field{Key: "due_date", Label: "到期日", Kind: KindDate, Col: "d.due_date"},
		Field{Key: "is_opening", Label: "期初", Kind: KindBool, Col: "d.is_opening"},
	)
	m = docMeta("bill", "往来账单", "biz_bill", "", commonMainFields(billMain...),
		&tableSpec{Table: "biz_bill_item", Joins: []string{joinGoods, joinCat, joinSku}, Fields: itemFields()})
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "partner_id", "p"))
	add(m)

	payMain := append(partnerFields("partner", "往来单位"),
		Field{Key: "direction", Label: "往来方向", Kind: KindText, Col: "d.direction"},
		Field{Key: "amount", Label: "收付金额", Kind: KindMoney, Col: "d.amount_cent"},
		Field{Key: "method", Label: "收付方式", Kind: KindText, Col: "d.method"},
		Field{Key: "account", Label: "账户", Kind: KindText, Col: "d.account"},
	)
	m = docMeta("payment", "收付款单", "biz_payment", "", commonMainFields(payMain...), nil)
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "partner_id", "p"))
	add(m)

	// 发票：没有明细行，主表金额即价税合计。
	invMain := []Field{
		{Key: "code", Label: "发票单号", Kind: KindText, Col: "d.code"},
		{Key: "doc_date", Label: "开票日期", Kind: KindDate, Col: "d.doc_date"},
		{Key: "status", Label: "状态", Kind: KindText, Col: "d.status"},
		{Key: "period", Label: "会计期间", Kind: KindText, Col: "d.period"},
		{Key: "invoice_no", Label: "对方票号", Kind: KindText, Col: "d.invoice_no"},
		{Key: "direction", Label: "发票方向", Kind: KindText, Col: "d.direction"},
		{Key: "total_amount", Label: "价税合计", Kind: KindMoney, Col: "d.amount_cent"},
		{Key: "tax", Label: "税额", Kind: KindMoney, Col: "d.tax_cent"},
		{Key: "owner_name", Label: "经办人", Kind: KindText, Col: "u.nickname"},
		{Key: "created_at", Label: "创建时间", Kind: KindTime, Col: "d.created_at"},
		{Key: "remark", Label: "备注", Kind: KindText, Col: "d.remark"},
	}
	invMain = append(invMain, partnerFields("partner", "往来单位")...)
	m = docMeta("invoice", "发票", "biz_invoice", "", invMain, nil)
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_partner", "partner_id", "p"))
	add(m)

	// 组装 / 拆装：同一张主表按 doc_type 区分，明细共用一个注册表。
	asmMain := commonMainFields(
		Field{Key: "doc_type", Label: "单据类型", Kind: KindText, Col: "d.doc_type"},
		Field{Key: "product_name", Label: "成品", Kind: KindText, Col: "pg.name"},
		Field{Key: "qty", Label: "组装数量", Kind: KindQty, Col: "d.qty_milli"},
		Field{Key: "location_name", Label: "库位", Kind: KindText, Col: "loc.name"},
	)
	asmMain = append(asmMain, warehouseFields()...)
	for _, dt := range []struct{ key, title string }{{"assembly", "组装单"}, {"disassembly", "拆装单"}} {
		m = docMeta(dt.key, dt.title, "biz_assembly", "d.doc_type = '"+dt.key+"'", asmMain, assemblyItemSpec())
		m.Main.Joins = append(m.Main.Joins,
			joinOn("biz_goods", "product_id", "pg"),
			joinOn("biz_warehouse", "warehouse_id", "w"),
			joinOn("biz_warehouse_location", "location_id", "loc"))
		add(m)
	}

	// 成本调价：只改价值不改数量，主表用 total_adjust_cent 作为金额。
	caMain := []Field{
		{Key: "code", Label: "单号", Kind: KindText, Col: "d.code"},
		{Key: "doc_date", Label: "单据日期", Kind: KindDate, Col: "d.doc_date"},
		{Key: "status", Label: "状态", Kind: KindText, Col: "d.status"},
		{Key: "period", Label: "会计期间", Kind: KindText, Col: "d.period"},
		{Key: "reason", Label: "调价原因", Kind: KindText, Col: "d.reason"},
		{Key: "total_amount", Label: "调价金额", Kind: KindMoney, Col: "d.total_adjust_cent"},
		{Key: "owner_name", Label: "制单人", Kind: KindText, Col: "u.nickname"},
		{Key: "created_at", Label: "创建时间", Kind: KindTime, Col: "d.created_at"},
		{Key: "remark", Label: "备注", Kind: KindText, Col: "d.remark"},
	}
	caMain = append(caMain, warehouseFields()...)
	m = docMeta("cost_adjust", "成本调价单", "biz_cost_adjust", "", caMain, costAdjustItemSpec())
	m.Main.Joins = append(m.Main.Joins, joinOn("biz_warehouse", "warehouse_id", "w"))
	add(m)

	return out
}

// Meta 按单据类型取注册表。
func Meta(docType string) (DocMeta, bool) {
	m, ok := registry[docType]
	return m, ok
}

// Metas 返回全部可打印单据（按 docType 升序，给设计器下拉用）。
func Metas() []DocMeta {
	out := make([]DocMeta, 0, len(registry))
	for _, m := range registry {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DocType < out[j].DocType })
	return out
}

// Doc 是渲染一次打印所需的数据。
type Doc struct {
	DocType string
	Title   string
	Main    map[string]Value
	Lines   []map[string]Value
	Agg     map[string]Value
}

// DataSource 只读 biz_ 表。
type DataSource struct{ db *gorm.DB }

func NewDataSource(db *gorm.DB) *DataSource { return &DataSource{db: db} }

// Load 取一张单据（主表 + 明细 + 聚合）。
//
// 表名/列名/JOIN 全部来自本文件的注册表，参数全部走占位符；
// 租户条件必须显式写：db.Table() 没有 Schema，框架的租户 scope 不会生效
// （core/database/model.go 的 tenantScope 对 Schema==nil 直接返回）。
func (ds *DataSource) Load(ctx context.Context, docType string, docID int64) (*Doc, error) {
	meta, ok := Meta(docType)
	if !ok {
		return nil, response.BadRequest("error.bad_request").WithMsg("不支持打印的单据类型：" + docType)
	}
	tid, ok := tenant.From(ctx)
	if !ok {
		return nil, response.BadRequest("error.bad_request").WithMsg("上下文缺少租户，无法取单据数据")
	}

	doc := &Doc{DocType: docType, Title: meta.Title, Main: map[string]Value{}, Agg: map[string]Value{}}

	// 主表
	selects, aliases := selectList(meta.Main.Fields)
	q := ds.db.WithContext(ctx).Table(meta.Main.Table + " d")
	for _, j := range meta.Main.Joins {
		q = q.Joins(j)
	}
	where := "d.tenant_id = ? AND d.id = ?"
	if meta.Main.Filter != "" {
		where += " AND " + meta.Main.Filter
	}
	if meta.Main.SoftDelete {
		// 单据主表都带 deleted_at（见 009~012），软删的单不许再被打印出来
		where += " AND d.deleted_at IS NULL"
	}
	var rows []map[string]any
	if err := q.Select(strings.Join(selects, ", ")).Where(where, tid, docID).Limit(1).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("读单据主表失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, response.NotFound("error.not_found").WithMsg("单据不存在或不属于当前租户：" + docType)
	}
	for i, f := range meta.Main.Fields {
		doc.Main[f.Key] = toValue(f.Kind, rows[0][aliases[i]])
	}

	// 明细
	if meta.Lines != nil {
		lSel, lAlias := selectList(meta.Lines.Fields)
		lq := ds.db.WithContext(ctx).Table(meta.Lines.Table + " i")
		for _, j := range meta.Lines.Joins {
			lq = lq.Joins(j)
		}
		var lrows []map[string]any
		if err := lq.Select(strings.Join(lSel, ", ")).
			Where("i.tenant_id = ? AND i.doc_id = ?", tid, docID).
			Order("i.line_no ASC").Limit(maxPrintLines).Scan(&lrows).Error; err != nil {
			return nil, fmt.Errorf("读单据明细失败: %w", err)
		}
		doc.Lines = make([]map[string]Value, 0, len(lrows))
		for _, r := range lrows {
			line := make(map[string]Value, len(meta.Lines.Fields))
			for i, f := range meta.Lines.Fields {
				line[f.Key] = toValue(f.Kind, r[lAlias[i]])
			}
			doc.Lines = append(doc.Lines, line)
		}
	}

	doc.fillAgg(meta)
	if err := ds.maskBlindStocktake(ctx, int64(tid), docID, meta, doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// maskBlindStocktake 盲盘单在审核前不允许任何出口看到账面与差异——包括打印。
// 盘点详情接口已经遮蔽，但打印数据源是另一条读路径，不在这里堵就会从 PDF 漏出去。
func (ds *DataSource) maskBlindStocktake(ctx context.Context, tid, docID int64, meta DocMeta, doc *Doc) error {
	if meta.DocType != "stocktake" {
		return nil
	}
	if docflow.IsEffective(doc.Main["status"].Text()) {
		return nil
	}
	var blind bool
	if err := ds.db.WithContext(ctx).Table("biz_stocktake").Select("blind").
		Where("id = ? AND tenant_id = ?", docID, tid).Scan(&blind).Error; err != nil {
		return fmt.Errorf("docprint: 读取盲盘标记失败: %w", err)
	}
	if !blind {
		return nil
	}
	for _, line := range doc.Lines {
		line["book_qty"] = emptyValue()
		line["diff_qty"] = emptyValue()
		line["diff_amount"] = emptyValue()
	}
	doc.Main["diff_lines"] = emptyValue()
	doc.Main["diff_amount"] = emptyValue()
	return nil
}

// maxPrintLines 是单张单据一次取回的明细上限。
// 明细超过这个数的单据本就不该整张打印（应该分页或改用报表），
// 设上限是为了让一次打印的内存与耗时可控，而不是无限吃库。
const maxPrintLines = 5000

func (d *Doc) fillAgg(meta DocMeta) {
	d.Agg["total_amount"] = d.Main["total_amount"]
	d.Agg["total_qty"] = d.Main["total_qty"]
	d.Agg["doc_count"] = intValue(1)
	if meta.Lines == nil {
		d.Agg["amount_upper"] = textValue(MoneyToCNUpper(d.Main["total_amount"].Int))
		return
	}
	var amt, tax, qty int64
	for _, l := range d.Lines {
		amt += l["amount"].Int
		if v, ok := l["tax"]; ok {
			tax += v.Int
		}
		qty += l["qty"].Int
	}
	d.Agg["line_count"] = intValue(int64(len(d.Lines)))
	d.Agg["lines_amount"] = moneyValue(amt)
	d.Agg["lines_tax"] = moneyValue(tax)
	d.Agg["lines_qty"] = qtyValue(qty)
	// 大写金额以主表 total_amount_cent 为准（它含整单折让，是财务权威值），
	// 明细合计只用来做一致性检查：两者不一致时仍印主表值，但把差异写进同一段，纸质单上就能看出录错。
	head := d.Main["total_amount"]
	if head.Empty {
		head = moneyValue(amt)
	}
	upper := MoneyToCNUpper(head.Int)
	if amt != head.Int {
		upper += "（明细合计与单头合计不一致，已按单头）"
	}
	d.Agg["amount_upper"] = textValue(upper)
}

// selectList 把注册表的列表达式加上 AS 别名。
// 别名不是装饰：Scan 到 map 时键是数据库返回的列名，若直接选 "g.code" 得到键 "code"，
// 而调用方按键 "goods_code" 取值，整张明细就会静默变成空白（2026-10-21 的用例抓到）。
func selectList(fs []Field) (exprs, aliases []string) {
	exprs = make([]string, 0, len(fs))
	aliases = make([]string, 0, len(fs))
	for _, f := range fs {
		exprs = append(exprs, f.Col+" AS "+f.Key)
		aliases = append(aliases, f.Key)
	}
	return exprs, aliases
}

// toValue 把驱动返回的原始值归一到 Value。
// 两个引擎的类型不一样（MySQL 的 DATE 在 parseTime=false 时是 []byte，PG 是 time.Time；
// 布尔在 PG 是 bool、MySQL 是 int64），所以这里统一按注册表的 Kind 收口。
func toValue(kind Kind, raw any) Value {
	if raw == nil {
		return emptyValue()
	}
	if s, ok := raw.(sql.NullString); ok {
		if !s.Valid {
			return emptyValue()
		}
		raw = s.String
	}
	switch kind {
	case KindMoney:
		return moneyValue(asInt(raw))
	case KindQty:
		return qtyValue(asInt(raw))
	case KindPrice:
		return Value{Kind: KindPrice, Int: asInt(raw)}
	case KindRate:
		return Value{Kind: KindRate, Int: asInt(raw)}
	case KindInt:
		return intValue(asInt(raw))
	case KindBool:
		return textValue(boolText(asInt(raw)))
	case KindDate:
		return dateValue(asTime(raw))
	case KindTime:
		v := Value{Kind: KindTime, Time: asTime(raw)}
		if v.Time.IsZero() {
			return emptyValue()
		}
		return v
	default:
		s := asString(raw)
		if s == "" {
			return emptyValue()
		}
		return textValue(s)
	}
}

func asString(raw any) string {
	switch v := raw.(type) {
	case []byte:
		return string(v)
	case string:
		return v
	case time.Time:
		return v.Format("2006-01-02")
	case fmt.Stringer:
		return v.String()
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

func asInt(raw any) int64 {
	switch v := raw.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	case bool:
		if v {
			return 1
		}
		return 0
	case []byte:
		n, _ := parseIntString(string(v))
		return n
	case string:
		n, _ := parseIntString(v)
		return n
	case time.Time:
		return v.Unix()
	default:
		n, _ := parseIntString(fmt.Sprintf("%v", v))
		return n
	}
}

func parseIntString(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	var n int64
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

func asTime(raw any) time.Time {
	switch v := raw.(type) {
	case time.Time:
		return v
	case *time.Time:
		if v != nil {
			return *v
		}
	case []byte:
		return parseDateLike(string(v))
	case string:
		return parseDateLike(v)
	}
	return time.Time{}
}

var dateLayouts = []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"}

func parseDateLike(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func boolText(n int64) string {
	if n != 0 {
		return "是"
	}
	return ""
}

// ErrNoFont 是「找不到中文字体」的哨兵错误，handler 用它判断要不要给出配置指引。
var ErrNoFont = errors.New("bizprint: 未配置中文字体")

// idOf 把字符串 ID 转成 int64（雪花 ID 在 JSON 里是字符串）。
func idOf(s string) (int64, error) {
	id, err := idgen.Parse(s)
	if err != nil {
		return 0, err
	}
	return int64(id), nil
}
