package stock

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 上游单据类型：这些表属并行泳道（sales/purchase），按项目规则不 import 它们的包，
// 只直接读 biz_ 表。列名对齐 migrations/business/mysql/009_sales.sql 与 010_purchase.sql。
const (
	originSalesOrder     = "sales_order"
	originSalesReturn    = "sales_return"
	originPurchaseOrder  = "purchase_order"
	originPurchaseReturn = "purchase_return"
)

// originSpec 描述一种上游单据怎么映射成库存单据。
type originSpec struct {
	OriginType  string
	HeadTable   string
	ItemTable   string
	StockType   string // 生成的库存单据类型（字典 biz_stock_doc_type 的取值）
	Warehouse   string // 仓库列名（常量，不接受请求传入）
	Partner     string // 往来单位列名
	DoneCol     string // 上游已执行数量列；退货类没有这一列，用空串
	EstimateCol string // 暂估标记列；没有这一列的上游用空串
}

// originSpecs 是全部映射。列名全部写死在这里，请求只能挑 key，不能拼 SQL。
var originSpecs = map[string]originSpec{
	originSalesOrder:     {originSalesOrder, "biz_sales", "biz_sales_item", docSalesOut, "warehouse_id", "customer_id", "delivered_milli", ""},
	originSalesReturn:    {originSalesReturn, "biz_sales_return", "biz_sales_return_item", docOtherIn, "warehouse_id", "customer_id", "", ""},
	originPurchaseOrder:  {originPurchaseOrder, "biz_purchase", "biz_purchase_item", docPurchaseIn, "warehouse_id", "supplier_id", "received_milli", "estimated"},
	originPurchaseReturn: {originPurchaseReturn, "biz_purchase_return", "biz_purchase_return_item", docOtherOut, "warehouse_id", "supplier_id", "", ""},
}

// 退货映射到 other_in / other_out 说明：字典 biz_stock_doc_type 冻结的八个取值里没有
// 「销售退货入库」「采购退货出库」这两个方向位，用其他出入库承载，方向正确、
// 来源靠 origin_doc_type 区分。这是本次暴露的字典缺口，已按规则上报而不是自己加值。
func lookupOrigin(t string) (originSpec, error) {
	sp, ok := originSpecs[strings.TrimSpace(t)]
	if !ok {
		return sp, badReq("不支持的上游单据类型：" + t + "（可用：" + originSalesOrder + "/" + originSalesReturn + "/" + originPurchaseOrder + "/" + originPurchaseReturn + "）")
	}
	return sp, nil
}

// approvedStatuses 是「已经审核过、可以驱动库存」的上游状态，即 docflow 的「已生效」名单。
// 草稿与驳回的上游单不能生成库存单，否则未生效的业务就动了库存。
var approvedStatuses = docflow.EffectiveStatuses

// openDocStatuses 是仍然占用额度的库存单据状态：这些状态的单已经或将会记账，
// 生成时必须把它们的数量从剩余里扣掉，防止重复生成造成两次库存变化。
var openDocStatuses = []string{docflow.StatusDraft, docflow.StatusSubmitted, docflow.StatusApproved, docflow.StatusPartDone, docflow.StatusDone}

