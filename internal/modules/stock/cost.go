package stock

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// 计价方法取值见字典 biz_cost_method：moving_avg / month_avg / fifo / manual。
// 不做 LIFO（已不被会计准则采纳，合规风险项）。
const (
	costMovingAvg = "moving_avg"
	costMonthAvg  = "month_avg"
	costFIFO      = "fifo"
	costManual    = "manual"
)

// stockKey 是一条台账行的定位坐标，也是成本层的分组键。
type stockKey struct {
	tenantID    int64
	goodsID     idgen.ID
	warehouseID idgen.ID
	batchID     idgen.ID
}

func (k stockKey) whereArgs() (string, []any) {
	return "tenant_id = ? AND goods_id = ? AND warehouse_id = ? AND batch_id = ?",
		[]any{k.tenantID, int64(k.goodsID), int64(k.warehouseID), int64(k.batchID)}
}

// useLayers 报告该计价方法是否需要成本层（FIFO 与个别计价按层消耗）。
func useLayers(method string) bool { return method == costFIFO || method == costManual }

// validCostMethod 认字典里的四个取值；字典外的值一律拒绝，不猜。
func validCostMethod(method string) bool {
	switch method {
	case costMovingAvg, costMonthAvg, costFIFO, costManual:
		return true
	}
	return false
}

// nextLayerSeq 取该库存键的下一个层序号。
//
// 并发安全不靠这里：调用方在同一个事务里已经用 CAS 更新过 biz_stock 那一行，
// 拿着它的行锁直到提交，同一库存键的其它记账都会先卡在那把锁上，所以 MAX(seq) 读到的是自己的前驱。
func nextLayerSeq(ctx context.Context, tx *gorm.DB, k stockKey) (int64, error) {
	var seq int64
	col, args := k.whereArgs()
	err := tx.WithContext(ctx).Raw("SELECT COALESCE(MAX(seq), 0) FROM biz_stock_cost_layer WHERE "+col, args...).Scan(&seq).Error
	if err != nil {
		return 0, fmt.Errorf("stock: 取成本层序号失败: %w", err)
	}
	return seq + 1, nil
}

// createLayer 建一条成本层。qty<=0 或成本单价为负都属调用方错误，直接拒绝。
func createLayer(ctx context.Context, tx *gorm.DB, k stockKey, qtyMilli, unitCostMicro int64, srcDocType string, srcDocID idgen.ID) error {
	if qtyMilli <= 0 {
		return badReq("成本层数量必须大于 0")
	}
	if unitCostMicro < 0 {
		return badReq("成本单价不能为负")
	}
	seq, err := nextLayerSeq(ctx, tx, k)
	if err != nil {
		return err
	}
	row := CostLayer{
		GoodsID: k.goodsID, WarehouseID: k.warehouseID, BatchID: k.batchID,
		QtyInMilli: qtyMilli, QtyLeftMilli: qtyMilli, UnitCostMicro: unitCostMicro,
		SrcDocType: srcDocType, SrcDocID: srcDocID, Seq: seq,
	}
	row.TenantID = idgen.ID(k.tenantID)
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("stock: 建成本层失败: %w", err)
	}
	return nil
}

// consumeLayers 按 seq 顺序消耗成本层，返回 Σ(qty*cost) 的分子（milli*micro）与消耗量。
//
// 每条扣减都是单语句 CAS（WHERE qty_left_milli >= ?），扣不到就回滚整笔：
// 层是台账的从属数据，出现负余额就等于成本永远算不对。
// 不足量时把已消耗的部分连同 errInsufficientLayers 一起返回：整笔事务会回滚，
// 所以半消耗不会留在库里，调用方只需据错误决定给不给用户换个提示。
type layerConsume struct {
	numer    *big.Int // Σ(qty_milli * unit_cost_micro)
	consumed int64    // 实际消耗到的 milli
	want     int64
}

var errInsufficientLayers = errors.New("stock: 成本层余额不足")

