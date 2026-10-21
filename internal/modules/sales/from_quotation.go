package sales

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// FromQuotationForm 是「报价单转销售订单」的入参。
type FromQuotationForm struct {
	QuotationID idgen.ID `json:"quotationId"`
}

// FromQuotation 把一张已审核的报价单复制成新的销售订单草稿。
//
// 转换只读报价表、只写销售表：报价单的归属模块不在这里被修改，
// 追溯靠订单备注里的报价单号（避免跨模块写别人的表）。
func (s *Service) FromQuotation(ctx context.Context, qid idgen.ID, actor Actor, sc *datascope.Scope) (*View, error) {
	if qid == 0 {
		return nil, badCalc("缺少报价单 ID")
	}
	tid := int64(actor.TenantID)
	if tid == 0 {
		return nil, badCalc("缺少租户上下文")
	}
	var q struct {
		ID           int64
		Code         string
		CustomerID   int64
		WarehouseID  int64
		Status       string
		DiscountCent int64
		Remark       string
	}
	tx := s.db.WithContext(ctx).Table("biz_quotation").
		Select("id, code, customer_id, warehouse_id, status, discount_cent, remark").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", int64(qid), tid)
	tx = scopedDocs(tx, sc, "owner_id", "dept_id")
	if err := tx.Take(&q).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if q.Status != docflow.StatusApproved {
		return nil, response.Conflict("error.conflict").WithMsg("只有已审核的报价单能转销售订单，当前状态 " + q.Status)
	}
	var rows []struct {
		GoodsID        int64
		SkuID          int64
		BatchID        int64
		UOM            string
		QtyMilli       int64
		UOM2           string
		Qty2Milli      int64
		UnitPriceMicro int64
		DiscountCent   int64
		TaxRateMicro   int64
		Remark         string
	}
	if err := s.db.WithContext(ctx).Table("biz_quotation_item").
		Select("goods_id, sku_id, batch_id, uom, qty_milli, uom2, qty2_milli, unit_price_micro, discount_cent, tax_rate_micro, remark").
		Where("doc_id = ? AND tenant_id = ?", int64(qid), tid).Order("line_no ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, response.Conflict("error.conflict").WithMsg("报价单没有明细，无法转订单")
	}
	items := make([]ItemForm, 0, len(rows))
	for _, r := range rows {
		items = append(items, ItemForm{
			GoodsID: idgen.ID(r.GoodsID), SkuID: idgen.ID(r.SkuID), BatchID: idgen.ID(r.BatchID),
			UOM: r.UOM, QtyMilli: r.QtyMilli, UOM2: r.UOM2, Qty2Milli: r.Qty2Milli,
			UnitPriceMicro: r.UnitPriceMicro, DiscountCent: r.DiscountCent, TaxRateMicro: r.TaxRateMicro,
			Remark: r.Remark,
		})
	}
	today := time.Now().UTC().Format("2006-01-02")
	remark := "由报价单 " + q.Code + " 转入"
	if extra := strings.TrimSpace(q.Remark); extra != "" {
		remark += "；" + extra
	}
	return s.Save(ctx, 0, Form{
		DocDate: &today, CustomerID: idgen.ID(q.CustomerID), WarehouseID: idgen.ID(q.WarehouseID),
		DiscountCent: q.DiscountCent, Remark: remark, Items: items,
	}, actor, sc)
}
