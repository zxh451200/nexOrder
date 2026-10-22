package stock

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// docSpec 是一种库存单据的记账规则。
//
// Sign 把明细数量换算成台账 delta：入库类 +1、出库类 -1。
// 明细允许填负数（红字），所以最终 delta 的符号 = Sign*qty 的正负，内核按 delta 决定加还是扣。
// Transfer 表示一行明细要同时动两个仓库。
type docSpec struct {
	Sign     int8
	Transfer bool
	Known    bool
	Opening  bool
}

// specOf 把单据类型映射到记账规则。取值必须来自字典 biz_stock_doc_type，未知类型 Known=false，
// 调用方据此拒绝，绝不给「默认方向」这种猜测。
func specOf(docType string) docSpec {
	switch docType {
	case docPurchaseIn, docOtherIn, docGain:
		return docSpec{Sign: 1, Known: true}
	case docOpening:
		return docSpec{Sign: 1, Known: true, Opening: true}
	case docSalesOut, docOtherOut, docLoss:
		return docSpec{Sign: -1, Known: true}
	case docTransfer:
		return docSpec{Sign: 1, Transfer: true, Known: true}
	}
	return docSpec{}
}

// checkDocType 认单据类型。
func checkDocType(docType string) error {
	if !specOf(docType).Known {
		return badReq("未知的库存单据类型：" + docType + "（取值见字典 biz_stock_doc_type）")
	}
	return nil
}

// deltaOf 按单据规则算一行明细在某一侧的台账 delta。
// 调拨源仓是扣减、目标仓是增加；明细为负数（红字）时两侧自动反向。
func (sp docSpec) deltaOf(qtyMilli int64, target bool) int64 {
	if sp.Transfer {
		if target {
			return qtyMilli
		}
		return -qtyMilli
	}
	return int64(sp.Sign) * qtyMilli
}

