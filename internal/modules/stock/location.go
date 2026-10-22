package stock

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/pkg/idgen"
)

// checkItemLocations 校验明细上的库位：必须属于对应仓库，且只有调拨单能填目标库位。
// 库位是可选字段，0 表示不指定（历史单据与不按库位管理的仓库都走这条）。
func (s *Service) checkItemLocations(ctx context.Context, tx *gorm.DB, tid int64, docType string, warehouseID, targetWarehouseID idgen.ID, items []StockDocItem) error {
	ids := make([]idgen.ID, 0, len(items)*2)
	for _, it := range items {
		if it.LocationID != 0 {
			ids = append(ids, it.LocationID)
		}
		if it.TargetLocationID != 0 {
			ids = append(ids, it.TargetLocationID)
		}
	}
	ids = dedup(ids)
	loc := map[idgen.ID]idgen.ID{}
	if len(ids) > 0 {
		var rows []struct {
			ID          idgen.ID `gorm:"column:id"`
			WarehouseID idgen.ID `gorm:"column:warehouse_id"`
		}
		err := tx.WithContext(ctx).Raw("SELECT id, warehouse_id FROM biz_warehouse_location "+
			"WHERE tenant_id = ? AND id IN ? AND deleted_at IS NULL", tid, idList(ids)).Scan(&rows).Error
		if err != nil {
			return fmt.Errorf("stock: 查库位失败: %w", err)
		}
		for _, r := range rows {
			loc[r.ID] = r.WarehouseID
		}
	}
	isTransfer := specOf(docType).Transfer
	for _, it := range items {
		if it.LocationID != 0 {
			wh, ok := loc[it.LocationID]
			if !ok {
				return badReq("库位不存在或已删除：" + it.LocationID.String())
			}
			if wh != warehouseID {
				return badReq("库位 " + it.LocationID.String() + " 不属于本单仓库")
			}
		}
		if it.TargetLocationID != 0 {
			if !isTransfer || targetWarehouseID == 0 {
				return badReq("只有调拨单可以填目标库位")
			}
			wh, ok := loc[it.TargetLocationID]
			if !ok {
				return badReq("目标库位不存在或已删除：" + it.TargetLocationID.String())
			}
			if wh != targetWarehouseID {
				return badReq("目标库位 " + it.TargetLocationID.String() + " 不属于目标仓库")
			}
		}
	}
	return nil
}

// checkOneLocation 供盘点、组装等单仓库场景复用。
func (s *Service) checkOneLocation(ctx context.Context, tx *gorm.DB, tid int64, warehouseID, locationID idgen.ID) error {
	if locationID == 0 {
		return nil
	}
	return s.checkItemLocations(ctx, tx, tid, "", warehouseID, 0, []StockDocItem{{LocationID: locationID}})
}

