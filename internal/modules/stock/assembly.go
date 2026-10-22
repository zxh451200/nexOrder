package stock

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

const (
	docAssembly    = "assembly"
	docDisassembly = "disassembly"
)

type AssemblyListQuery struct {
	Keyword   string
	Status    string
	DocType   string
	Warehouse idgen.ID
	From      string
	To        string
	Page      int
	PageSize  int
	Scope     *datascope.Scope
}

func checkAssemblyType(t string) error {
	if t != docAssembly && t != docDisassembly {
		return badReq("未知的组装单据类型：" + t)
	}
	return nil
}

// scaleQty 按 BOM 产出比例换算组件用量：base * qty / output，half-up。
func scaleQty(base, qty, output int64) int64 {
	if output <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(base), big.NewInt(qty))
	return divRoundHalfUpBig(n, output)
}

func withLoss(qty, lossRateMicro int64) int64 {
	if lossRateMicro <= 0 {
		return qty
	}
	return qty + divRoundHalfUp(qty*lossRateMicro, 1_000_000)
}

// ListAssemblies 分页查组装/拆装单。
func (s *Service) ListAssemblies(ctx context.Context, q AssemblyListQuery) ([]AssemblyView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&Assembly{}).Where("biz_assembly.tenant_id = ?", tid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		base = base.Where("(code LIKE ? OR remark LIKE ?)", likeArg(kw), likeArg(kw))
	}
	if q.Status != "" {
		base = base.Where("status = ?", q.Status)
	}
	if q.DocType != "" {
		base = base.Where("doc_type = ?", q.DocType)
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
		return nil, 0, fmt.Errorf("stock: 统计组装单失败: %w", err)
	}
	var rows []Assembly
	if err := base.Session(&gorm.Session{}).Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查组装单失败: %w", err)
	}
	return s.assemblyViews(ctx, s.db, rows)
}

func (s *Service) GetAssembly(ctx context.Context, id idgen.ID, scope *datascope.Scope) (*AssemblyView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), tid)
	if cond, args, ok := scope.UserIDCond("owner_id"); ok {
		q = q.Where(cond, args...)
	}
	var row Assembly
	if err := q.First(&row).Error; err != nil {
		if isNotFound(err) {
			return nil, errDocGone()
		}
		return nil, fmt.Errorf("stock: 查组装单失败: %w", err)
	}
	views, _, err := s.assemblyViews(ctx, s.db, []Assembly{row})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, errDocGone()
	}
	return &views[0], nil
}

