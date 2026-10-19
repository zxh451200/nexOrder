package finance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 从单据生成账单：出库单→应收、入库单→应付、退货单→红字应收/红字应付。
//
// 为什么是「读表」而不是 import sales/purchase/stock 包：项目规则禁止业务模块互相依赖，
// 财务要的是这张单的事实（谁、哪天、多少钱、哪些行），不是它的业务方法。
// 读 biz_ 表 + 只取本模块需要的列，跨泳道就只耦合在已经冻结的表结构上。

// sourceSpec 描述一类源单据怎么读。
type sourceSpec struct {
	docType   string
	table     string
	itemTable string
	partnerC  string // 往来单位列名：客户/供应商在各表里叫法不同
	direction string
	negative  bool // 退货冲减往来，金额为负
}

var sourceSpecs = map[string]sourceSpec{
	"sales_out":       {docType: "sales_out", table: "biz_stock_doc", itemTable: "biz_stock_doc_item", partnerC: "partner_id", direction: "receivable"},
	"purchase_in":     {docType: "purchase_in", table: "biz_stock_doc", itemTable: "biz_stock_doc_item", partnerC: "partner_id", direction: "payable"},
	"sales_return":    {docType: "sales_return", table: "biz_sales_return", itemTable: "biz_sales_return_item", partnerC: "customer_id", direction: "receivable", negative: true},
	"purchase_return": {docType: "purchase_return", table: "biz_purchase_return", itemTable: "biz_purchase_return_item", partnerC: "supplier_id", direction: "payable", negative: true},
}

type sourceDoc struct {
	ID              int64
	Code            string
	DocDate         time.Time
	Status          string
	OwnerID         int64
	DeptID          int64
	PartnerID       int64
	TotalQtyMilli   int64
	TotalAmountCent int64
}

type sourceItem struct {
	LineNo         int
	GoodsID        int64
	SkuID          int64
	BatchID        int64
	Uom            string
	QtyMilli       int64
	UnitPriceMicro int64
	AmountCent     int64
	DiscountCent   int64
	TaxRateMicro   int64
	TaxCent        int64
	Remark         string
}

// GenerateResult 是一次生成的结果，逐单交代成功还是被拒，不静默跳过。
type GenerateResult struct {
	Created  []BillView `json:"created"`
	Skipped  []string   `json:"skipped"` // 「已生成过」的单号
	Rejected []string   `json:"rejected"`
}

func (s *Service) GenerateBills(ctx context.Context, ac Actor, form GenerateForm) (*GenerateResult, error) {
	spec, ok := sourceSpecs[trim(form.DocType)]
	if !ok {
		return nil, badReq("不支持的源单据类型：" + form.DocType + "（可选 sales_out / purchase_in / sales_return / purchase_return）")
	}
	if len(form.DocIDs) == 0 {
		return nil, badReq("请选择要生成账单的单据")
	}
	ids := uniqIDs(form.DocIDs)
	if len(ids) == 0 {
		return nil, badReq("单据 ID 不合法")
	}

	var docs []sourceDoc
	q := s.db.WithContext(ctx).Table(spec.table).
		Select("id, code, doc_date, status, owner_id, dept_id, "+spec.partnerC+" AS partner_id, total_qty_milli, total_amount_cent").
		Where("id IN ? AND deleted_at IS NULL", ids)
	if spec.docType == "sales_out" || spec.docType == "purchase_in" {
		// biz_stock_doc 是多种库存单据共用的表，必须按 doc_type 隔离，否则会把调拨单也拉进来
		q = q.Where("doc_type = ?", spec.docType)
	}
	if err := q.Order("doc_date ASC, id ASC").Scan(&docs).Error; err != nil {
		return nil, err
	}
	if len(docs) != len(ids) {
		return nil, badReq(fmt.Sprintf("所选单据中有 %d 张不存在或不属于本类型", len(ids)-len(docs)))
	}

	res := &GenerateResult{Created: []BillView{}, Skipped: []string{}, Rejected: []string{}}
	for i := range docs {
		d := &docs[i]
		// 判重：同一张源单据只允许生成一次（软删的账单不挡重生，删了就是允许重做）
		var dup int64
		err := s.db.WithContext(ctx).Model(&Bill{}).
			Where("origin_doc_type = ? AND origin_doc_id = ?", spec.docType, d.ID).
			Count(&dup).Error
		if err != nil {
			return nil, err
		}
		if dup > 0 {
			res.Skipped = append(res.Skipped, d.Code)
			continue
		}
		if !docflow.IsEffective(d.Status) {
			res.Rejected = append(res.Rejected, d.Code+"（未审核，当前状态 "+d.Status+"）")
			continue
		}
		if d.PartnerID == 0 {
			res.Rejected = append(res.Rejected, d.Code+"（没有往来单位）")
			continue
		}
		v, err := s.generateOne(ctx, ac, spec, d)
		if err != nil {
			return nil, err
		}
		res.Created = append(res.Created, *v)
	}
	return res, nil
}