// loadLocationNames 批量取库位名。库位主数据属 warehouse 模块，这里只读表。
func (s *Service) loadLocationNames(ctx context.Context, tx *gorm.DB, tid int64, ids []idgen.ID) (map[idgen.ID]string, error) {
	out := map[idgen.ID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   idgen.ID `gorm:"column:id"`
		Name string   `gorm:"column:name"`
	}
	err := tx.WithContext(ctx).Raw("SELECT id, name FROM biz_warehouse_location WHERE tenant_id = ? AND id IN ?",
		tid, idList(ids)).Scan(&rows).Error
	if err != nil {
		return out, fmt.Errorf("stock: 查库位名失败: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, nil
}

// LocationBalanceQuery 是按库位结存的查询条件。
type LocationBalanceQuery struct {
	Keyword   string
	GoodsID   idgen.ID
	Warehouse idgen.ID
	Location  idgen.ID
	BatchID   idgen.ID
	OnlyQty   bool
	Page      int
	PageSize  int
}

// ListLocationBalances 由流水聚合出「某库位现存多少」。
//
// 为什么不在 biz_stock 上加库位列：库存 CAS 的唯一键是四列
// (tenant, warehouse, goods, batch)，加库位就要改唯一键与全部扣减语句；
// 而库位数量本来就是流水的可加和属性（调拨两笔、盘点差异一笔），
// 由 Σ流水 聚合既准确又不会与台账分叉。
func (s *Service) ListLocationBalances(ctx context.Context, q LocationBalanceQuery) ([]LocationBalanceView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	where := []string{"l.tenant_id = ?", "l.location_id <> 0"}
	args := []any{tid}
	if q.GoodsID != 0 {
		where = append(where, "l.goods_id = ?")
		args = append(args, int64(q.GoodsID))
	}
	if q.Warehouse != 0 {
		where = append(where, "l.warehouse_id = ?")
		args = append(args, int64(q.Warehouse))
	}
	if q.Location != 0 {
		where = append(where, "l.location_id = ?")
		args = append(args, int64(q.Location))
	}
	if q.BatchID != 0 {
		where = append(where, "l.batch_id = ?")
		args = append(args, int64(q.BatchID))
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		var ids []idgen.ID
		if err := s.db.WithContext(ctx).Model(&goodsRow{}).Select("id").
			Where("name LIKE ? OR code LIKE ?", likeArg(kw), likeArg(kw)).Limit(500).Scan(&ids).Error; err != nil {
			return nil, 0, fmt.Errorf("stock: 按关键字查商品失败: %w", err)
		}
		if len(ids) == 0 {
			return []LocationBalanceView{}, 0, nil
		}
		where = append(where, "l.goods_id IN ?")
		args = append(args, idList(ids))
	}
	cond := strings.Join(where, " AND ")
	sub := "SELECT l.goods_id, l.warehouse_id, l.location_id, l.batch_id, " +
		"SUM(l.qty_milli) AS qty_milli, SUM(l.amount_cent) AS amount_cent " +
		"FROM biz_stock_ledger l WHERE " + cond + " GROUP BY l.goods_id, l.warehouse_id, l.location_id, l.batch_id"
	if q.OnlyQty {
		sub += " HAVING SUM(l.qty_milli) <> 0"
	}
	var total int64
	if err := s.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM ("+sub+") t", args...).Scan(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计库位结存失败: %w", err)
	}
	var rows []struct {
		GoodsID     idgen.ID `gorm:"column:goods_id"`
		WarehouseID idgen.ID `gorm:"column:warehouse_id"`
		LocationID  idgen.ID `gorm:"column:location_id"`
		BatchID     idgen.ID `gorm:"column:batch_id"`
		QtyMilli    int64    `gorm:"column:qty_milli"`
		AmountCent  int64    `gorm:"column:amount_cent"`
	}
	err = s.db.WithContext(ctx).Raw("SELECT * FROM ("+sub+") t ORDER BY goods_id ASC, warehouse_id ASC, location_id ASC, batch_id ASC "+
		"LIMIT ? OFFSET ?", append(args, q.PageSize, (q.Page-1)*q.PageSize)...).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查库位结存失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows))
	locIDs := make([]idgen.ID, 0, len(rows))
	batchIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
		whIDs = append(whIDs, r.WarehouseID)
		locIDs = append(locIDs, r.LocationID)
		if r.BatchID != 0 {
			batchIDs = append(batchIDs, r.BatchID)
		}
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	ln, err := s.loadLocationNames(ctx, s.db, tid, dedup(locIDs))
	if err != nil {
		return nil, 0, err
	}
	bno, err := s.loadBatchNos(ctx, s.db, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	out := make([]LocationBalanceView, 0, len(rows))
	for _, r := range rows {
		out = append(out, LocationBalanceView{
			GoodsID: r.GoodsID, GoodsName: np.goods[r.GoodsID],
			WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID],
			LocationID: r.LocationID, LocationName: ln[r.LocationID],
			BatchID: r.BatchID, BatchNo: bno[r.BatchID],
			QtyMilli: r.QtyMilli, AmountCent: r.AmountCent,
		})
	}
	return out, total, nil
}

// stocktakeCandidates 返回某仓库可盘点的库存行（分量盘点用）。
func (s *Service) stocktakeCandidates(ctx context.Context, warehouseID idgen.ID, scopeType string, categoryID idgen.ID, keyword string, includeZero bool, limit int) ([]StocktakeCandidateView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	if warehouseID == 0 {
		return nil, badReq("请选择盘点仓库")
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	where := []string{"s.tenant_id = ?", "s.warehouse_id = ?", "g.deleted_at IS NULL"}
	args := []any{tid, int64(warehouseID)}
	if !includeZero {
		where = append(where, "s.qty_milli <> 0")
	}
	switch strings.TrimSpace(scopeType) {
	case "", "all":
	case "category":
		if categoryID == 0 {
			return nil, badReq("按分类盘点必须选择分类")
		}
		where = append(where, "g.category_id = ?")
		args = append(args, int64(categoryID))
	case "goods":
		if kw := strings.TrimSpace(keyword); kw != "" {
			where = append(where, "(g.code LIKE ? OR g.name LIKE ? OR g.spec LIKE ?)")
			args = append(args, likeArg(kw), likeArg(kw), likeArg(kw))
		}
	default:
		return nil, badReq("未知的盘点范围：" + scopeType)
	}
	sql := "SELECT s.goods_id, g.code AS goods_code, g.name AS goods_name, g.spec, " +
		"s.batch_id, COALESCE(b.batch_no,'') AS batch_no, s.qty_milli, s.avg_unit_cost_micro " +
		"FROM biz_stock s JOIN biz_goods g ON g.id = s.goods_id " +
		"LEFT JOIN biz_batch b ON b.id = s.batch_id WHERE " + strings.Join(where, " AND ") +
		" ORDER BY g.code ASC, b.batch_no ASC LIMIT ?"
	args = append(args, limit)
	var rows []StocktakeCandidateView
	if err := s.db.WithContext(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("stock: 查盘点候选失败: %w", err)
	}
	return rows, nil
}