func (s *Service) assemblyViews(ctx context.Context, tx *gorm.DB, rows []Assembly) ([]AssemblyView, int64, error) {
	out := make([]AssemblyView, 0, len(rows))
	if len(rows) == 0 {
		return out, 0, nil
	}
	docIDs := make([]idgen.ID, 0, len(rows))
	goodsIDs := make([]idgen.ID, 0, len(rows)*2)
	whIDs := make([]idgen.ID, 0, len(rows))
	locIDs := make([]idgen.ID, 0, len(rows))
	batchIDs := make([]idgen.ID, 0, len(rows))
	bomIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		docIDs = append(docIDs, r.ID)
		goodsIDs = append(goodsIDs, r.ProductID)
		whIDs = append(whIDs, r.WarehouseID)
		if r.LocationID != 0 {
			locIDs = append(locIDs, r.LocationID)
		}
		if r.BatchID != 0 {
			batchIDs = append(batchIDs, r.BatchID)
		}
		if r.BOMID != 0 {
			bomIDs = append(bomIDs, r.BOMID)
		}
	}
	var items []AssemblyItem
	if err := tx.WithContext(ctx).Where("doc_id IN ?", idList(docIDs)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查组装明细失败: %w", err)
	}
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
		if it.BatchID != 0 {
			batchIDs = append(batchIDs, it.BatchID)
		}
	}
	tid, _ := tenant.From(ctx)
	names, err := s.loadGoodsLabels(ctx, tx, int64(tid), dedup(goodsIDs))
	if err != nil {
		return nil, 0, err
	}
	locNames := map[idgen.ID]string{}
	if len(locIDs) > 0 {
		locNames, err = s.loadLocationNames(ctx, tx, int64(tid), dedup(locIDs))
		if err != nil {
			return nil, 0, err
		}
	}
	batchNos, err := s.loadBatchNos(ctx, tx, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	bomCodes := map[idgen.ID]string{}
	if len(bomIDs) > 0 {
		var bs []GoodsBOM
		if err := tx.WithContext(ctx).Where("id IN ?", idList(bomIDs)).Find(&bs).Error; err != nil {
			return nil, 0, fmt.Errorf("stock: 查物料清单失败: %w", err)
		}
		for _, b := range bs {
			bomCodes[b.ID] = b.Code
		}
	}
	byDoc := map[idgen.ID][]AssemblyItemView{}
	for _, it := range items {
		byDoc[it.DocID] = append(byDoc[it.DocID], AssemblyItemView{
			ID: it.ID, LineNo: it.LineNo, Direction: it.Direction, GoodsID: it.GoodsID,
			GoodsName: names[it.GoodsID].Name, BatchID: it.BatchID, BatchNo: batchNos[it.BatchID],
			QtyMilli: it.QtyMilli, UnitCostMicro: it.UnitCostMicro, AmountCent: it.AmountCent, Remark: it.Remark,
		})
	}
	for _, r := range rows {
		v := AssemblyView{
			ID: r.ID, Code: r.Code, DocType: r.DocType, Status: r.Status,
			OwnerID: r.OwnerID, DeptID: r.DeptID, Period: r.Period,
			WarehouseID: r.WarehouseID, LocationID: r.LocationID, LocationName: locNames[r.LocationID],
			BOMID: r.BOMID, BOMCode: bomCodes[r.BOMID], ProductID: r.ProductID, ProductName: names[r.ProductID].Name,
			BatchID: r.BatchID, BatchNo: batchNos[r.BatchID],
			QtyMilli: r.QtyMilli, TotalQtyMilli: r.TotalQtyMilli, TotalAmountCent: r.TotalAmountCent,
			Remark: r.Remark, Items: byDoc[r.ID], AllowedActions: actionNames(r.Status),
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		if !r.DocDate.IsZero() {
			d := r.DocDate
			v.DocDate = &d
		}
		if v.Items == nil {
			v.Items = []AssemblyItemView{}
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

// SaveAssembly 新建/修改组装单。明细由 BOM 在保存时展开，请求不能直接改明细，
// 否则「组件用量」就有两个主人（BOM 与单据各一份）。
func (s *Service) SaveAssembly(ctx context.Context, id idgen.ID, f AssemblyForm, scope *datascope.Scope) (*AssemblyView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkAssemblyType(f.DocType); err != nil {
		return nil, err
	}
	if f.DocDate.IsZero() {
		return nil, badReq("单据日期不能为空")
	}
	if f.WarehouseID == 0 {
		return nil, badReq("仓库不能为空")
	}
	if f.BOMID == 0 {
		return nil, badReq("请选择物料清单")
	}
	if f.QtyMilli <= 0 {
		return nil, badReq("组装/拆装数量必须大于 0")
	}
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
		var bom GoodsBOM
		if err := tx.Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", int64(f.BOMID), tid).First(&bom).Error; err != nil {
			if isNotFound(err) {
				return badReq("物料清单不存在或已删除")
			}
			return fmt.Errorf("stock: 查物料清单失败: %w", err)
		}
		if !bom.Enabled {
			return conflict("物料清单 " + bom.Code + " 已停用，不能用于组装单")
		}
		if err := s.checkOneLocation(ctx, tx, tid, f.WarehouseID, f.LocationID); err != nil {
			return err
		}
		var cur Assembly
		if id != 0 {
			q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
			if cond, args, ok := scope.UserIDCond("owner_id"); ok {
				q = q.Where(cond, args...)
			}
			if err := q.First(&cur).Error; err != nil {
				if isNotFound(err) {
					return errDocGone()
				}
				return fmt.Errorf("stock: 查组装单失败: %w", err)
			}
			if cur.Status != docflow.StatusDraft && cur.Status != docflow.StatusRejected {
				return response.Conflict("error.conflict").WithMsg("只有草稿或已驳回的组装单可以修改")
			}
			if cur.DocType != f.DocType {
				return badReq("单据类型不可变更，请删除后重建")
			}
		} else {
			code, err := s.seq.NextInTx(tx, ctx, tid, f.DocType, f.DocDate.Time())
			if err != nil {
				return err
			}
			cur = Assembly{Code: code, Status: docflow.StatusDraft, DocType: f.DocType}
		}
		if f.BatchID != 0 {
			if _, err := checkBatchExists(ctx, tx, tid, f.BatchID, bom.GoodsID); err != nil {
				return err
			}
		}
		cur.TenantID = idgen.ID(tid)
		cur.DocDate = f.DocDate
		cur.WarehouseID = f.WarehouseID
		cur.LocationID = f.LocationID
		cur.BOMID = f.BOMID
		cur.ProductID = bom.GoodsID
		cur.BatchID = f.BatchID
		cur.QtyMilli = f.QtyMilli
		cur.Period = periodKeyOf(f.DocDate.Time())
		cur.OwnerID = owner
		cur.DeptID = dept
		cur.Remark = strings.TrimSpace(f.Remark)
		if id == 0 {
			if err := tx.Create(&cur).Error; err != nil {
				return fmt.Errorf("stock: 新建组装单失败: %w", err)
			}
		} else if err := tx.Save(&cur).Error; err != nil {
			return fmt.Errorf("stock: 保存组装单失败: %w", err)
		}
		savedID = cur.ID
		var bomItems []GoodsBOMItem
		if err := tx.Where("bom_id = ?", int64(bom.ID)).Order("line_no ASC").Find(&bomItems).Error; err != nil {
			return fmt.Errorf("stock: 查物料清单明细失败: %w", err)
		}
		if len(bomItems) == 0 {
			return badReq("物料清单没有组件")
		}
		lines := make([]AssemblyItem, 0, len(bomItems)+1)
		if f.DocType == docDisassembly {
			lines = append(lines, AssemblyItem{Direction: "out", GoodsID: bom.GoodsID, BatchID: f.BatchID, QtyMilli: f.QtyMilli})
		}
		for _, bi := range bomItems {
			q := withLoss(scaleQty(bi.QtyMilli, f.QtyMilli, bom.OutputQtyMilli), bi.LossRateMicro)
			if q <= 0 {
				q = 1
			}
			dir := "out"
			if f.DocType == docDisassembly {
				dir = "in"
			}
			lines = append(lines, AssemblyItem{Direction: dir, GoodsID: bi.GoodsID, QtyMilli: q})
		}
		if f.DocType == docAssembly {
			lines = append(lines, AssemblyItem{Direction: "in", GoodsID: bom.GoodsID, BatchID: f.BatchID, QtyMilli: f.QtyMilli})
		}
		if err := tx.Where("doc_id = ?", int64(cur.ID)).Delete(&AssemblyItem{}).Error; err != nil {
			return fmt.Errorf("stock: 清理组装明细失败: %w", err)
		}
		var totalQty int64
		for i := range lines {
			lines[i].DocID = cur.ID
			lines[i].LineNo = i + 1
			lines[i].TenantID = idgen.ID(tid)
			totalQty += lines[i].QtyMilli
			if err := tx.Create(&lines[i]).Error; err != nil {
				return fmt.Errorf("stock: 写组装明细失败: %w", err)
			}
		}
		return tx.Model(&Assembly{}).Where("id = ?", int64(cur.ID)).
			UpdateColumn("total_qty_milli", totalQty).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetAssembly(ctx, savedID, scope)
}

// DoAssemblyAction 执行组装单动作；approve 时按明细方向记账，unapprove/reverse 镜像冲回。
func (s *Service) DoAssemblyAction(ctx context.Context, id idgen.ID, action docflow.Action, opts AuditOptions) (*AssemblyView, error) {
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
		var doc Assembly
		if err := q.First(&doc).Error; err != nil {
			if isNotFound(err) {
				return errDocGone()
			}
			return fmt.Errorf("stock: 查组装单失败: %w", err)
		}
		if idemScope != "" {
			used, err := hasIdemKey(ctx, tx, tid, idemScope+":")
			if err != nil {
				return err
			}
			if used {
				return conflict("该请求已处理（幂等键命中），未重复记账")
			}
		}
		if _, err := docflow.ApplyInTx(tx, ctx, s.guard, &Assembly{}, int64(id), doc.Status, action,
			docflow.Options{TenantID: tid, DocDate: doc.DocDate.Time()}); err != nil {
			return err
		}
		switch action {
		case docflow.ActionApprove:
			return s.postAssembly(ctx, tx, tid, &doc, idemScope)
		case docflow.ActionUnapprove, docflow.ActionReverse:
			return s.reverseAssembly(ctx, tx, tid, &doc, idemScope)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetAssembly(ctx, id, opts.Scope)
}

func (s *Service) postAssembly(ctx context.Context, tx *gorm.DB, tid int64, doc *Assembly, idemScope string) error {
	var items []AssemblyItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("stock: 查组装明细失败: %w", err)
	}
	if len(items) == 0 {
		return badReq("组装单没有明细，不能审核")
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	var outCost int64
	for i := range items {
		it := &items[i]
		if it.Direction != "out" {
			continue
		}
		meta := moveMeta{
			DocType: doc.DocType, DocID: doc.ID, DocCode: doc.Code, LineID: it.ID,
			OwnerID: doc.OwnerID, DeptID: doc.DeptID, LocationID: doc.LocationID,
			DocDate: doc.DocDate.Time(), IdemKey: lineIdemKey(idemScope, it.ID, "o"),
		}
		mv := move{Key: stockKeyOf(tid, it.GoodsID, doc.WarehouseID, it.BatchID), Mode: modeIssue,
			DeltaMilli: -it.QtyMilli, Method: gm[it.GoodsID].CostMethod, Meta: meta}
		unit, amount, err := applyMove(ctx, tx, mv)
		if err != nil {
			return describeMoveError(err, &StockDoc{Code: doc.Code}, nil)
		}
		outCost += -amount
		it.UnitCostMicro = unit
		it.AmountCent = -amount
		if err := tx.Model(&AssemblyItem{}).Where("id = ?", int64(it.ID)).
			Updates(map[string]any{"unit_cost_micro": unit, "amount_cent": -amount}).Error; err != nil {
			return fmt.Errorf("stock: 回写组装出库成本失败: %w", err)
		}
	}
	var inQty int64
	for _, it := range items {
		if it.Direction == "in" {
			inQty += it.QtyMilli
		}
	}
	if inQty <= 0 || outCost < 0 {
		return badReq("组装单缺少入库行或成本异常，不能审核")
	}
	remaining := outCost
	remainingQty := inQty
	for i := range items {
		it := &items[i]
		if it.Direction != "in" {
			continue
		}
		var unit int64
		if it.QtyMilli == remainingQty {
			unit = divRoundHalfUpBig(new(big.Int).Mul(big.NewInt(remaining), big.NewInt(qtyTimesPrice)), it.QtyMilli)
		} else {
			unit = divRoundHalfUpBig(new(big.Int).Mul(big.NewInt(outCost), big.NewInt(qtyTimesPrice)), inQty)
		}
		meta := moveMeta{
			DocType: doc.DocType, DocID: doc.ID, DocCode: doc.Code, LineID: it.ID,
			OwnerID: doc.OwnerID, DeptID: doc.DeptID, LocationID: doc.LocationID,
			DocDate: doc.DocDate.Time(), IdemKey: lineIdemKey(idemScope, it.ID, "i"),
		}
		mv := move{Key: stockKeyOf(tid, it.GoodsID, doc.WarehouseID, it.BatchID), Mode: modeReceipt,
			DeltaMilli: it.QtyMilli, Method: gm[it.GoodsID].CostMethod, InCostMicro: unit, Meta: meta}
		actualUnit, amount, err := applyMove(ctx, tx, mv)
		if err != nil {
			return describeMoveError(err, &StockDoc{Code: doc.Code}, nil)
		}
		it.UnitCostMicro = actualUnit
		it.AmountCent = amount
		remaining -= amount
		remainingQty -= it.QtyMilli
		if err := tx.Model(&AssemblyItem{}).Where("id = ?", int64(it.ID)).
			Updates(map[string]any{"unit_cost_micro": actualUnit, "amount_cent": amount}).Error; err != nil {
			return fmt.Errorf("stock: 回写组装入库成本失败: %w", err)
		}
	}
	return tx.Model(&Assembly{}).Where("id = ?", int64(doc.ID)).
		Updates(map[string]any{"total_qty_milli": inQty + totalOutQty(items), "total_amount_cent": outCost}).Error
}

func totalOutQty(items []AssemblyItem) int64 {
	var q int64
	for _, it := range items {
		if it.Direction == "out" {
			q += it.QtyMilli
		}
	}
	return q
}

func (s *Service) reverseAssembly(ctx context.Context, tx *gorm.DB, tid int64, doc *Assembly, idemScope string) error {
	var rows []StockLedger
	if err := tx.Where("tenant_id = ? AND doc_id = ? AND doc_type = ?", tid, int64(doc.ID), doc.DocType).
		Order("id ASC").Find(&rows).Error; err != nil {
		return fmt.Errorf("stock: 查组装流水失败: %w", err)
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
			return fmt.Errorf("stock: 组装单 %s 冲回失败: %w", doc.Code, err)
		}
	}
	return nil
}

func (s *Service) DeleteAssemblies(ctx context.Context, ids []idgen.ID, scope *datascope.Scope) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return badReq("请选择要删除的组装单")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("id IN ? AND tenant_id = ?", ids64(ids), tid)
		if cond, args, ok := scope.UserIDCond("owner_id"); ok {
			q = q.Where(cond, args...)
		}
		var rows []Assembly
		if err := q.Find(&rows).Error; err != nil {
			return fmt.Errorf("stock: 查待删组装单失败: %w", err)
		}
		if len(rows) != len(ids) {
			return datascope.Forbidden("组装单", len(ids)-len(rows))
		}
		for _, r := range rows {
			switch r.Status {
			case docflow.StatusDraft, docflow.StatusRejected, docflow.StatusVoided:
			default:
				return conflict("组装单 " + r.Code + " 状态为 " + r.Status + "，不能删除")
			}
			var n int64
			if err := tx.Model(&StockLedger{}).Where("tenant_id = ? AND doc_id = ? AND doc_type = ?", tid, int64(r.ID), r.DocType).Count(&n).Error; err != nil {
				return fmt.Errorf("stock: 查组装流水失败: %w", err)
			}
			if n > 0 {
				return conflict("组装单 " + r.Code + " 已产生流水，请先反审核或红冲")
			}
			if err := tx.Where("doc_id = ?", int64(r.ID)).Delete(&AssemblyItem{}).Error; err != nil {
				return fmt.Errorf("stock: 删组装明细失败: %w", err)
			}
			if err := tx.Where("id = ? AND tenant_id = ?", int64(r.ID), tid).Delete(&Assembly{}).Error; err != nil {
				return fmt.Errorf("stock: 删组装单失败: %w", err)
			}
		}
		return nil
	})
}