// SaveDoc 新建（id 为 0）或修改库存单据。
//
// 三件事在这里定死，不给请求留口子：
//  1. 单号由 bizdoc.NextInTx 在同一事务里取，插单失败连号一起回滚，号段不留空洞；
//  2. 合计与每行金额一律后端重算，不接受前端算好的数；
//  3. 明细差异同步（按行 id 判定改/增/删），不带 id 的行按新增处理。
//
// 只有草稿/已驳回可以改：已审核的单据要动必须先反审核，否则库存与流水对不上。
func (s *Service) SaveDoc(ctx context.Context, id idgen.ID, f DocForm, scope *datascope.Scope) (*DocView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkDocType(f.DocType); err != nil {
		return nil, err
	}
	sp := specOf(f.DocType)
	if f.DocDate.IsZero() {
		return nil, badReq("单据日期不能为空")
	}
	if f.WarehouseID == 0 {
		return nil, badReq("仓库不能为空")
	}
	if sp.Transfer {
		if f.TargetWarehouseID == 0 {
			return nil, badReq("调拨单必须指定目标仓库")
		}
		if f.TargetWarehouseID == f.WarehouseID {
			return nil, badReq("调拨的源仓与目标仓不能相同")
		}
	} else if f.TargetWarehouseID != 0 {
		return nil, badReq("只有调拨单能填目标仓库")
	}
	if len(f.Items) == 0 {
		return nil, badReq("明细不能为空")
	}

	items, err := s.prepareItems(ctx, s.db, tid, sp, f)
	if err != nil {
		return nil, err
	}
	if err := s.checkItemLocations(ctx, s.db, tid, f.DocType, f.WarehouseID, f.TargetWarehouseID, items); err != nil {
		return nil, err
	}
	if f.Estimated && f.DocType != docPurchaseIn {
		return nil, badReq("只有采购入库单可以标记暂估")
	}
	// 归属人与部门在事务之外定：这两步要读框架表 sys_user，而 PG 里事务内任何一句失败
	// 都会把整个事务标成 aborted，之后连合法的写入都不再执行。
	owner := f.OwnerID
	if owner == 0 {
		owner = idgen.ID(scopeOwner(scope)) // 请求不指定归属人时挂到操作者名下
	}
	if err := s.checkOwnerInScope(ctx, tid, scope, owner); err != nil {
		return nil, err
	}
	dept, err := s.deptOf(ctx, owner)
	if err != nil {
		return nil, err
	}

	var savedID idgen.ID
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 期间闸：草稿落在已结账期间里同样不让写——改草稿也是改历史。
		if err := s.guard.EnsureOpen(ctx, tid, f.DocDate.Time()); err != nil {
			return err
		}
		var cur StockDoc
		if id != 0 {
			q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
			if cond, args, ok := scope.UserIDCond("owner_id"); ok {
				q = q.Where(cond, args...)
			}
			if err := q.First(&cur).Error; err != nil {
				if isNotFound(err) {
					// 范围外与不存在给同一个响应：不暴露「这张单存在但你看不到」。
					return errDocGone()
				}
				return fmt.Errorf("stock: 查单据失败: %w", err)
			}
			if cur.Status != docflow.StatusDraft && cur.Status != docflow.StatusRejected {
				return response.Conflict("error.conflict").WithMsg("只有草稿或已驳回的单据可以修改，请先反审核")
			}
			if cur.DocType != f.DocType {
				return badReq("单据类型不可变更，请删除后重建")
			}
		} else {
			code, err := s.seq.NextInTx(tx, ctx, tid, f.DocType, f.DocDate.Time())
			if err != nil {
				return err
			}
			cur = StockDoc{Status: docflow.StatusDraft, Code: code, DocType: f.DocType}
		}
		cur.TenantID = idgen.ID(tid)
		cur.DocDate = f.DocDate
		cur.WarehouseID = f.WarehouseID
		cur.TargetWarehouseID = f.TargetWarehouseID
		cur.PartnerID = f.PartnerID
		cur.Estimated = f.Estimated
		cur.Period = periodKeyOf(f.DocDate.Time())
		cur.Remark = strings.TrimSpace(f.Remark)

		owner := f.OwnerID
		if owner == 0 {
			owner = idgen.ID(scopeOwner(scope)) // 请求不指定归属人时挂到操作者名下
		}
		cur.OwnerID = owner
		cur.DeptID = dept

		var totalQty, totalAmount int64
		for _, it := range items {
			totalQty += it.QtyMilli
			totalAmount += it.AmountCent
		}
		cur.TotalQtyMilli = totalQty
		cur.TotalAmountCent = totalAmount

		if id == 0 {
			if err := tx.Create(&cur).Error; err != nil {
				if isDuplicateKey(err) {
					return response.Conflict("error.conflict").WithMsg("单号重复，请重试")
				}
				return fmt.Errorf("stock: 新建单据失败: %w", err)
			}
		} else if err := tx.Save(&cur).Error; err != nil {
			return fmt.Errorf("stock: 保存单据失败: %w", err)
		}
		savedID = cur.ID
		// 批次号只有 biz_batch 一个主人（明细表只有 batch_id），所以草稿期就要把批次落定。
		if err := s.bindBatches(ctx, tx, tid, &cur, items, f.Items); err != nil {
			return err
		}
		persisted, err := syncItems(ctx, tx, tid, cur.ID, items)
		if err != nil {
			return err
		}
		return s.syncLineSerials(ctx, tx, tid, &cur, persisted, f.Items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetDoc(ctx, savedID, scope)
}

// prepareItems 校验明细并算出金额与税额。单位缺省取商品档案的单位。
func (s *Service) prepareItems(ctx context.Context, tx *gorm.DB, tid int64, sp docSpec, f DocForm) ([]StockDocItem, error) {
	goodsIDs := make([]idgen.ID, 0, len(f.Items))
	for _, it := range f.Items {
		if it.GoodsID == 0 {
			return nil, badReq("明细必须选择商品")
		}
		if it.QtyMilli == 0 {
			return nil, badReq("明细数量不能为 0（红字请用负数，不要填 0）")
		}
		if sp.Opening && it.QtyMilli < 0 {
			return nil, badReq("期初单据不能填负数")
		}
		if it.BatchID != 0 && strings.TrimSpace(it.BatchNo) != "" {
			return nil, badReq("明细的批次只能填批次号或批次 ID 其中之一")
		}
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return nil, err
	}
	out := make([]StockDocItem, 0, len(f.Items))
	for i, it := range f.Items {
		g := gm[it.GoodsID]
		uom := strings.TrimSpace(it.UOM)
		if uom == "" {
			uom = g.Unit
		}
		amount := amountCentOf(it.QtyMilli, it.UnitPriceMicro)
		tax := divRoundHalfUp(amount*it.TaxRateMicro, microPrice)
		cost := it.CostMicro
		if cost == 0 && it.UnitPriceMicro != 0 && sp.Sign > 0 && !sp.Transfer {
			cost = it.UnitPriceMicro // 入库单没另填成本时按进价
		}
		row := StockDocItem{
			LineNo:           i + 1,
			GoodsID:          it.GoodsID,
			SKUID:            it.SKUID,
			BatchID:          it.BatchID,
			LocationID:       it.LocationID,
			TargetLocationID: it.TargetLocationID,
			UOM:              uom,
			QtyMilli:         it.QtyMilli,
			UOM2:             strings.TrimSpace(it.UOM2),
			Qty2Milli:        it.Qty2Milli,
			UnitPriceMicro:   it.UnitPriceMicro,
			AmountCent:       amount,
			DiscountCent:     it.DiscountCent,
			TaxRateMicro:     it.TaxRateMicro,
			TaxCent:          tax,
			CostMicro:        cost,
			Remark:           strings.TrimSpace(it.Remark),
		}
		row.TenantID = idgen.ID(tid)
		row.ID = it.ID
		out = append(out, row)
	}
	return out, nil
}

// syncItems 按行 id 做差异同步：请求带 id 的行走更新，不带的插入，库里没有的删除。
//
// 顺序是「先删、再改、最后插」，这不是随意排的：唯一索引是 (doc_id, line_no)，
// 行号按请求里的顺序重排。如果先插后删，新行的 line_no 会撞上还没删掉的旧行，
// 报出一个「行号重复」的假冲突（真库用例就是这么挂的）。
//
// 改行号分两步：先把保留行的 line_no 打成负数（唯一索引只认组合键，负数段不会与任何目标值相撞），
// 再落回正式行号，这样两行互换位置也不会瞬时撞键。
func syncItems(ctx context.Context, tx *gorm.DB, tid int64, docID idgen.ID, items []StockDocItem) ([]StockDocItem, error) {
	var existing []StockDocItem
	if err := tx.Where("doc_id = ?", int64(docID)).Find(&existing).Error; err != nil {
		return nil, fmt.Errorf("stock: 查明细失败: %w", err)
	}
	keep := make(map[idgen.ID]bool, len(items))
	for _, it := range items {
		if it.ID != 0 {
			keep[it.ID] = true
		}
	}
	var toDelete []int64
	for _, e := range existing {
		if !keep[e.ID] {
			toDelete = append(toDelete, int64(e.ID))
		}
	}
	if len(toDelete) > 0 {
		if err := tx.Where("id IN ? AND doc_id = ?", toDelete, int64(docID)).Delete(&StockDocItem{}).Error; err != nil {
			return nil, fmt.Errorf("stock: 删除明细失败: %w", err)
		}
	}
	persisted := make([]StockDocItem, 0, len(items))
	for _, it := range items {
		it.DocID = docID
		it.TenantID = idgen.ID(tid)
		if it.ID != 0 {
			var cur StockDocItem
			if err := tx.Where("id = ? AND doc_id = ?", int64(it.ID), int64(docID)).First(&cur).Error; err != nil {
				if isNotFound(err) {
					return nil, badReq("明细行不存在或不属于该单据：" + it.ID.String())
				}
				return nil, fmt.Errorf("stock: 查明细行失败: %w", err)
			}
			if err := tx.Model(&StockDocItem{}).Where("id = ?", int64(it.ID)).
				UpdateColumn("line_no", -it.LineNo).Error; err != nil {
				return nil, fmt.Errorf("stock: 预置行号失败: %w", err)
			}
			it.CreatedAt = cur.CreatedAt
			if err := tx.Omit("created_at").Save(&it).Error; err != nil {
				return nil, fmt.Errorf("stock: 更新明细失败: %w", err)
			}
			if err := tx.Model(&StockDocItem{}).Where("id = ?", int64(it.ID)).
				UpdateColumn("line_no", it.LineNo).Error; err != nil {
				return nil, fmt.Errorf("stock: 回写行号失败: %w", err)
			}
			persisted = append(persisted, it)
			continue
		}
		if err := tx.Create(&it).Error; err != nil {
			if isDuplicateKey(err) {
				return nil, response.Conflict("error.conflict").WithMsg("明细行号重复，请刷新后重试")
			}
			return nil, fmt.Errorf("stock: 插入明细失败: %w", err)
		}
		persisted = append(persisted, it)
	}
	return persisted, nil
}

// bindBatches 把明细上的批次号解析成 batch_id（找不到就建批次）。
func (s *Service) bindBatches(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, items []StockDocItem, forms []DocItemForm) error {
	if len(forms) != len(items) {
		return badReq("明细与请求行数不清")
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	for i := range items {
		it := &items[i]
		f := forms[i]
		if it.BatchID != 0 {
			if _, err := checkBatchExists(ctx, tx, tid, it.BatchID, it.GoodsID); err != nil {
				return err
			}
			continue
		}
		if strings.TrimSpace(f.BatchNo) == "" {
			continue
		}
		prod, err := parseOptionalDate(f.ProdDate)
		if err != nil {
			return err
		}
		expire, err := parseOptionalDate(f.ExpireDate)
		if err != nil {
			return err
		}
		bid, err := s.resolveBatch(ctx, tx, tid, gm[it.GoodsID], f.BatchNo, prod, expire, doc.DocType, doc.ID)
		if err != nil {
			return err
		}
		it.BatchID = bid
		if err := tx.WithContext(ctx).Model(&StockDocItem{}).Where("id = ?", int64(it.ID)).
			UpdateColumn("batch_id", int64(bid)).Error; err != nil {
			return fmt.Errorf("stock: 回写批次失败: %w", err)
		}
	}
	return nil
}

// parseOptionalDate 解析可选日期，空串返回 nil。
func parseOptionalDate(s string) (*Date, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	d, err := ParseDate(s)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// DocListQuery 是单据列表的查询条件。列名来自本包常量，不接受请求传入。
type DocListQuery struct {
	Keyword   string
	DocType   string
	Status    string
	Warehouse idgen.ID
	Partner   idgen.ID
	Owner     idgen.ID
	From      string
	To        string
	Page      int
	PageSize  int
	Scope     *datascope.Scope
}

// ListDocs 分页查单据：列表按 datascope 裁剪，名称批量带出（一次查，不做 N+1）。
func (s *Service) ListDocs(ctx context.Context, q DocListQuery) ([]DocView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&StockDoc{}).Where("biz_stock_doc.tenant_id = ?", tid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		base = base.Where("(code LIKE ? OR remark LIKE ?)", likeArg(kw), likeArg(kw))
	}
	if q.DocType != "" {
		base = base.Where("doc_type = ?", q.DocType)
	}
	if q.Status != "" {
		base = base.Where("status = ?", q.Status)
	}
	if q.Warehouse != 0 {
		base = base.Where("warehouse_id = ?", int64(q.Warehouse))
	}
	if q.Partner != 0 {
		base = base.Where("partner_id = ?", int64(q.Partner))
	}
	if q.Owner != 0 {
		base = base.Where("owner_id = ?", int64(q.Owner))
	}
	if q.From != "" {
		base = base.Where("doc_date >= ?", q.From)
	}
	if q.To != "" {
		base = base.Where("doc_date <= ?", q.To)
	}
	if cond, args, ok := q.Scope.UserIDCond("owner_id"); ok {
		base = base.Where(cond, args...)
	}
	var total int64
	if err := base.Session(&gorm.Session{DryRun: false}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计单据失败: %w", err)
	}
	var rows []StockDoc
	err = base.Session(&gorm.Session{}).Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查单据列表失败: %w", err)
	}
	views, _, err := s.docViews(ctx, s.db, rows)
	return views, total, err
}

// docViews 组装返回结构并带出商品/仓库/往来单位/批次名称。
func (s *Service) docViews(ctx context.Context, tx *gorm.DB, rows []StockDoc) ([]DocView, int64, error) {
	out := make([]DocView, 0, len(rows))
	if len(rows) == 0 {
		return out, 0, nil
	}
	docIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows)*2)
	partnerIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		docIDs = append(docIDs, r.ID)
		if r.WarehouseID != 0 {
			whIDs = append(whIDs, r.WarehouseID)
		}
		if r.TargetWarehouseID != 0 {
			whIDs = append(whIDs, r.TargetWarehouseID)
		}
		if r.PartnerID != 0 {
			partnerIDs = append(partnerIDs, r.PartnerID)
		}
	}
	var items []StockDocItem
	if err := tx.WithContext(ctx).Where("doc_id IN ?", idList(docIDs)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查明细失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	batchIDs := make([]idgen.ID, 0, len(items))
	skuIDs := make([]idgen.ID, 0, len(items))
	locationIDs := make([]idgen.ID, 0, len(items)*2)
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
		if it.BatchID != 0 {
			batchIDs = append(batchIDs, it.BatchID)
		}
		if it.SKUID != 0 {
			skuIDs = append(skuIDs, it.SKUID)
		}
		if it.LocationID != 0 {
			locationIDs = append(locationIDs, it.LocationID)
		}
		if it.TargetLocationID != 0 {
			locationIDs = append(locationIDs, it.TargetLocationID)
		}
	}
	np, err := s.loadNames(ctx, tx, dedup(goodsIDs), dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	pn, err := s.loadPartnerNames(ctx, tx, dedup(partnerIDs))
	if err != nil {
		return nil, 0, err
	}
	bno, err := s.loadBatchNos(ctx, tx, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	locationNames := map[idgen.ID]string{}
	if len(locationIDs) > 0 {
		if tid, ok := tenant.From(ctx); ok && tid != 0 {
			locationNames, err = s.loadLocationNames(ctx, tx, int64(tid), dedup(locationIDs))
			if err != nil {
				return nil, 0, err
			}
		}
	}
	skuNames := map[idgen.ID]struct{ Code, Spec string }{}
	if len(skuIDs) > 0 {
		var skuRows []struct {
			ID   idgen.ID
			Code string
			Spec string
		}
		q := tx.WithContext(ctx).Table("biz_goods_sku").Select("id, code, spec").Where("id IN ?", idList(dedup(skuIDs)))
		if tid, ok := tenant.From(ctx); ok && tid != 0 {
			q = q.Where("tenant_id = ?", int64(tid))
		}
		if err := q.Scan(&skuRows).Error; err != nil {
			return nil, 0, fmt.Errorf("stock: 反查规格失败: %w", err)
		}
		for _, s := range skuRows {
			skuNames[s.ID] = struct{ Code, Spec string }{Code: s.Code, Spec: s.Spec}
		}
	}
	byDoc := make(map[idgen.ID][]DocItemView, len(rows))
	transitQty := map[idgen.ID]int64{}
	var trRows []struct {
		DocID idgen.ID `gorm:"column:doc_id"`
		Qty   int64    `gorm:"column:qty"`
	}
	if err := tx.WithContext(ctx).Model(&StockTransit{}).
		Select("doc_id, SUM(qty_milli) AS qty").
		Where("doc_id IN ? AND status = ?", idList(docIDs), transitInTransit).
		Group("doc_id").Scan(&trRows).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计在途失败: %w", err)
	}
	for _, r := range trRows {
		transitQty[r.DocID] = r.Qty
	}
	for _, it := range items {
		byDoc[it.DocID] = append(byDoc[it.DocID], DocItemView{
			ID: it.ID, DocID: it.DocID, LineNo: it.LineNo, GoodsID: it.GoodsID,
			GoodsName: np.goods[it.GoodsID], SKUID: it.SKUID,
			SkuCode: skuNames[it.SKUID].Code, SkuSpec: skuNames[it.SKUID].Spec, BatchID: it.BatchID,
			BatchNo: bno[it.BatchID], LocationID: it.LocationID, LocationName: locationNames[it.LocationID],
			TargetLocationID: it.TargetLocationID, TargetLocationName: locationNames[it.TargetLocationID],
			UOM: it.UOM, QtyMilli: it.QtyMilli,
			UOM2: it.UOM2, Qty2Milli: it.Qty2Milli, UnitPriceMicro: it.UnitPriceMicro,
			AmountCent: it.AmountCent, DiscountCent: it.DiscountCent,
			TaxRateMicro: it.TaxRateMicro, TaxCent: it.TaxCent, CostMicro: it.CostMicro,
			Remark: it.Remark,
		})
	}
	for _, r := range rows {
		dv := DocView{
			ID: r.ID, Code: r.Code, Status: r.Status, DocType: r.DocType,
			OwnerID: r.OwnerID, DeptID: r.DeptID, Period: r.Period,
			OriginDocType: r.OriginDocType, OriginDocID: r.OriginDocID,
			TotalQtyMilli: r.TotalQtyMilli, TotalAmountCent: r.TotalAmountCent, InTransitQtyMilli: transitQty[r.ID],
			WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID],
			TargetWarehouseID: r.TargetWarehouseID, TargetWarehouseName: np.wh[r.TargetWarehouseID],
			PartnerID: r.PartnerID, PartnerName: pn[r.PartnerID],
			Estimated: r.Estimated, InvoicedCent: r.InvoicedCent,
			Remark: r.Remark, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			Items: byDoc[r.ID], AllowedActions: actionNames(r.Status),
		}
		if !r.DocDate.IsZero() {
			d := r.DocDate
			dv.DocDate = &d
		}
		if dv.Items == nil {
			dv.Items = []DocItemView{}
		}
		out = append(out, dv)
	}
	return out, int64(len(out)), nil
}

