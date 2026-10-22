package stock

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizcost"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

type CostAdjustListQuery struct {
	Keyword   string
	Status    string
	Warehouse idgen.ID
	From      string
	To        string
	Page      int
	PageSize  int
	Scope     *datascope.Scope
}

func (s *Service) ListCostAdjusts(ctx context.Context, q CostAdjustListQuery) ([]CostAdjustView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&CostAdjust{}).Where("biz_cost_adjust.tenant_id = ?", tid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		base = base.Where("(code LIKE ? OR reason LIKE ? OR remark LIKE ?)", likeArg(kw), likeArg(kw), likeArg(kw))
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
		return nil, 0, fmt.Errorf("stock: 统计成本调价单失败: %w", err)
	}
	var rows []CostAdjust
	if err := base.Session(&gorm.Session{}).Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查成本调价单失败: %w", err)
	}
	return s.costAdjustViews(ctx, s.db, rows)
}

func (s *Service) GetCostAdjust(ctx context.Context, id idgen.ID, scope *datascope.Scope) (*CostAdjustView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), tid)
	if cond, args, ok := scope.UserIDCond("owner_id"); ok {
		q = q.Where(cond, args...)
	}
	var row CostAdjust
	if err := q.First(&row).Error; err != nil {
		if isNotFound(err) {
			return nil, errDocGone()
		}
		return nil, fmt.Errorf("stock: 查成本调价单失败: %w", err)
	}
	views, _, err := s.costAdjustViews(ctx, s.db, []CostAdjust{row})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, errDocGone()
	}
	return &views[0], nil
}

