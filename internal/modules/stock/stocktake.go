package stock

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// SaveStocktake 新建或修改盘点单。
//
// 账面数量（book_milli）一律由后端在保存时对 biz_stock 做快照，请求里给多少都不认：
// 盘点的意义就是「账上有多少 vs 实际数了多少」，账面值如果能让前端传，差异就造假了。
// diff_milli 恒等于 actual - book，差异金额按当前成本单价算。
func (s *Service) SaveStocktake(ctx context.Context, id idgen.ID, f StocktakeForm, scope *datascope.Scope) (*StocktakeView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	if f.DocDate.IsZero() {
		return nil, badReq("盘点日期不能为空")
	}
	if f.WarehouseID == 0 {
		return nil, badReq("盘点仓库不能为空")
	}
	if len(f.Items) == 0 {
		return nil, badReq("盘点明细不能为空")
	}
	scopeType := strings.TrimSpace(f.ScopeType)
	if scopeType == "" {
		scopeType = "all"
	}
	switch scopeType {
	case "all", "category", "goods":
	default:
		return nil, badReq("未知的盘点范围：" + scopeType)
	}
	if scopeType == "category" && f.CategoryID == 0 {
		return nil, badReq("按分类盘点必须选择分类")
	}
	// 归属校验与部门解析放在事务之外（PG 的 25P02 教训同 SaveDoc）。
	owner := f.OwnerID
	if owner == 0 {
		owner = idgen.ID(scopeOwner(scope))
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
		if err := s.guard.EnsureOpen(ctx, tid, f.DocDate.Time()); err != nil {
			return err
		}
		var cur Stocktake
		if id != 0 {
			q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
			if cond, args, ok := scope.UserIDCond("owner_id"); ok {
				q = q.Where(cond, args...)
			}
			if err := q.First(&cur).Error; err != nil {
				if isNotFound(err) {
					return errDocGone()
				}
				return fmt.Errorf("stock: 查盘点单失败: %w", err)
			}
			if cur.Status != docflow.StatusDraft && cur.Status != docflow.StatusRejected {
				return response.Conflict("error.conflict").WithMsg("只有草稿或已驳回的盘点单可以修改，请先反审核")
			}
		} else {
			code, err := s.seq.NextInTx(tx, ctx, tid, "stocktake", f.DocDate.Time())
			if err != nil {
				return err
			}
			cur = Stocktake{Status: docflow.StatusDraft, Code: code}
		}
		cur.TenantID = idgen.ID(tid)
		cur.DocDate = f.DocDate
		cur.WarehouseID = f.WarehouseID
		cur.Period = periodKeyOf(f.DocDate.Time())
		cur.Remark = strings.TrimSpace(f.Remark)
		// 盲盘开关随保存落库；只有草稿/已驳回能进来，所以更新时允许改。
		cur.Blind = f.Blind
		cur.ScopeType = scopeType
		cur.CategoryID = f.CategoryID
		owner := f.OwnerID
		if owner == 0 {
			owner = idgen.ID(scopeOwner(scope))
		}
		cur.OwnerID = owner
		cur.DeptID = dept
		// 先落主单（拿到 doc_id），再算账面快照与差异写明细，最后把合计回写主单：
		// 明细行有 (doc_id, line_no) 唯一索引且必须挂在真实主单下，
		// 而合计又要从明细汇总出来，这个先后顺序不能换。
		if id == 0 {
			if err := tx.Create(&cur).Error; err != nil {
				if isDuplicateKey(err) {
					return response.Conflict("error.conflict").WithMsg("盘点单号重复，请重试")
				}
				return fmt.Errorf("stock: 新建盘点单失败: %w", err)
			}
		} else if err := tx.Save(&cur).Error; err != nil {
			return fmt.Errorf("stock: 保存盘点单失败: %w", err)
		}
		savedID = cur.ID
		for _, f := range f.Items {
			if err := s.checkOneLocation(ctx, tx, tid, cur.WarehouseID, f.LocationID); err != nil {
				return err
			}
		}
		if err := s.snapshotStocktakeItems(ctx, tx, tid, &cur, f.Items); err != nil {
			return err
		}
		return tx.WithContext(ctx).Model(&Stocktake{}).Where("id = ?", int64(cur.ID)).
			Updates(map[string]any{
				"total_qty_milli":   cur.TotalQtyMilli,
				"total_amount_cent": cur.TotalAmountCent,
				"diff_lines":        cur.DiffLines,
				"diff_amount_cent":  cur.DiffAmountCent,
			}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetStocktake(ctx, savedID, scope)
}

// snapshotStocktakeItems 算账面/差异并落明细，同时回写主单合计。
func (s *Service) snapshotStocktakeItems(ctx context.Context, tx *gorm.DB, tid int64, doc *Stocktake, forms []StocktakeItemForm) error {
	goodsIDs := make([]idgen.ID, 0, len(forms))
	for _, f := range forms {
		if f.GoodsID == 0 {
			return badReq("盘点明细必须选择商品")
		}
		goodsIDs = append(goodsIDs, f.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	var existing []StocktakeItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Find(&existing).Error; err != nil {
		return fmt.Errorf("stock: 查盘点明细失败: %w", err)
	}
	// 与库存单据同一套差异同步：先删掉本次不再保留的行，再插入/更新新行号。
	// (doc_id, line_no) 是唯一索引，后删会撞出一个假的「行号重复」。
	del := make([]int64, 0, len(existing))
	keep := map[idgen.ID]bool{}
	for _, f := range forms {
		if f.ID != 0 {
			keep[f.ID] = true
		}
	}
	for _, e := range existing {
		if !keep[e.ID] {
			del = append(del, int64(e.ID))
		}
	}
	if len(del) > 0 {
		if err := tx.Where("id IN ? AND doc_id = ?", del, int64(doc.ID)).Delete(&StocktakeItem{}).Error; err != nil {
			return fmt.Errorf("stock: 删除盘点明细失败: %w", err)
		}
	}
	var totalQty, totalAmount, diffAmount int64
	diffLines := 0
	for i, f := range forms {
		key := stockKeyOf(tid, f.GoodsID, doc.WarehouseID, f.BatchID)
		book, err := balanceOf(ctx, tx, key)
		if err != nil {
			return err
		}
		if f.LocationID != 0 {
			book, err = balanceAtLocation(ctx, tx, key, f.LocationID)
			if err != nil {
				return err
			}
		}
		if f.BatchID != 0 {
			if _, err := checkBatchExists(ctx, tx, tid, f.BatchID, f.GoodsID); err != nil {
				return err
			}
		}
		cost, err := stockUnitCost(ctx, tx, key, gm[f.GoodsID].CostMethod)
		if err != nil {
			return err
		}
		diff := f.ActualMilli - book
		amount := mulDivQtyCost(diff, cost)
		if diff != 0 {
			diffLines++
		}
		totalQty += f.ActualMilli
		totalAmount += mulDivQtyCost(f.ActualMilli, cost)
		diffAmount += amount
		row := StocktakeItem{
			DocID: doc.ID, LineNo: i + 1, GoodsID: f.GoodsID, BatchID: f.BatchID, LocationID: f.LocationID,
			BookMilli: book, ActualMilli: f.ActualMilli, DiffMilli: diff,
			UnitCostMicro: cost, DiffAmountCent: amount, Remark: strings.TrimSpace(f.Remark),
		}
		row.TenantID = idgen.ID(tid)
		if f.ID != 0 {
			var cur StocktakeItem
			if err := tx.Where("id = ? AND doc_id = ?", int64(f.ID), int64(doc.ID)).First(&cur).Error; err != nil {
				if isNotFound(err) {
					return badReq("盘点明细行不存在或不属于该单：" + f.ID.String())
				}
				return fmt.Errorf("stock: 查盘点明细行失败: %w", err)
			}
			keep[f.ID] = true
			row.ID = f.ID
			row.CreatedAt = cur.CreatedAt
			if err := tx.Omit("created_at").Save(&row).Error; err != nil {
				return fmt.Errorf("stock: 更新盘点明细失败: %w", err)
			}
			continue
		}
		if err := tx.Create(&row).Error; err != nil {
			if isDuplicateKey(err) {
				return response.Conflict("error.conflict").WithMsg("盘点行号重复，请刷新后重试")
			}
			return fmt.Errorf("stock: 插入盘点明细失败: %w", err)
		}
		keep[row.ID] = true
	}
	doc.TotalQtyMilli = totalQty
	doc.TotalAmountCent = totalAmount
	doc.DiffLines = diffLines
	doc.DiffAmountCent = diffAmount
	return nil
}

// balanceOf 读一个库存键的现存量；没有台账行按 0 计（盘点允许盘出账上为 0 的实盘差异）。
func balanceOf(ctx context.Context, tx *gorm.DB, k stockKey) (int64, error) {
	var q int64
	col, args := k.whereArgs()
	err := tx.WithContext(ctx).Raw("SELECT COALESCE(SUM(qty_milli),0) FROM biz_stock WHERE "+col, args...).Scan(&q).Error
	if err != nil {
		return 0, fmt.Errorf("stock: 查账面数量失败: %w", err)
	}
	return q, nil
}

// balanceAtLocation 读某库位的账面数量：由流水按 location_id 聚合。
// 未指定库位的历史流水不参与，所以「按库位盘点」只适用于启用库位之后发生的业务。
func balanceAtLocation(ctx context.Context, tx *gorm.DB, k stockKey, locationID idgen.ID) (int64, error) {
	var q int64
	col, args := k.whereArgs()
	args = append(args, int64(locationID))
	err := tx.WithContext(ctx).Raw("SELECT COALESCE(SUM(qty_milli),0) FROM biz_stock_ledger WHERE "+col+" AND location_id = ?", args...).Scan(&q).Error
	if err != nil {
		return 0, fmt.Errorf("stock: 查库位账面数量失败: %w", err)
	}
	return q, nil
}

// DoStocktakeAction 执行盘点单动作。approve 生成盘盈/盘亏流水，unapprove/reverse 原样冲回。
func (s *Service) DoStocktakeAction(ctx context.Context, id idgen.ID, action docflow.Action, opts AuditOptions) (*StocktakeView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	idemScope, err := normalizeIdemScope(opts.IdemKey)
	if err != nil {
		return nil, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
		if cond, args, ok := opts.Scope.UserIDCond("owner_id"); ok {
			q = q.Where(cond, args...)
		}
		var doc Stocktake
		if err := q.First(&doc).Error; err != nil {
			if isNotFound(err) {
				return errDocGone()
			}
			return fmt.Errorf("stock: 查盘点单失败: %w", err)
		}
		if idemScope != "" {
			used, err := hasIdemKey(ctx, tx, tid, idemScope+":")
			if err != nil {
				return err
			}
			if used {
				return response.Conflict("error.conflict").WithMsg("该请求已处理（幂等键命中），未重复记账")
			}
		}
		if _, err := docflow.ApplyInTx(tx, ctx, s.guard, &Stocktake{}, int64(id), doc.Status, action,
			docflow.Options{TenantID: tid, DocDate: doc.DocDate.Time()}); err != nil {
			return err
		}
		switch action {
		case docflow.ActionApprove:
			return s.postStocktake(ctx, tx, tid, &doc, idemScope)
		case docflow.ActionUnapprove, docflow.ActionReverse:
			return s.reverseStocktake(ctx, tx, tid, &doc, idemScope)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetStocktake(ctx, id, opts.Scope)
}

// postStocktake 按差异生成盘盈/盘亏流水：
// diff_milli > 0 走 gain（盘盈入库），< 0 走 loss（盘亏出库，同样经 CAS 扣减，扣不到就整笔拒绝）。
// 流水的 doc_type 用字典里的 gain/loss，doc_id 指向盘点单，origin_doc_type 标出这张差异来自盘点。
func (s *Service) postStocktake(ctx context.Context, tx *gorm.DB, tid int64, doc *Stocktake, idemScope string) error {
	var items []StocktakeItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("stock: 查盘点明细失败: %w", err)
	}
	if len(items) == 0 {
		return badReq("盘点单没有明细，不能审核")
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.DiffMilli == 0 {
			continue
		}
		method := gm[it.GoodsID].CostMethod
		docType := docGain
		if it.DiffMilli < 0 {
			docType = docLoss
		}
		meta := moveMeta{
			DocType: docType, DocID: doc.ID, DocCode: doc.Code, LineID: it.ID,
			OwnerID: doc.OwnerID, DeptID: doc.DeptID, LocationID: it.LocationID,
			OriginDocType: "stocktake", OriginDocID: doc.ID,
			DocDate: doc.DocDate.Time(), IdemKey: lineIdemKey(idemScope, it.ID, ""),
		}
		mv := move{Key: stockKeyOf(tid, it.GoodsID, doc.WarehouseID, it.BatchID),
			Mode: modeForDelta(it.DiffMilli), DeltaMilli: it.DiffMilli, Method: method,
			InCostMicro: it.UnitCostMicro, Meta: meta}
		unit, _, err := applyMove(ctx, tx, mv)
		if err != nil {
			var re *response.Error
			if errors.As(err, &re) {
				return err // 库存不足/成本层不足这类已带可读文案，原样给前端
			}
			return fmt.Errorf("stock: 盘点单 %s 第 %d 行记账失败: %w", doc.Code, it.LineNo, err)
		}
		// 记账后的实际成本回写，页面显示的差异金额与流水一致。
		if unit != it.UnitCostMicro {
			amt := mulDivQtyCost(it.DiffMilli, unit)
			if err := tx.WithContext(ctx).Model(&StocktakeItem{}).Where("id = ?", int64(it.ID)).
				Updates(map[string]any{"unit_cost_micro": unit, "diff_amount_cent": amt}).Error; err != nil {
				return fmt.Errorf("stock: 回写盘点差异成本失败: %w", err)
			}
		}
	}
	return nil
}

// reverseStocktake 冲回盘点差异：镜像该单产生的全部流水。
func (s *Service) reverseStocktake(ctx context.Context, tx *gorm.DB, tid int64, doc *Stocktake, idemScope string) error {
	var rows []StockLedger
	if err := tx.Where("tenant_id = ? AND doc_id = ? AND origin_doc_type = ?", tid, int64(doc.ID), "stocktake").
		Order("id ASC").Find(&rows).Error; err != nil {
		return fmt.Errorf("stock: 查盘点流水失败: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		mode := modeReverseReceipt
		if r.QtyMilli < 0 {
			mode = modeReverseIssue
		}
		var key *string
		if idemScope != "" {
			v := idemScope + ":r" + r.ID.String()
			key = &v
		}
		mv := move{Key: stockKeyOf(tid, r.GoodsID, r.WarehouseID, r.BatchID), Mode: mode,
			DeltaMilli: -r.QtyMilli, Method: gm[r.GoodsID].CostMethod, RevCostMicro: r.UnitCostMicro,
			Meta: moveMeta{DocType: r.DocType, DocID: r.DocID, DocCode: r.DocCode, LineID: r.LineID,
				OwnerID: r.OwnerID, DeptID: r.DeptID, LocationID: r.LocationID,
				OriginDocType: r.OriginDocType, OriginDocID: r.OriginDocID,
				DocDate: doc.DocDate.Time(), IdemKey: key}}
		if _, _, err := applyMove(ctx, tx, mv); err != nil {
			return fmt.Errorf("stock: 盘点单 %s 冲回失败: %w", doc.Code, err)
		}
	}
	return nil
}

// StocktakeListQuery 是盘点单列表条件。
type StocktakeListQuery struct {
	Keyword   string
	Status    string
	Warehouse idgen.ID
	From      string
	To        string
	Page      int
	PageSize  int
	Scope     *datascope.Scope
}

// ListStocktakes 分页查盘点单。
func (s *Service) ListStocktakes(ctx context.Context, q StocktakeListQuery) ([]StocktakeView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&Stocktake{}).Where("biz_stocktake.tenant_id = ?", tid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		base = base.Where("(code LIKE ? OR remark LIKE ?)", likeArg(kw), likeArg(kw))
	}
	if q.Status != "" {
		base = base.Where("status = ?", q.Status)
	}
	if q.Warehouse != 0 {
		base = base.Where("warehouse_id = ?", int64(q.Warehouse))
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
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计盘点单失败: %w", err)
	}
	var rows []Stocktake
	err = base.Session(&gorm.Session{}).Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查盘点单失败: %w", err)
	}
	return s.stocktakeViews(ctx, s.db, rows)
}

// GetStocktake 返回盘点单详情。
func (s *Service) GetStocktake(ctx context.Context, id idgen.ID, scope *datascope.Scope) (*StocktakeView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), tid)
	if cond, args, ok := scope.UserIDCond("owner_id"); ok {
		q = q.Where(cond, args...)
	}
	var row Stocktake
	if err := q.First(&row).Error; err != nil {
		if isNotFound(err) {
			return nil, errDocGone()
		}
		return nil, fmt.Errorf("stock: 查盘点单失败: %w", err)
	}
	views, _, err := s.stocktakeViews(ctx, s.db, []Stocktake{row})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, errDocGone()
	}
	return &views[0], nil
}

// stocktakeViews 组装盘点单返回结构，带出商品/仓库/批次名。
func (s *Service) stocktakeViews(ctx context.Context, tx *gorm.DB, rows []Stocktake) ([]StocktakeView, int64, error) {
	out := make([]StocktakeView, 0, len(rows))
	if len(rows) == 0 {
		return out, 0, nil
	}
	docIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		docIDs = append(docIDs, r.ID)
		whIDs = append(whIDs, r.WarehouseID)
	}
	var items []StocktakeItem
	if err := tx.WithContext(ctx).Where("doc_id IN ?", idList(docIDs)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查盘点明细失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	batchIDs := make([]idgen.ID, 0, len(items))
	locationIDs := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
		if it.BatchID != 0 {
			batchIDs = append(batchIDs, it.BatchID)
		}
		if it.LocationID != 0 {
			locationIDs = append(locationIDs, it.LocationID)
		}
	}
	np, err := s.loadNames(ctx, tx, dedup(goodsIDs), dedup(whIDs))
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
	// 盲盘在草稿/已提交/已驳回阶段不返回账面与差异：盘点人若能从接口读到账面，盲盘就被绕过了；
	// 驳回会回到可编辑状态，同样不能解密，否则改完照抄账面数即可。
	// 审核生效（approved/done）后恢复正常返回；非盲盘不受影响。
	masked := make(map[idgen.ID]bool, len(rows))
	for _, r := range rows {
		masked[r.ID] = r.Blind && (r.Status == docflow.StatusDraft || r.Status == docflow.StatusSubmitted ||
			r.Status == docflow.StatusRejected)
	}
	byDoc := make(map[idgen.ID][]StocktakeItemView, len(rows))
	for _, it := range items {
		iv := StocktakeItemView{
			ID: it.ID, DocID: it.DocID, LineNo: it.LineNo, GoodsID: it.GoodsID,
			GoodsName: np.goods[it.GoodsID], BatchID: it.BatchID, BatchNo: bno[it.BatchID],
			LocationID: it.LocationID, LocationName: locationNames[it.LocationID],
			BookMilli: it.BookMilli, ActualMilli: it.ActualMilli, DiffMilli: it.DiffMilli,
			UnitCostMicro: it.UnitCostMicro, DiffAmountCent: it.DiffAmountCent, Remark: it.Remark,
		}
		if masked[it.DocID] {
			iv.BookMilli = 0
			iv.DiffMilli = 0
			iv.DiffAmountCent = 0
			iv.Hidden = true
		}
		byDoc[it.DocID] = append(byDoc[it.DocID], iv)
	}
	for _, r := range rows {
		v := StocktakeView{
			ID: r.ID, Code: r.Code, Status: r.Status, OwnerID: r.OwnerID, DeptID: r.DeptID,
			Period: r.Period, WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID],
			TotalQtyMilli: r.TotalQtyMilli, TotalAmountCent: r.TotalAmountCent,
			DiffLines: r.DiffLines, DiffAmountCent: r.DiffAmountCent, Blind: r.Blind,
			ScopeType: r.ScopeType, CategoryID: r.CategoryID,
			Remark: r.Remark, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			Items: byDoc[r.ID], AllowedActions: actionNames(r.Status),
		}
		if masked[r.ID] {
			v.BlindHidden = true
			// 汇总的差异行数与差异金额同样是「差异」，一并清零，前端据此不渲染。
			v.DiffLines = 0
			v.DiffAmountCent = 0
		}
		if !r.DocDate.IsZero() {
			d := r.DocDate
			v.DocDate = &d
		}
		if v.Items == nil {
			v.Items = []StocktakeItemView{}
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

// DeleteStocktakes 删除盘点单（只删草稿/已驳回/已作废，且没产生过流水的）。
func (s *Service) DeleteStocktakes(ctx context.Context, ids []idgen.ID, scope *datascope.Scope) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return badReq("请选择要删除的盘点单")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("id IN ? AND tenant_id = ?", ids64(ids), tid)
		if cond, args, ok := scope.UserIDCond("owner_id"); ok {
			q = q.Where(cond, args...)
		}
		var rows []Stocktake
		if err := q.Find(&rows).Error; err != nil {
			return fmt.Errorf("stock: 查待删盘点单失败: %w", err)
		}
		if len(rows) != len(ids) {
			return datascope.Forbidden("盘点单", len(ids)-len(rows))
		}
		for _, r := range rows {
			switch r.Status {
			case docflow.StatusDraft, docflow.StatusRejected, docflow.StatusVoided:
			default:
				return response.Conflict("error.conflict").WithMsg("盘点单 " + r.Code + " 状态为 " + r.Status + "，不能删除")
			}
			var n int64
			if err := tx.Model(&StockLedger{}).Where("tenant_id = ? AND doc_id = ?", tid, int64(r.ID)).Count(&n).Error; err != nil {
				return fmt.Errorf("stock: 查流水失败: %w", err)
			}
			if n > 0 {
				return response.Conflict("error.conflict").WithMsg("盘点单 " + r.Code + " 已产生流水，请先反审核或红冲")
			}
			if err := tx.Where("doc_id = ?", int64(r.ID)).Delete(&StocktakeItem{}).Error; err != nil {
				return fmt.Errorf("stock: 删盘点明细失败: %w", err)
			}
			if err := tx.Where("id = ? AND tenant_id = ?", int64(r.ID), tid).Delete(&Stocktake{}).Error; err != nil {
				return fmt.Errorf("stock: 删盘点单失败: %w", err)
			}
		}
		return nil
	})
}