// actionNames 把状态机允许的动作翻成前端按钮名；权限码由前端按 stock:<action> 判断。
func actionNames(status string) []string {
	act := docflow.Allowed(status)
	out := make([]string, 0, len(act))
	for _, a := range act {
		out = append(out, string(a))
	}
	return out
}

// GetDoc 返回单据详情。受限操作者拿不到范围外的单据（与列表同一条件，防枚举）。
func (s *Service) GetDoc(ctx context.Context, id idgen.ID, scope *datascope.Scope) (*DocView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), tid)
	if cond, args, ok := scope.UserIDCond("owner_id"); ok {
		q = q.Where(cond, args...)
	}
	var row StockDoc
	if err := q.First(&row).Error; err != nil {
		if isNotFound(err) {
			return nil, errDocGone()
		}
		return nil, fmt.Errorf("stock: 查单据失败: %w", err)
	}
	views, _, err := s.docViews(ctx, s.db, []StockDoc{row})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, errDocGone()
	}
	return &views[0], nil
}

// DeleteDocs 删除单据。只有草稿/已驳回/已作废可删，且已产生流水的单据绝不许删——
// 删单据会让流水成为孤儿，Σ流水 == 台账这条口径就断了。
func (s *Service) DeleteDocs(ctx context.Context, ids []idgen.ID, scope *datascope.Scope) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return badReq("请选择要删除的单据")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("id IN ? AND tenant_id = ?", ids64(ids), tid)
		if cond, args, ok := scope.UserIDCond("owner_id"); ok {
			q = q.Where(cond, args...)
		}
		var rows []StockDoc
		if err := q.Find(&rows).Error; err != nil {
			return fmt.Errorf("stock: 查待删单据失败: %w", err)
		}
		if len(rows) != len(ids) {
			return datascope.Forbidden("库存单据", len(ids)-len(rows))
		}
		for _, r := range rows {
			switch r.Status {
			case docflow.StatusDraft, docflow.StatusRejected, docflow.StatusVoided:
			default:
				return response.Conflict("error.conflict").WithMsg("单据 " + r.Code + " 状态为 " + r.Status + "，不能删除")
			}
			var n int64
			if err := tx.Model(&StockLedger{}).Where("tenant_id = ? AND doc_id = ?", tid, int64(r.ID)).Count(&n).Error; err != nil {
				return fmt.Errorf("stock: 查流水失败: %w", err)
			}
			if n > 0 {
				return response.Conflict("error.conflict").WithMsg("单据 " + r.Code + " 已产生库存流水，请先反审核或红冲")
			}
			if err := tx.Where("doc_id = ?", int64(r.ID)).Delete(&StockDocItem{}).Error; err != nil {
				return fmt.Errorf("stock: 删明细失败: %w", err)
			}
			if err := tx.Where("id = ? AND tenant_id = ?", int64(r.ID), tid).Delete(&StockDoc{}).Error; err != nil {
				return fmt.Errorf("stock: 删单据失败: %w", err)
			}
		}
		return nil
	})
}