func consumeLayers(ctx context.Context, tx *gorm.DB, k stockKey, want int64) (*layerConsume, error) {
	if want <= 0 {
		return nil, badReq("消耗数量必须大于 0")
	}
	col, args := k.whereArgs()
	// 层按 seq 升序消耗（FIFO）。SQL 里的列名与排序都来自本包常量，不接受请求传入。
	var layers []CostLayer
	err := tx.WithContext(ctx).Raw("SELECT id, qty_left_milli, unit_cost_micro FROM biz_stock_cost_layer WHERE "+col+" AND qty_left_milli > 0 ORDER BY seq ASC", args...).
		Scan(&layers).Error
	if err != nil {
		return nil, fmt.Errorf("stock: 查成本层失败: %w", err)
	}
	out := &layerConsume{numer: new(big.Int), want: want}
	remaining := want
	for _, l := range layers {
		if remaining <= 0 {
			break
		}
		take := l.QtyLeftMilli
		if take > remaining {
			take = remaining
		}
		res := tx.WithContext(ctx).Exec("UPDATE biz_stock_cost_layer SET qty_left_milli = qty_left_milli - ?, updated_at = CURRENT_TIMESTAMP "+
			"WHERE tenant_id = ? AND id = ? AND qty_left_milli >= ?", take, k.tenantID, int64(l.ID), take)
		if res.Error != nil {
			return nil, fmt.Errorf("stock: 消耗成本层失败: %w", res.Error)
		}
		if res.RowsAffected != 1 {
			return nil, errInsufficientLayers
		}
		out.numer.Add(out.numer, new(big.Int).Mul(big.NewInt(take), big.NewInt(l.UnitCostMicro)))
		out.consumed += take
		remaining -= take
	}
	if remaining > 0 {
		return out, errInsufficientLayers
	}
	return out, nil
}

// restoreLayers 把出库退回的库存放回成本层。
//
// 原方案「回到它当初消耗的那条层」在表结构里做不到：流水没有成本层外键，
// 而出库可能吃掉好几条层。这里按退回单价新建一条层（seq 最大），
// 语义是「这批货重新入库、按原成本计价」——FIFO 的次序因此变成后进先出，
// 是已知的取舍，红冲后数量与金额总量仍严格平衡。
func restoreLayers(ctx context.Context, tx *gorm.DB, k stockKey, qtyMilli, unitCostMicro int64, srcDocType string, srcDocID idgen.ID) error {
	return createLayer(ctx, tx, k, qtyMilli, unitCostMicro, srcDocType, srcDocID)
}

// unpostReceiptLayers 反冲一张入库单的成本层：先把该单建的层整条退回（还能冲掉未消耗的部分），
// 剩下的缺口再按 FIFO 顺序消耗别的层。
func unpostReceiptLayers(ctx context.Context, tx *gorm.DB, k stockKey, qtyMilli int64, srcDocType string, srcDocID idgen.ID) (*big.Int, int64, error) {
	if qtyMilli <= 0 {
		return nil, 0, badReq("反冲数量必须大于 0")
	}
	numer := new(big.Int)
	handled := int64(0)
	var own []CostLayer
	err := tx.WithContext(ctx).Raw("SELECT id, qty_left_milli, unit_cost_micro FROM biz_stock_cost_layer "+
		"WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ? AND batch_id = ? AND src_doc_type = ? AND src_doc_id = ? AND qty_left_milli > 0 ORDER BY seq ASC",
		k.tenantID, int64(k.goodsID), int64(k.warehouseID), int64(k.batchID), srcDocType, int64(srcDocID)).Scan(&own).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查本单成本层失败: %w", err)
	}
	remaining := qtyMilli
	for _, l := range own {
		if remaining <= 0 {
			break
		}
		take := l.QtyLeftMilli
		if take > remaining {
			take = remaining
		}
		res := tx.WithContext(ctx).Exec("UPDATE biz_stock_cost_layer SET qty_left_milli = qty_left_milli - ?, updated_at = CURRENT_TIMESTAMP "+
			"WHERE tenant_id = ? AND id = ? AND qty_left_milli >= ?", take, k.tenantID, int64(l.ID), take)
		if res.Error != nil {
			return nil, 0, fmt.Errorf("stock: 反冲成本层失败: %w", res.Error)
		}
		if res.RowsAffected != 1 {
			return nil, 0, errInsufficientLayers
		}
		numer.Add(numer, new(big.Int).Mul(big.NewInt(take), big.NewInt(l.UnitCostMicro)))
		remaining -= take
		handled += take
	}
	if remaining > 0 {
		c, err := consumeLayers(ctx, tx, k, remaining)
		if err != nil && !errors.Is(err, errInsufficientLayers) {
			return nil, 0, err
		}
		numer.Add(numer, c.numer)
		handled += c.consumed
		if remaining > c.consumed {
			return numer, handled, errInsufficientLayers
		}
	}
	return numer, handled, nil
}

