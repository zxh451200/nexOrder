package stock

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// receiveTransfer 是调拨单的「收货」：把该单所有在途行按审核时锁定的单价入目标仓，
// 行置 received。状态已由 DoDocAction 在同一事务里从 approved 推到 done，
// 并发收货只有一笔能命中状态 CAS，另一笔整笔回滚。
func (s *Service) receiveTransfer(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, idemScope string) error {
	var rows []StockTransit
	if err := tx.Where("tenant_id = ? AND doc_id = ? AND status = ?", tid, int64(doc.ID), transitInTransit).
		Order("id ASC").Find(&rows).Error; err != nil {
		return fmt.Errorf("stock: 查在途失败: %w", err)
	}
	if len(rows) == 0 {
		return response.Conflict("error.conflict").WithMsg("没有待收货的在途货物（可能已收货或已取消）")
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, r := range rows {
		var it StockDocItem
		if err := tx.Where("id = ? AND doc_id = ?", int64(r.LineID), int64(doc.ID)).First(&it).Error; err != nil {
			return fmt.Errorf("stock: 查调拨明细失败: %w", err)
		}
		meta := s.metaOf(doc, &it, idemScope, "t")
		meta.LocationID = it.TargetLocationID // 目标仓收货落目标库位
		mv := move{
			Key:         stockKeyOf(tid, r.GoodsID, r.ToWarehouseID, r.BatchID),
			Mode:        modeForDelta(r.QtyMilli),
			DeltaMilli:  r.QtyMilli,
			Method:      gm[r.GoodsID].CostMethod,
			InCostMicro: r.UnitCostMicro, RevCostMicro: r.UnitCostMicro,
			Meta: meta,
		}
		unit, amount, err := applyMove(ctx, tx, mv)
		if err != nil {
			return describeMoveError(err, doc, &it)
		}
		if err := tx.Model(&StockTransit{}).Where("id = ? AND status = ?", int64(r.ID), transitInTransit).
			Updates(map[string]any{
				"status": transitReceived, "received_at": now,
				"unit_cost_micro": unit, "amount_cent": amount,
			}).Error; err != nil {
			return fmt.Errorf("stock: 更新在途状态失败: %w", err)
		}
	}
	return nil
}