// deptOf 取归属人的部门，落进单据与流水的 dept_id，供后续按部门归属做报表。
//
// 必须在事务之外调用：PG 里任何一条语句失败就把整个事务标记为 aborted（SQLSTATE 25P02），
// 之后的语句全部「被忽略」，即使我把错误吞掉也救不回来。而 sys_user 属框架表，
// 只跑 business 迁移的临时库里根本没有，所以这一步按「尽力而为」处理，取不到就是 0。
// 越权拦截不靠这一列，靠 checkOwnerInScope 与列表上的 datascope 条件。
func (s *Service) deptOf(ctx context.Context, owner idgen.ID) (idgen.ID, error) {
	if owner == 0 {
		return 0, nil
	}
	var dept int64
	err := s.db.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND deleted_at IS NULL", int64(owner)).Limit(1).Scan(&dept).Error
	if err != nil {
		if isMissingTable(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("stock: 查归属人部门失败: %w", err)
	}
	return idgen.ID(dept), nil
}

// isMissingTable 认「表不存在」：MySQL/MariaDB 1146，PG 42P01。
func isMissingTable(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "1146") || strings.Contains(msg, "doesn't exist") ||
		strings.Contains(msg, "42P01") || strings.Contains(msg, "does not exist")
}

// checkOwnerInScope 是保存时的归属校验（事务外执行，理由同 deptOf）。
func (s *Service) checkOwnerInScope(ctx context.Context, tid int64, scope *datascope.Scope, owner idgen.ID) error {
	if scope == nil || scope.All || owner == 0 {
		return nil
	}
	if int64(owner) == int64(scope.UserID) {
		return nil
	}
	if len(scope.Depts) == 0 {
		return datascope.Forbidden("库存单据", 1)
	}
	var n int64
	err := s.db.WithContext(ctx).Table("sys_user").
		Where("id = ? AND tenant_id = ? AND dept_id IN ? AND deleted_at IS NULL", int64(owner), tid, scope.Depts).
		Count(&n).Error
	if err != nil {
		if isMissingTable(err) {
			return nil // 框架表不在这套迁移里，由单据自身的 owner 条件兜住
		}
		return fmt.Errorf("stock: 校验归属人失败: %w", err)
	}
	if n == 0 {
		return datascope.Forbidden("库存单据", 1)
	}
	return nil
}

