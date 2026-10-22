package stock

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/pkg/idgen"
)

// BalanceQuery 是现存量查询条件。
type BalanceQuery struct {
	Keyword     string
	GoodsID     idgen.ID
	Warehouse   idgen.ID
	BatchID     idgen.ID
	OnlyWithQty bool
	Owner       idgen.ID
	Page        int
	PageSize    int
}

// ListBalances 查库存台账（现存量）。名称一次批量带出，不做 N+1。
func (s *Service) ListBalances(ctx context.Context, q BalanceQuery) ([]BalanceView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&Stock{}).Where("biz_stock.tenant_id = ?", tid)
	if q.GoodsID != 0 {
		base = base.Where("goods_id = ?", int64(q.GoodsID))
	}
	if q.Warehouse != 0 {
		base = base.Where("warehouse_id = ?", int64(q.Warehouse))
	}
	if q.BatchID != 0 {
		base = base.Where("batch_id = ?", int64(q.BatchID))
	}
	if q.OnlyWithQty {
		base = base.Where("qty_milli <> 0")
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		// 关键字支持按商品名/编码搜：先捞商品 id 再落到台账，避免把 LIKE 拼进跨库 JOIN。
		var ids []idgen.ID
		if err := s.db.WithContext(ctx).Model(&goodsRow{}).Select("id").
			Where("name LIKE ? OR code LIKE ?", likeArg(kw), likeArg(kw)).Limit(500).Scan(&ids).Error; err != nil {
			return nil, 0, fmt.Errorf("stock: 按关键字查商品失败: %w", err)
		}
		if len(ids) == 0 {
			return []BalanceView{}, 0, nil
		}
		base = base.Where("goods_id IN ?", idList(ids))
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计库存失败: %w", err)
	}
	var rows []Stock
	err = base.Session(&gorm.Session{}).Order("goods_id ASC, warehouse_id ASC, batch_id ASC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查库存失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows))
	batchIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
		whIDs = append(whIDs, r.WarehouseID)
		if r.BatchID != 0 {
			batchIDs = append(batchIDs, r.BatchID)
		}
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	bno, err := s.loadBatchNos(ctx, s.db, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	out := make([]BalanceView, 0, len(rows))
	for _, r := range rows {
		out = append(out, BalanceView{
			ID: r.ID, GoodsID: r.GoodsID, GoodsName: np.goods[r.GoodsID],
			WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID],
			BatchID: r.BatchID, BatchNo: bno[r.BatchID],
			QtyMilli: r.QtyMilli, AvgCostMicro: r.AvgUnitCostMicro,
			AmountCent: mulDivQtyCost(r.QtyMilli, r.AvgUnitCostMicro),
			UpdatedAt:  r.UpdatedAt,
		})
	}
	return out, total, nil
}

// LedgerQuery 是流水查询条件。From/To 是 YYYY-MM-DD。
type LedgerQuery struct {
	DocType   string
	GoodsID   idgen.ID
	Warehouse idgen.ID
	BatchID   idgen.ID
	Location  idgen.ID
	DocID     idgen.ID
	From      string
	To        string
	Page      int
	PageSize  int
}

// ListLedger 查库存流水。台账与流水的一致性由 LedgerVsStockBalance 提供自检入口。
func (s *Service) ListLedger(ctx context.Context, q LedgerQuery) ([]LedgerView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&StockLedger{}).Where("biz_stock_ledger.tenant_id = ?", tid)
	if q.DocType != "" {
		base = base.Where("doc_type = ?", q.DocType)
	}
	if q.GoodsID != 0 {
		base = base.Where("goods_id = ?", int64(q.GoodsID))
	}
	if q.Warehouse != 0 {
		base = base.Where("warehouse_id = ?", int64(q.Warehouse))
	}
	if q.BatchID != 0 {
		base = base.Where("batch_id = ?", int64(q.BatchID))
	}
	if q.Location != 0 {
		base = base.Where("location_id = ?", int64(q.Location))
	}
	if q.DocID != 0 {
		base = base.Where("doc_id = ?", int64(q.DocID))
	}
	if q.From != "" {
		base = base.Where("created_at >= ?", q.From+" 00:00:00")
	}
	if q.To != "" {
		base = base.Where("created_at <= ?", q.To+" 23:59:59")
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计流水失败: %w", err)
	}
	var rows []StockLedger
	err = base.Session(&gorm.Session{}).Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查流水失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows))
	batchIDs := make([]idgen.ID, 0, len(rows))
	locationIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
		whIDs = append(whIDs, r.WarehouseID)
		if r.BatchID != 0 {
			batchIDs = append(batchIDs, r.BatchID)
		}
		if r.LocationID != 0 {
			locationIDs = append(locationIDs, r.LocationID)
		}
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	bno, err := s.loadBatchNos(ctx, s.db, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	locationNames := map[idgen.ID]string{}
	if len(locationIDs) > 0 {
		locationNames, err = s.loadLocationNames(ctx, s.db, tid, dedup(locationIDs))
		if err != nil {
			return nil, 0, err
		}
	}
	out := make([]LedgerView, 0, len(rows))
	for _, r := range rows {
		key := ""
		if r.IdemKey != nil {
			key = *r.IdemKey
		}
		out = append(out, LedgerView{
			ID: r.ID, DocType: r.DocType, DocID: r.DocID, DocCode: r.DocCode, LineID: r.LineID,
			GoodsID: r.GoodsID, GoodsName: np.goods[r.GoodsID],
			WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID],
			BatchID: r.BatchID, BatchNo: bno[r.BatchID],
			LocationID: r.LocationID, LocationName: locationNames[r.LocationID],
			QtyMilli: r.QtyMilli, BeforeMilli: r.BeforeMilli, AfterMilli: r.AfterMilli,
			UnitCostMicro: r.UnitCostMicro, AmountCent: r.AmountCent,
			OriginDocType: r.OriginDocType, OriginDocID: r.OriginDocID,
			IdemKey: key, CreatedAt: r.CreatedAt,
		})
	}
	return out, total, nil
}