// ListUpstreamAvailable 列出某种上游单据里「可出库 / 可入库」的剩余数量。
//
// 剩余 = 明细数量 - 上游已执行数量 - 已经从该单生成出去的库存单数量。
// 第三项必须有：表结构里 biz_stock_doc_item 没有 origin_line_id，
// 逐行的占用只能靠「同一 origin 单据下已生成的单」聚合回来，这是当前可用的最准口径。
func (s *Service) ListUpstreamAvailable(ctx context.Context, originType string, originID idgen.ID, page, pageSize int) ([]UpstreamLineView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	sp, err := lookupOrigin(originType)
	if err != nil {
		return nil, 0, err
	}
	type headRow struct {
		ID        idgen.ID
		Code      string
		DocDate   Date
		Status    string
		Warehouse idgen.ID
		Partner   idgen.ID
		Owner     idgen.ID
		Estimated bool
	}
	var heads []headRow
	headSel := []string{"id", "code", "doc_date", "status", sp.Warehouse + " AS warehouse", sp.Partner + " AS partner", "owner_id AS owner"}
	if sp.EstimateCol != "" {
		headSel = append(headSel, sp.EstimateCol+" AS estimated")
	}
	hq := s.db.WithContext(ctx).Table(sp.HeadTable).
		Select(headSel).
		Where("tenant_id = ? AND deleted_at IS NULL AND status IN ?", tid, approvedStatuses)
	if originID != 0 {
		hq = hq.Where("id = ?", int64(originID))
	}
	var headTotal int64
	if err := hq.Session(&gorm.Session{}).Count(&headTotal).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计上游单据失败: %w", err)
	}
	err = hq.Session(&gorm.Session{}).Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Scan(&heads).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查上游单据失败: %w", err)
	}
	if len(heads) == 0 {
		return []UpstreamLineView{}, headTotal, nil
	}
	headIDs := make([]idgen.ID, 0, len(heads))
	for _, h := range heads {
		headIDs = append(headIDs, h.ID)
	}
	type itemRow struct {
		ID        idgen.ID
		DocID     idgen.ID
		LineNo    int
		GoodsID   idgen.ID
		SKUID     idgen.ID
		BatchID   idgen.ID
		UOM       string
		QtyMilli  int64
		DoneMilli int64
		Price     int64
	}
	sel := "id, doc_id, line_no, goods_id, sku_id, batch_id, uom, qty_milli, unit_price_micro AS price"
	if sp.DoneCol != "" {
		sel += ", " + sp.DoneCol + " AS done_milli"
	} else {
		sel += ", 0 AS done_milli"
	}
	var items []itemRow
	err = s.db.WithContext(ctx).Table(sp.ItemTable).Select(sel).
		Where("tenant_id = ? AND doc_id IN ?", tid, idList(headIDs)).
		Order("doc_id ASC, line_no ASC").Scan(&items).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查上游明细失败: %w", err)
	}
	// 已生成占用：同一 origin 单据下、状态仍占用额度的库存单明细数量，按商品+批次聚合。
	type genAgg struct {
		OriginDocID idgen.ID
		GoodsID     idgen.ID
		BatchID     idgen.ID
		QtyMilli    int64
	}
	var aggs []genAgg
	err = s.db.WithContext(ctx).Raw("SELECT d.origin_doc_id, i.goods_id, i.batch_id, SUM(i.qty_milli) AS qty_milli "+
		"FROM biz_stock_doc d JOIN biz_stock_doc_item i ON i.doc_id = d.id "+
		"WHERE d.tenant_id = ? AND d.origin_doc_type = ? AND d.origin_doc_id IN ? AND d.deleted_at IS NULL AND d.status IN ? "+
		"GROUP BY d.origin_doc_id, i.goods_id, i.batch_id",
		tid, sp.OriginType, idList(headIDs), openDocStatuses).Scan(&aggs).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 汇总已生成数量失败: %w", err)
	}
	generated := map[[3]int64]int64{}
	for _, a := range aggs {
		generated[[3]int64{int64(a.OriginDocID), int64(a.GoodsID), int64(a.BatchID)}] = a.QtyMilli
	}
	// 已经生成过的那张库存单，回带 id 供页面直接跳过去，而不是让用户重复点生成。
	type genDoc struct {
		OriginDocID idgen.ID
		DocID       idgen.ID
	}
	var gds []genDoc
	err = s.db.WithContext(ctx).Raw("SELECT origin_doc_id, MIN(id) AS doc_id FROM biz_stock_doc "+
		"WHERE tenant_id = ? AND origin_doc_type = ? AND origin_doc_id IN ? AND deleted_at IS NULL AND status IN ? GROUP BY origin_doc_id",
		tid, sp.OriginType, idList(headIDs), openDocStatuses).Scan(&gds).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查已生成单据失败: %w", err)
	}
	genDocBy := map[idgen.ID]idgen.ID{}
	for _, g := range gds {
		genDocBy[g.OriginDocID] = g.DocID
	}
	headBy := map[idgen.ID]headRow{}
	whIDs := make([]idgen.ID, 0, len(heads))
	for _, h := range heads {
		headBy[h.ID] = h
		whIDs = append(whIDs, h.Warehouse)
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	out := make([]UpstreamLineView, 0, len(items))
	for _, it := range items {
		h := headBy[it.DocID]
		gk := [3]int64{int64(h.ID), int64(it.GoodsID), int64(it.BatchID)}
		remaining := it.QtyMilli - it.DoneMilli - generated[gk]
		if remaining <= 0 {
			continue
		}
		out = append(out, UpstreamLineView{
			OriginDocType: sp.OriginType, OriginDocID: h.ID, OriginCode: h.Code,
			OriginLineID: it.ID, LineNo: it.LineNo, GoodsID: it.GoodsID, GoodsName: np.goods[it.GoodsID],
			WarehouseID: h.Warehouse, PartnerID: h.Partner, UOM: it.UOM,
			QtyMilli: it.QtyMilli, DoneMilli: it.DoneMilli, RemainingMilli: remaining,
			UnitPriceMicro: it.Price, GeneratedDocID: genDocBy[h.ID], Estimated: h.Estimated,
		})
	}
	return out, int64(len(out)), nil
}