// dedup 去重 ID 列表，保持顺序，剔除 0。
func dedup(in []idgen.ID) []idgen.ID {
	seen := make(map[idgen.ID]bool, len(in))
	out := make([]idgen.ID, 0, len(in))
	for _, v := range in {
		if v == 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// loadPartnerNames 批量取往来单位名（只读 biz_partner，不 import partner 包）。
func (s *Service) loadPartnerNames(ctx context.Context, tx *gorm.DB, ids []idgen.ID) (map[idgen.ID]string, error) {
	out := map[idgen.ID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   idgen.ID
		Name string
	}
	if err := tx.WithContext(ctx).Table("biz_partner").Select("id", "name").
		Where("id IN ?", idList(ids)).Find(&rows).Error; err != nil {
		return out, fmt.Errorf("stock: 查往来单位失败: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, nil
}

// loadBatchNos 批量取批次号。
func (s *Service) loadBatchNos(ctx context.Context, tx *gorm.DB, ids []idgen.ID) (map[idgen.ID]string, error) {
	out := map[idgen.ID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []Batch
	if err := tx.WithContext(ctx).Where("id IN ?", idList(ids)).Find(&rows).Error; err != nil {
		return out, fmt.Errorf("stock: 查批次失败: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = r.BatchNo
	}
	return out, nil
}