// BalanceDiff 是一条「流水合计 vs 台账」的偏差记录，自检与运维排障用。
type BalanceDiff struct {
	GoodsID     idgen.ID `json:"goodsId"`
	WarehouseID idgen.ID `json:"warehouseId"`
	BatchID     idgen.ID `json:"batchId"`
	LedgerSum   int64    `json:"ledgerSum"`
	StockQty    int64    `json:"stockQty"`
	Diff        int64    `json:"diff"`
}

// CheckLedgerBalance 核对不变式 Σ流水 == 台账。
//
// 这条查询就是「记账没漏、没重、没多」的最终判据：内核每一次改台账数量都必须在同一事务里
// 落一条流水，所以按库存键分组求和必须与 biz_stock.qty_milli 逐条相等。
// 返回空切片即全库一致；任何一条偏差都要当作事故排查，不是警告。
func (s *Service) CheckLedgerBalance(ctx context.Context) ([]BalanceDiff, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	var out []BalanceDiff
	err = s.db.WithContext(ctx).Raw(`
		SELECT s.goods_id, s.warehouse_id, s.batch_id,
		       COALESCE(l.qty_sum, 0) AS ledger_sum, s.qty_milli AS stock_qty,
		       s.qty_milli - COALESCE(l.qty_sum, 0) AS diff
		FROM biz_stock s
		LEFT JOIN (
		  SELECT tenant_id, goods_id, warehouse_id, batch_id, SUM(qty_milli) AS qty_sum
		  FROM biz_stock_ledger GROUP BY tenant_id, goods_id, warehouse_id, batch_id
		) l ON l.tenant_id = s.tenant_id AND l.goods_id = s.goods_id
		     AND l.warehouse_id = s.warehouse_id AND l.batch_id = s.batch_id
		WHERE s.tenant_id = ? AND s.qty_milli <> COALESCE(l.qty_sum, 0)`, tid).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("stock: 核对流水与台账失败: %w", err)
	}
	return out, nil
}

// stockUnitCost 取一个库存键当前的成本单价，供盘点差异计价。
//
// FIFO / 个别计价用剩余成本层的加权平均（那才是这批货的实际成本），
// 移动加权与全月平均读台账上的 avg_unit_cost_micro。
func stockUnitCost(ctx context.Context, tx *gorm.DB, k stockKey, method string) (int64, error) {
	if useLayers(method) {
		var agg struct {
			Qty   int64
			Numer int64
		}
		col, args := k.whereArgs()
		err := tx.WithContext(ctx).Raw("SELECT COALESCE(SUM(qty_left_milli),0) AS qty, COALESCE(SUM(qty_left_milli*unit_cost_micro),0) AS numer "+
			"FROM biz_stock_cost_layer WHERE "+col+" AND qty_left_milli > 0", args...).Scan(&agg).Error
		if err != nil {
			return 0, fmt.Errorf("stock: 汇总成本层失败: %w", err)
		}
		if agg.Qty > 0 {
			return divRoundHalfUp(agg.Numer, agg.Qty), nil
		}
	}
	var row stockRow
	err := tx.WithContext(ctx).Raw("SELECT id, qty_milli, avg_unit_cost_micro AS avg_cost FROM biz_stock "+
		"WHERE tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ?",
		k.tenantID, int64(k.warehouseID), int64(k.goodsID), int64(k.batchID)).Scan(&row).Error
	if err != nil {
		return 0, fmt.Errorf("stock: 查台账单价失败: %w", err)
	}
	return row.AvgCost, nil
}