func (s *Service) generateOne(ctx context.Context, ac Actor, spec sourceSpec, d *sourceDoc) (*BillView, error) {
	if err := s.ensureOpen(ctx, d.DocDate); err != nil { // 已结账期间不许补账
		return nil, err
	}
	var items []sourceItem
	err := s.db.WithContext(ctx).Table(spec.itemTable).
		Select("line_no, goods_id, sku_id, batch_id, uom, qty_milli, unit_price_micro, amount_cent, discount_cent, tax_rate_micro, tax_cent, remark").
		Where("doc_id = ?", d.ID).Order("line_no ASC").Scan(&items).Error
	if err != nil {
		return nil, err
	}
	var qty, sum int64
	lines := make([]BillItemForm, 0, len(items))
	for _, it := range items {
		lineAmount := addCents(it.AmountCent, -it.DiscountCent, it.TaxCent)
		qty += it.QtyMilli
		sum = addCents(sum, lineAmount)
		lines = append(lines, BillItemForm{
			LineNo: it.LineNo, GoodsID: idgen.ID(it.GoodsID), SkuID: idgen.ID(it.SkuID), Uom: it.Uom,
			QtyMilli: it.QtyMilli, UnitPriceMicro: it.UnitPriceMicro, AmountCent: it.AmountCent,
			DiscountCent: it.DiscountCent, TaxRateMicro: it.TaxRateMicro, TaxCent: it.TaxCent, Remark: it.Remark,
		})
	}
	if len(lines) == 0 {
		sum = d.TotalAmountCent
		qty = d.TotalQtyMilli
	}
	if spec.negative {
		sum = -sum
		qty = -qty
	}
	if sum == 0 {
		return nil, badReq("单据 " + d.Code + " 金额合计为 0，无需生成账单")
	}

	due := s.dueDateFor(ctx, d)
	m := Bill{
		Code:            "",
		DocDate:         d.DocDate,
		Status:          docflow.StatusDraft, // 生成的账单是草稿，走财务自己的审核链
		OwnerID:         idgen.ID(d.OwnerID),
		DeptID:          idgen.ID(d.DeptID),
		Period:          bizperiod.Key(d.DocDate),
		OriginDocType:   spec.docType,
		OriginDocID:     idgen.ID(d.ID),
		TotalQtyMilli:   qty,
		TotalAmountCent: sum,
		PartnerID:       idgen.ID(d.PartnerID),
		Direction:       spec.direction,
		DueDate:         due,
		Currency:        "CNY",
		AmountCent:      sum,
		Remark:          "由单据 " + d.Code + " 生成",
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		code, e := s.seq.NextInTx(tx, ctx, ac.TenantID, "bill", d.DocDate)
		if e != nil {
			return e
		}
		m.Code = code
		if e := tx.Create(&m).Error; e != nil {
			return e
		}
		return s.replaceItems(tx, ctx, ac.TenantID, m.ID, d.DocDate, lines)
	})
	if err != nil {
		return nil, err
	}
	oc := s.originCodes(ctx, map[string][]int64{spec.table: {d.ID}})
	oc[spec.table+":"+idstr(m.OriginDocID)] = d.Code
	v := s.billView(&m,
		s.partnerNames(ctx, []idgen.ID{m.PartnerID}),
		s.userNames(ctx, []idgen.ID{m.OwnerID}),
		oc)
	return &v, nil
}

// dueDateFor 按往来单位的账期天数推算到期日（整数天，不做时间戳小数运算）。
func (s *Service) dueDateFor(ctx context.Context, d *sourceDoc) *time.Time {
	var p struct {
		TermDays int
	}
	_ = s.db.WithContext(ctx).Table("biz_partner").Select("term_days").
		Where("id = ? AND deleted_at IS NULL", d.PartnerID).Scan(&p).Error
	if p.TermDays <= 0 {
		return nil
	}
	t := dayStart(d.DocDate).AddDate(0, 0, p.TermDays)
	return &t
}

// ErrNoSourceDoc 供测试与调用方判空（保持 errors.Is 可用）。
var ErrNoSourceDoc = errors.New("finance: 源单据不存在")
