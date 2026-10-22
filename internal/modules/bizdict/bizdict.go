// Package bizdict 种入进销存的业务字典（biz_* 前缀）。
//
// 为什么走 Seeder 而不是迁移：迁移里禁 DML（core/migrate 会给出 DMLWarnings），
// 且迁移只增不改，字典项这种「初始数据」本该由 setup.Seeder 落。
//
// 为什么在本包自定义行类型而不是 import modules/system/dict：core/seed 自己就是这么做的
// （它定义 menuRow 而不 import log 模块），业务代码少耦合一个内置模块，升级时少一处牵连。
//
// 注意：sys_dict_type / sys_dict_data 嵌的是 PlatformModel，字典是平台级、跨租户共享的。
package bizdict

import (
	"fmt"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

type dictType struct {
	database.PlatformModel
	Name   string `gorm:"column:name"`
	Code   string `gorm:"column:code"`
	Sort   int    `gorm:"column:sort"`
	Status string `gorm:"column:status"`
	Remark string `gorm:"column:remark"`
}

func (dictType) TableName() string { return "sys_dict_type" }

type dictData struct {
	database.PlatformModel
	TypeID  idgen.ID `gorm:"column:type_id"`
	Label   string   `gorm:"column:dict_label"`
	LabelEn string   `gorm:"column:label_en"`
	Value   string   `gorm:"column:dict_value"`
	Tag     string   `gorm:"column:tag"`
	Sort    int      `gorm:"column:sort"`
	Status  string   `gorm:"column:status"`
	Remark  string   `gorm:"column:remark"`
}

func (dictData) TableName() string { return "sys_dict_data" }

// Item 是一条字典项。Tag 取框架语义色：default|success|warning|destructive|info。
type Item struct {
	Value, Label, LabelEn, Tag string
}

// Group 是一个字典类型及其取值。
type Group struct {
	Code, Name string
	Items      []Item
}

// Values 返回某类字典的取值（顺序即 sort）。生产代码不用它，只有各模块的「字典同步测试」用它：
// 往来方向、收付方式、核销类型、审批方式这些取值在业务包里各有一份判定集合，
// 字典是给人看的那一张脸；两边没有闸门的话，谁改了哪一边都不会有人知道，
// 最后就是「下拉里能选到、后端报取值非法」这种线上才暴露的分叉。
func Values(code string) []string {
	for _, g := range spec {
		if g.Code == code {
			out := make([]string, 0, len(g.Items))
			for _, it := range g.Items {
				out = append(out, it.Value)
			}
			return out
		}
	}
	return nil
}

// spec 是进销存全部业务字典的出厂定义。顺序即 sort。
var spec = []Group{
	{"biz_category_kind", "分类用途", []Item{
		{"goods", "商品分类", "Goods category", "info"},
		{"service", "服务分类", "Service category", "info"},
	}},
	{"biz_unit", "计量单位", []Item{
		{"pcs", "件", "Piece", "default"},
		{"box", "箱", "Box", "default"},
		{"set", "套", "Set", "default"},
		{"kg", "千克", "Kilogram", "default"},
		{"g", "克", "Gram", "default"},
		{"m", "米", "Meter", "default"},
		{"l", "升", "Litre", "default"},
	}},
	{"biz_cost_method", "成本计价方法", []Item{
		{"moving_avg", "移动加权平均", "Moving average", "info"},
		{"month_avg", "全月一次平均", "Monthly average", "info"},
		{"fifo", "先进先出", "FIFO", "success"},
		{"manual", "个别计价", "Specific identification", "warning"},
		// 不做后进先出（LIFO）：已不被会计准则采纳，属合规风险项。
	}},
	{"biz_doc_status", "单据状态", []Item{
		{"draft", "草稿", "Draft", "default"},
		{"submitted", "待审核", "Pending approval", "warning"},
		{"approved", "已审核", "Approved", "success"},
		{"rejected", "已驳回", "Rejected", "destructive"},
		{"partially_done", "部分完成", "Partially done", "info"},
		{"done", "已完成", "Completed", "success"},
		{"reversed", "已红冲", "Reversed", "destructive"},
		{"voided", "已作废", "Voided", "destructive"},
	}},
	{"biz_return_reason", "退货原因", []Item{
		{"quality", "质量问题", "Quality issue", "warning"},
		{"spec", "规格不符", "Specification mismatch", "warning"},
		{"damage", "运输破损", "Damaged in transit", "destructive"},
		{"wrong", "发错货", "Wrong item shipped", "destructive"},
		{"other", "其他", "Other", "default"},
	}},
	{"biz_doc_type", "单据类型", []Item{
		{"purchase_order", "采购订单", "Purchase order", "info"},
		{"purchase_return", "采购退货单", "Purchase return", "warning"},
		{"sales_order", "销售订单", "Sales order", "info"},
		{"sales_return", "销售退货单", "Sales return", "warning"},
		{"bill", "往来账单", "Partner bill", "info"},
		{"payment", "收付款单", "Payment", "success"},
	}},
	{"biz_stock_doc_type", "库存单据类型", []Item{
		{"purchase_in", "采购入库", "Purchase receipt", "success"},
		{"sales_out", "销售出库", "Sales delivery", "info"},
		{"transfer", "调拨单", "Stock transfer", "default"},
		{"other_in", "其他入库", "Other receipt", "default"},
		{"other_out", "其他出库", "Other issue", "default"},
		{"loss", "报损单", "Stock loss", "destructive"},
		{"gain", "报溢单", "Stock gain", "success"},
		{"opening", "期初建账", "Opening balance", "warning"},
	}},
	{"biz_partner_role", "往来单位角色", []Item{
		{"customer", "客户", "Customer", "info"},
		{"supplier", "供应商", "Supplier", "warning"},
		{"both", "客户兼供应商", "Both", "default"},
	}},
	{"biz_finance_direction", "往来方向", []Item{
		{"receivable", "应收", "Receivable", "info"},
		{"payable", "应付", "Payable", "warning"},
		{"advance_recv", "预收", "Advance received", "default"},
		{"advance_pay", "预付", "Advance paid", "default"},
	}},
	{"biz_settle_type", "核销类型", []Item{
		{"recv_from_pay", "收款核销应收", "Receipt clears receivable", "info"},
		{"pay_from_pay", "付款核销应付", "Payment clears payable", "info"},
		{"adv_recv_to_recv", "预收冲应收", "Advance receipt to receivable", "warning"},
		{"adv_pay_to_pay", "预付冲应付", "Advance payment to payable", "warning"},
		{"recv_to_pay", "应收冲应付", "Receivable against payable", "destructive"},
	}},
	{"biz_period_status", "结账期间状态", []Item{
		{"open", "未结账", "Open", "success"},
		{"closed", "已结账", "Closed", "destructive"},
	}},
	{"biz_serial_status", "序列号状态", []Item{
		{"in_stock", "在库", "In stock", "info"},
		{"sold", "已售出", "Sold", "success"},
		{"returned", "已退回", "Returned", "warning"},
	}},
	{"biz_flow_mode", "审批方式", []Item{
		{"or_sign", "或签（任一人通过）", "Any approver", "info"},
		{"countersign", "会签（全部通过）", "All approvers", "warning"},
	}},
	{"biz_approver_source", "审批人来源", []Item{
		{"role", "按角色", "By role", "info"},
		{"dept", "按部门", "By department", "info"},
		{"user", "按指定人", "By user", "info"},
	}},
	// 下面三组是并行泳道（财务/打印/报表）要用的取值，集中在这里定义：
	// 字典是一份产物，让每个泳道各自往 bizdict 里塞，就会变成三个主人一份文件。
	{"biz_pay_method", "收付方式", []Item{
		{"cash", "现金", "Cash", "default"},
		{"transfer", "银行转账", "Bank transfer", "info"},
		{"note", "票据", "Negotiable instrument", "warning"},
		{"platform", "平台代收", "Platform escrow", "info"},
		{"offset", "往来抵扣", "Offset against balance", "destructive"},
		{"other", "其他", "Other", "default"},
	}},
	{"biz_flow_task_status", "审批任务状态", []Item{
		{"pending", "待审批", "Pending", "warning"},
		{"approved", "已通过", "Approved", "success"},
		{"rejected", "已驳回", "Rejected", "destructive"},
		{"skipped", "已跳过", "Skipped", "info"},
	}},
	{"biz_chart_type", "报表展示方式", []Item{
		{"table", "表格", "Table", "default"},
		{"bar", "柱状图", "Bar chart", "info"},
		{"line", "折线图", "Line chart", "info"},
		{"pie", "饼图", "Pie chart", "info"},
	}},
	{"biz_assembly_type", "组装拆装类型", []Item{
		{"assembly", "组装（组件→成品）", "Assembly", "success"},
		{"disassembly", "拆装（成品→组件）", "Disassembly", "warning"},
	}},
	{"biz_invoice_direction", "发票方向", []Item{
		{"input", "进项发票", "Input invoice", "warning"},
		{"output", "销项发票", "Output invoice", "info"},
	}},
	{"biz_stocktake_scope", "盘点范围", []Item{
		{"all", "全仓盘点", "Whole warehouse", "default"},
		{"category", "按分类盘点", "By category", "info"},
		{"goods", "按商品盘点", "By goods", "info"},
	}},
	// 单号前缀必须与 internal/pkg/bizdoc.Prefix 一一对应：
	// 代码里的 map 是真实注册表，字典只是给人看的，两边各写一套就会出现「字典里有的前缀代码取不到号」。
	{"biz_doc_prefix", "单号前缀", []Item{
		{"sales_order", "销售订单 SO", "Sales order SO", "default"},
		{"quotation", "报价单 QT", "Quotation QT", "default"},
		{"sales_return", "销售退货单 SR", "Sales return SR", "default"},
		{"purchase_order", "采购订单 PO", "Purchase order PO", "default"},
		{"purchase_return", "采购退货单 PR", "Purchase return PR", "default"},
		{"purchase_in", "采购入库单 IN", "Purchase receipt IN", "default"},
		{"sales_out", "销售出库单 OUT", "Sales delivery OUT", "default"},
		{"transfer", "调拨单 TR", "Stock transfer TR", "default"},
		{"other_in", "其他入库单 OI", "Other receipt OI", "default"},
		{"other_out", "其他出库单 OO", "Other issue OO", "default"},
		{"loss", "报损单 LS", "Stock loss LS", "default"},
		{"gain", "报溢单 GN", "Stock gain GN", "default"},
		{"opening", "期初建账 OP", "Opening balance OP", "default"},
		{"stocktake", "盘点单 ST", "Stocktaking ST", "default"},
		{"bill", "往来账单 BL", "Partner bill BL", "default"},
		{"payment", "收付款单 PM", "Payment PM", "default"},
		{"expense", "费用单 EX", "Expense EX", "default"},
		{"assembly", "组装单 AS", "Assembly AS", "default"},
		{"disassembly", "拆装单 DS", "Disassembly DS", "default"},
		{"cost_adjust", "成本调价单 CA", "Cost adjustment CA", "default"},
		{"invoice", "发票 IV", "Invoice IV", "default"},
		{"voucher", "会计凭证 PZ", "Voucher PZ", "default"},
	}},
}

// Seed 幂等补齐字典：一次读已有类型、一次读已有字典项，只插缺失的。
// 已存在的一律不动——管理员在「字典管理」里的改法优先于出厂值。
//
// 写法照 core/seed.Menus：批量取已有业务键再补缺，而不是逐条 First()。
// 逐条 First 除了啰嗦，还会让 GORM 把每个「还没有」都打成 record not found 日志，
// 首次初始化的日志里全是假错误，真错反而被埋掉。
func Seed(db *gorm.DB) (int, error) {
	codes := make([]string, 0, len(spec))
	for _, g := range spec {
		codes = append(codes, g.Code)
	}

	var existRows []dictType
	if err := db.Where("code IN ?", codes).Find(&existRows).Error; err != nil {
		return 0, fmt.Errorf("查已有字典类型失败: %w", err)
	}
	idByCode := make(map[string]idgen.ID, len(codes))
	for _, r := range existRows {
		idByCode[r.Code] = r.ID
	}

	added := 0
	for gi, g := range spec {
		if _, ok := idByCode[g.Code]; !ok {
			t := dictType{Name: g.Name, Code: g.Code, Sort: (gi + 1) * 10, Status: "1", Remark: "进销存出厂字典"}
			if err := db.Create(&t).Error; err != nil {
				return added, fmt.Errorf("种字典类型 %s 失败: %w", g.Code, err)
			}
			idByCode[g.Code] = t.ID
			added++
		}
	}

	ids := make([]int64, 0, len(idByCode))
	for _, id := range idByCode {
		ids = append(ids, int64(id))
	}
	var have []dictData
	if err := db.Where("type_id IN ?", ids).Find(&have).Error; err != nil {
		return added, fmt.Errorf("查已有字典项失败: %w", err)
	}
	present := make(map[string]bool, len(have))
	for _, d := range have {
		present[fmt.Sprintf("%d|%s", int64(d.TypeID), d.Value)] = true
	}

	for _, g := range spec {
		id := idByCode[g.Code]
		for ii, it := range g.Items {
			key := fmt.Sprintf("%d|%s", int64(id), it.Value)
			if present[key] {
				continue
			}
			d := dictData{TypeID: id, Label: it.Label, LabelEn: it.LabelEn, Value: it.Value,
				Tag: it.Tag, Sort: (ii + 1) * 10, Status: "1"}
			if err := db.Create(&d).Error; err != nil {
				return added, fmt.Errorf("种字典项 %s/%s 失败: %w", g.Code, it.Value, err)
			}
			present[key] = true
			added++
		}
	}
	return added, nil
}