// GenerateFromUpstream 从上游单据生成一张草稿库存单。
//
// 重复生成的两道锁：
//  1. 同一 (origin_doc_type, origin_doc_id) 只要已存在状态仍占用额度的库存单，就直接拒绝，
//     并把已有单号回传给用户 —— 这是「不许产生两次库存变化」的主保证；
//  2. 生成出来的是草稿，草稿不动库存，真正的库存变化只在审核时发生，
//     而审核由 docflow 的条件更新与流水幂等键双重去重。
//
// 上游的 delivered_milli / received_milli 由销售、采购泳道自己维护，本模块不写它们的表。
func (s *Service) GenerateFromUpstream(ctx context.Context, f GenerateForm, scope *datascope.Scope, idemKey string) (*DocView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := lookupOrigin(f.OriginDocType)
	if err != nil {
		return nil, err
	}
	if f.OriginDocID == 0 {
		return nil, badReq("必须指定上游单据")
	}
	lines, _, err := s.ListUpstreamAvailable(ctx, sp.OriginType, f.OriginDocID, 1, 500)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, response.Conflict("error.conflict").WithMsg("该上游单据没有可生成的剩余数量")
	}
	wh := f.WarehouseID
	if wh == 0 {
		wh = lines[0].WarehouseID
	}
	if wh == 0 {
		return nil, badReq("上游单据没有仓库，请指定入库/出库仓库")
	}
	items := make([]DocItemForm, 0, len(lines))
	for _, l := range lines {
		items = append(items, DocItemForm{
			GoodsID: l.GoodsID, QtyMilli: l.RemainingMilli, UOM: l.UOM, UnitPriceMicro: l.UnitPriceMicro,
		})
	}
	docDate := nowUTC()
	form := DocForm{
		DocDate: MakeDate(docDate), DocType: sp.StockType, WarehouseID: wh,
		PartnerID: lines[0].PartnerID, OwnerID: idgen.ID(scopeOwner(scope)), Items: items,
		Remark: "由上游单据 " + lines[0].OriginCode + " 生成",
	}
	var newID idgen.ID
	// 部门在事务之外取（PG 事务内一句失败即整事务 aborted）。
	preDept, err := s.deptOf(ctx, form.OwnerID)
	if err != nil {
		return nil, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先占 origin 唯一性：已有同来源且仍占用额度的单，直接把单号告诉用户。
		var exist StockDoc
		q := tx.Where("tenant_id = ? AND origin_doc_type = ? AND origin_doc_id = ? AND deleted_at IS NULL AND status IN ?",
			tid, sp.OriginType, int64(f.OriginDocID), openDocStatuses)
		if err := q.Order("id ASC").First(&exist).Error; err == nil {
			return response.Conflict("error.conflict").WithMsg("该上游单据已生成库存单 " + exist.Code + "（状态 " + exist.Status + "），不能重复生成")
		} else if !isNotFound(err) {
			return fmt.Errorf("stock: 查重来源单据失败: %w", err)
		}
		if err := s.guard.EnsureOpen(ctx, tid, docDate); err != nil {
			return err
		}
		prepared, err := s.prepareItems(ctx, tx, tid, specOf(sp.StockType), form)
		if err != nil {
			return err
		}
		code, err := s.seq.NextInTx(tx, ctx, tid, sp.StockType, docDate)
		if err != nil {
			return err
		}
		var totalQty, totalAmount int64
		for _, it := range prepared {
			totalQty += it.QtyMilli
			totalAmount += it.AmountCent
		}
		doc := StockDoc{
			Code: code, DocDate: MakeDate(docDate), Status: docflow.StatusDraft,
			DocType: sp.StockType, WarehouseID: wh, PartnerID: lines[0].PartnerID,
			OriginDocType: sp.OriginType, OriginDocID: f.OriginDocID,
			Estimated: lines[0].Estimated && sp.StockType == docPurchaseIn,
			Period:    periodKeyOf(docDate), TotalQtyMilli: totalQty, TotalAmountCent: totalAmount,
			OwnerID: form.OwnerID, Remark: form.Remark,
		}
		doc.TenantID = idgen.ID(tid)
		doc.DeptID = preDept
		if err := tx.Create(&doc).Error; err != nil {
			if isDuplicateKey(err) {
				return response.Conflict("error.conflict").WithMsg("单号重复，请重试")
			}
			return fmt.Errorf("stock: 生成库存单失败: %w", err)
		}
		newID = doc.ID
		if err := s.bindBatches(ctx, tx, tid, &doc, prepared, items); err != nil {
			return err
		}
		persisted, err := syncItems(ctx, tx, tid, doc.ID, prepared)
		if err != nil {
			return err
		}
		return s.syncLineSerials(ctx, tx, tid, &doc, persisted, items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetDoc(ctx, newID, scope)
}