// weightedAvg 算移动加权平均后的新单价（micro）：
// (原数量*原单价 + 入数量*入单价) / (原数量+入数量)，整数一次 half-up。
func weightedAvg(oldQtyMilli, oldCostMicro, inQtyMilli, inCostMicro int64) int64 {
	denom := oldQtyMilli + inQtyMilli
	if denom <= 0 {
		if inQtyMilli > 0 {
			return inCostMicro
		}
		return oldCostMicro
	}
	numer := new(big.Int).Mul(big.NewInt(oldQtyMilli), big.NewInt(oldCostMicro))
	numer.Add(numer, new(big.Int).Mul(big.NewInt(inQtyMilli), big.NewInt(inCostMicro)))
	return divRoundHalfUpBig(numer, denom)
}

// costFromNumer 由分子 Σ(qty*cost) 与数量还原单价（micro）。
func costFromNumer(numer *big.Int, qtyMilli int64) int64 {
	if qtyMilli <= 0 {
		return 0
	}
	return divRoundHalfUpBig(numer, qtyMilli)
}

// monthAvgCostMicro 算「全月一次平均」单价：期初余额 + 本期入库 的加权平均。
//
// 口径：期初 = 期间开始之前全部流水的 Σ(qty*cost) 与 Σqty（带符号，天然含红冲）；
// 本期入库 = 期间内 qty>0 的流水。按单据日期归期，不按 created_at——
// 月末批量补录的单据归到单据所属月，这是财务口径而不是录入时间口径。
//
// 已知局限：本期内的后续入库不会回头重估已出库的成本（月结重估属财务泳道）。
func monthAvgCostMicro(ctx context.Context, tx *gorm.DB, k stockKey, docDate time.Time) (int64, error) {
	start := periodStart(docDate)
	col, base := k.whereArgs()
	var before struct {
		Qty   int64
		Numer int64
	}
	err := tx.WithContext(ctx).Raw("SELECT COALESCE(SUM(qty_milli),0) AS qty, "+
		"COALESCE(SUM(CASE WHEN qty_milli = 0 AND doc_type = 'cost_adjust' THEN amount_cent * 100000 ELSE qty_milli*unit_cost_micro END),0) AS numer "+
		"FROM biz_stock_ledger WHERE "+col+" AND created_at < ?", append(base, start)...).Scan(&before).Error
	if err != nil {
		return 0, fmt.Errorf("stock: 汇总期初流水失败: %w", err)
	}
	var in struct {
		Qty   int64
		Numer int64
	}
	err = tx.WithContext(ctx).Raw("SELECT COALESCE(SUM(qty_milli),0) AS qty, "+
		"COALESCE(SUM(CASE WHEN qty_milli = 0 AND doc_type = 'cost_adjust' THEN amount_cent * 100000 ELSE qty_milli*unit_cost_micro END),0) AS numer "+
		"FROM biz_stock_ledger WHERE "+col+" AND (qty_milli > 0 OR (qty_milli = 0 AND doc_type = 'cost_adjust')) AND created_at >= ? AND created_at < ?",
		append(base, start, start.AddDate(0, 1, 0))...).Scan(&in).Error
	if err != nil {
		return 0, fmt.Errorf("stock: 汇总本期入库流水失败: %w", err)
	}
	qty := before.Qty + in.Qty
	numer := new(big.Int).SetInt64(before.Numer)
	numer.Add(numer, new(big.Int).SetInt64(in.Numer))
	if qty <= 0 {
		return 0, nil
	}
	return divRoundHalfUpBig(numer, qty), nil
}

// periodStart 返回 docDate 所属会计期间的 1 号零点（UTC）。
func periodStart(docDate time.Time) time.Time {
	t := docDate.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// errNoLayerForManual 是个别计价缺少批次定位时的错误。
var errNoLayerForManual = response.BadRequest("error.bad_request").WithMsg("个别计价的商品出库必须指定批次")