func (s *Service) costAdjustViews(ctx context.Context, tx *gorm.DB, rows []CostAdjust) ([]CostAdjustView, int64, error) {
	out := make([]CostAdjustView, 0, len(rows))
	if len(rows) == 0 {
		return out, 0, nil
	}
	docIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		docIDs = append(docIDs, r.ID)
		whIDs = append(whIDs, r.WarehouseID)
	}
	var items []CostAdjustItem
	if err := tx.WithContext(ctx).Where("doc_id IN ?", idList(docIDs)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查成本调价明细失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	batchIDs := make([]idgen.ID, 0, len(items))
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
	batchNos, err := s.loadBatchNos(ctx, tx, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	np, err := s.loadNames(ctx, tx, nil, dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	byDoc := map[idgen.ID][]CostAdjustItemView{}
	for _, it := range items {
		byDoc[it.DocID] = append(byDoc[it.DocID], CostAdjustItemView{
			ID: it.ID, LineNo: it.LineNo, GoodsID: it.GoodsID, GoodsName: names[it.GoodsID].Name,
			BatchID: it.BatchID, BatchNo: batchNos[it.BatchID], QtyMilli: it.QtyMilli,
			OldCostMicro: it.OldCostMicro, NewCostMicro: it.NewCostMicro, AdjustCent: it.AdjustCent, Remark: it.Remark,
		})
	}
	for _, r := range rows {
		v := CostAdjustView{
			ID: r.ID, Code: r.Code, Status: r.Status, OwnerID: r.OwnerID, DeptID: r.DeptID, Period: r.Period,
			WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID], Reason: r.Reason,
			TotalAdjustCent: r.TotalAdjustCent, Remark: r.Remark, Items: byDoc[r.ID],
			AllowedActions: actionNames(r.Status), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		if !r.DocDate.IsZero() {
			d := r.DocDate
			v.DocDate = &d
		}
		if v.Items == nil {
			v.Items = []CostAdjustItemView{}
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

// SaveCostAdjust 保存成本调价单。保存时对当前台账做快照，审核时按快照的新单价重估。
func (s *Service) SaveCostAdjust(ctx context.Context, id idgen.ID, f CostAdjustForm, scope *datascope.Scope) (*CostAdjustView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	if f.DocDate.IsZero() {
		return nil, badReq("单据日期不能为空")
	}
	if f.WarehouseID == 0 {
		return nil, badReq("仓库不能为空")
	}
	if len(f.Items) == 0 {
		return nil, badReq("调价明细不能为空")
	}
	seen := map[[2]int64]bool{}
	for _, it := range f.Items {
		if it.GoodsID == 0 {
			return nil, badReq("明细必须选择商品")
		}
		if it.NewCostMicro < 0 {
			return nil, badReq("新成本不能为负")
		}
		k := [2]int64{int64(it.GoodsID), int64(it.BatchID)}
		if seen[k] {
			return nil, badReq("同一商品同一批次只能有一行调价")
		}
		seen[k] = true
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
		var cur CostAdjust
		if id != 0 {
			q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
			if cond, args, ok := scope.UserIDCond("owner_id"); ok {
				q = q.Where(cond, args...)
			}
			if err := q.First(&cur).Error; err != nil {
				if isNotFound(err) {
					return errDocGone()
				}
				return fmt.Errorf("stock: 查成本调价单失败: %w", err)
			}
			if cur.Status != docflow.StatusDraft && cur.Status != docflow.StatusRejected {
				return conflict("只有草稿或已驳回的成本调价单可以修改")
			}
		} else {
			code, err := s.seq.NextInTx(tx, ctx, tid, "cost_adjust", f.DocDate.Time())
			if err != nil {
				return err
			}
			cur = CostAdjust{Code: code, Status: docflow.StatusDraft}
		}
		cur.TenantID = idgen.ID(tid)
		cur.DocDate = f.DocDate
		cur.WarehouseID = f.WarehouseID
		cur.Reason = strings.TrimSpace(f.Reason)
		cur.Period = periodKeyOf(f.DocDate.Time())
		cur.OwnerID = owner
		cur.DeptID = dept
		cur.Remark = strings.TrimSpace(f.Remark)
		if id == 0 {
			if err := tx.Create(&cur).Error; err != nil {
				return fmt.Errorf("stock: 新建成本调价单失败: %w", err)
			}
		} else if err := tx.Save(&cur).Error; err != nil {
			return fmt.Errorf("stock: 保存成本调价单失败: %w", err)
		}
		savedID = cur.ID
		if err := tx.Where("doc_id = ?", int64(cur.ID)).Delete(&CostAdjustItem{}).Error; err != nil {
			return fmt.Errorf("stock: 清理成本调价明细失败: %w", err)
		}
		var total int64
		for i, it := range f.Items {
			st, err := bizcost.Load(ctx, tx, bizcost.Key{TenantID: tid, GoodsID: it.GoodsID, WarehouseID: f.WarehouseID, BatchID: it.BatchID})
			if err != nil {
				return err
			}
			if st.QtyMilli <= 0 {
				return badReq("商品 " + it.GoodsID.String() + " 在该仓库没有库存，不能调成本")
			}
			if it.BatchID != 0 {
				if _, err := checkBatchExists(ctx, tx, tid, it.BatchID, it.GoodsID); err != nil {
					return err
				}
			}
			adjust := mulDivQtyCost(st.QtyMilli, it.NewCostMicro) - mulDivQtyCost(st.QtyMilli, st.UnitCostMicro)
			row := CostAdjustItem{
				DocID: cur.ID, LineNo: i + 1, GoodsID: it.GoodsID, BatchID: it.BatchID,
				QtyMilli: st.QtyMilli, OldCostMicro: st.UnitCostMicro, NewCostMicro: it.NewCostMicro,
				AdjustCent: adjust, Remark: strings.TrimSpace(it.Remark),
			}
			row.TenantID = idgen.ID(tid)
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("stock: 写成本调价明细失败: %w", err)
			}
			total += adjust
		}
		return tx.Model(&CostAdjust{}).Where("id = ?", int64(cur.ID)).
			UpdateColumn("total_adjust_cent", total).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetCostAdjust(ctx, savedID, scope)
}

func (s *Service) DoCostAdjustAction(ctx context.Context, id idgen.ID, action docflow.Action, opts AuditOptions) (*CostAdjustView, error) {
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
		var doc CostAdjust
		if err := q.First(&doc).Error; err != nil {
			if isNotFound(err) {
				return errDocGone()
			}
			return fmt.Errorf("stock: 查成本调价单失败: %w", err)
		}
		if idemScope != "" {
			used, err := hasIdemKey(ctx, tx, tid, idemScope+":")
			if err != nil {
				return err
			}
			if used {
				return conflict("该请求已处理（幂等键命中），未重复调价")
			}
		}
		if _, err := docflow.ApplyInTx(tx, ctx, s.guard, &CostAdjust{}, int64(id), doc.Status, action,
			docflow.Options{TenantID: tid, DocDate: doc.DocDate.Time()}); err != nil {
			return err
		}
		switch action {
		case docflow.ActionApprove:
			return s.postCostAdjust(ctx, tx, tid, &doc, idemScope)
		case docflow.ActionUnapprove, docflow.ActionReverse:
			return s.reverseCostAdjust(ctx, tx, tid, &doc, idemScope)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetCostAdjust(ctx, id, opts.Scope)
}

func (s *Service) postCostAdjust(ctx context.Context, tx *gorm.DB, tid int64, doc *CostAdjust, idemScope string) error {
	var items []CostAdjustItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("stock: 查成本调价明细失败: %w", err)
	}
	if len(items) == 0 {
		return badReq("成本调价单没有明细，不能审核")
	}
	var total int64
	for _, it := range items {
		before, err := bizcost.Load(ctx, tx, bizcost.Key{TenantID: tid, GoodsID: it.GoodsID, WarehouseID: doc.WarehouseID, BatchID: it.BatchID})
		if err != nil {
			return err
		}
		meta := bizcost.Meta{
			DocType: "cost_adjust", DocID: doc.ID, DocCode: doc.Code, LineID: it.ID,
			OwnerID: doc.OwnerID, DeptID: doc.DeptID,
			IdemKey: lineIdemKey(idemScope, it.ID, ""),
		}
		st, delta, err := bizcost.SetCost(ctx, tx, bizcost.Key{TenantID: tid, GoodsID: it.GoodsID, WarehouseID: doc.WarehouseID, BatchID: it.BatchID}, it.NewCostMicro, meta)
		if err != nil {
			return err
		}
		if err := tx.Model(&CostAdjustItem{}).Where("id = ?", int64(it.ID)).
			Updates(map[string]any{"qty_milli": st.QtyMilli, "old_cost_micro": before.UnitCostMicro, "adjust_cent": delta}).Error; err != nil {
			return fmt.Errorf("stock: 回写成本调价明细失败: %w", err)
		}
		total += delta
	}
	return tx.Model(&CostAdjust{}).Where("id = ?", int64(doc.ID)).UpdateColumn("total_adjust_cent", total).Error
}

func (s *Service) reverseCostAdjust(ctx context.Context, tx *gorm.DB, tid int64, doc *CostAdjust, idemScope string) error {
	var items []CostAdjustItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("stock: 查成本调价明细失败: %w", err)
	}
	for _, it := range items {
		var key *string
		if idemScope != "" {
			v := idemScope + ":r" + it.ID.String()
			key = &v
		}
		meta := bizcost.Meta{
			DocType: "cost_adjust", DocID: doc.ID, DocCode: doc.Code, LineID: it.ID,
			OwnerID: doc.OwnerID, DeptID: doc.DeptID, IdemKey: key,
		}
		if _, _, err := bizcost.SetCost(ctx, tx, bizcost.Key{TenantID: tid, GoodsID: it.GoodsID, WarehouseID: doc.WarehouseID, BatchID: it.BatchID}, it.OldCostMicro, meta); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) DeleteCostAdjusts(ctx context.Context, ids []idgen.ID, scope *datascope.Scope) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return badReq("请选择要删除的成本调价单")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("id IN ? AND tenant_id = ?", ids64(ids), tid)
		if cond, args, ok := scope.UserIDCond("owner_id"); ok {
			q = q.Where(cond, args...)
		}
		var rows []CostAdjust
		if err := q.Find(&rows).Error; err != nil {
			return fmt.Errorf("stock: 查待删成本调价单失败: %w", err)
		}
		if len(rows) != len(ids) {
			return datascope.Forbidden("成本调价单", len(ids)-len(rows))
		}
		for _, r := range rows {
			switch r.Status {
			case docflow.StatusDraft, docflow.StatusRejected, docflow.StatusVoided:
			default:
				return conflict("成本调价单 " + r.Code + " 状态为 " + r.Status + "，不能删除")
			}
			var n int64
			if err := tx.Model(&StockLedger{}).Where("tenant_id = ? AND doc_id = ? AND doc_type = ?", tid, int64(r.ID), "cost_adjust").Count(&n).Error; err != nil {
				return fmt.Errorf("stock: 查调价流水失败: %w", err)
			}
			if n > 0 {
				return conflict("成本调价单 " + r.Code + " 已产生流水，请先反审核或红冲")
			}
			if err := tx.Where("doc_id = ?", int64(r.ID)).Delete(&CostAdjustItem{}).Error; err != nil {
				return fmt.Errorf("stock: 删成本调价明细失败: %w", err)
			}
			if err := tx.Where("id = ? AND tenant_id = ?", int64(r.ID), tid).Delete(&CostAdjust{}).Error; err != nil {
				return fmt.Errorf("stock: 删成本调价单失败: %w", err)
			}
		}
		return nil
	})
}
