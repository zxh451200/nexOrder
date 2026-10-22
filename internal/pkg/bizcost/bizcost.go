// Package bizcost 是库存成本重估的唯一实现：成本调价单与发票到票回冲都走这里。
//
// 为什么不能复用 stock.applyMove：那条路径只接受「数量变化」，成本由入库/出库动作推导；
// 而成本调价是数量不变、只改价值（applyMove 明确拒绝 delta=0）。两处各写一遍加权与成本层分摊，
// 迟早出现「调价单算一个数、到票回冲算另一个数」，所以把重估内核收在 internal/pkg 里。
//
// 口径与 stock/fp.go 一致：qty_milli=1e-3、unit_cost_micro=1e-4 元、amount_cent=分，
// 全整数运算、half-up 一次舍入。重估会写一条 qty_milli=0 的流水，使
// 「Σ流水金额 == 库存价值」在调价后仍然成立，并让全月一次平均把差额计入分子。
package bizcost

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

const (
	milliScale    = int64(1000)
	centScale     = int64(100)
	microPrice    = int64(10000)
	qtyTimesPrice = milliScale * microPrice / centScale // 1e5
)

// Key 定位一条库存台账；与 stock 包的 stockKey 同形，双方不互相 import。
type Key struct {
	TenantID    int64
	GoodsID     idgen.ID
	WarehouseID idgen.ID
	BatchID     idgen.ID
}

// Meta 是调价流水的归属与幂等信息。
type Meta struct {
	DocType       string
	DocID         idgen.ID
	DocCode       string
	LineID        idgen.ID
	OriginDocType string
	OriginDocID   idgen.ID
	OwnerID       idgen.ID
	DeptID        idgen.ID
	IdemKey       *string
}

// State 是重估前后的台账快照。
type State struct {
	StockID       int64
	QtyMilli      int64
	UnitCostMicro int64
	CostMethod    string
}

type stockRow struct {
	ID       int64 `gorm:"column:id"`
	QtyMilli int64 `gorm:"column:qty_milli"`
	AvgCost  int64 `gorm:"column:avg_unit_cost_micro"`
}

type goodsRow struct {
	ID         int64  `gorm:"column:id"`
	CostMethod string `gorm:"column:cost_method"`
}

type layerRow struct {
	ID           int64 `gorm:"column:id"`
	QtyLeftMilli int64 `gorm:"column:qty_left_milli"`
	UnitCost     int64 `gorm:"column:unit_cost_micro"`
}

type ledgerRow struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	TenantID      int64     `gorm:"column:tenant_id"`
	DocType       string    `gorm:"column:doc_type"`
	DocID         int64     `gorm:"column:doc_id"`
	DocCode       string    `gorm:"column:doc_code"`
	LineID        int64     `gorm:"column:line_id"`
	GoodsID       int64     `gorm:"column:goods_id"`
	WarehouseID   int64     `gorm:"column:warehouse_id"`
	BatchID       int64     `gorm:"column:batch_id"`
	QtyMilli      int64     `gorm:"column:qty_milli"`
	BeforeMilli   int64     `gorm:"column:before_milli"`
	AfterMilli    int64     `gorm:"column:after_milli"`
	UnitCostMicro int64     `gorm:"column:unit_cost_micro"`
	AmountCent    int64     `gorm:"column:amount_cent"`
	OriginDocType string    `gorm:"column:origin_doc_type"`
	OriginDocID   int64     `gorm:"column:origin_doc_id"`
	IdemKey       *string   `gorm:"column:idem_key"`
	OwnerID       int64     `gorm:"column:owner_id"`
	DeptID        int64     `gorm:"column:dept_id"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
}

func (ledgerRow) TableName() string { return "biz_stock_ledger" }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

// Load 读当前台账与计价方法，不加锁，供保存调价单时做快照。
func Load(ctx context.Context, db *gorm.DB, k Key) (State, error) {
	if k.TenantID == 0 {
		return State{}, badReq("缺少租户")
	}
	var s stockRow
	err := db.WithContext(ctx).Raw("SELECT id, qty_milli, avg_unit_cost_micro FROM biz_stock "+
		"WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ? AND batch_id = ?",
		k.TenantID, int64(k.GoodsID), int64(k.WarehouseID), int64(k.BatchID)).Scan(&s).Error
	if err != nil {
		return State{}, fmt.Errorf("bizcost: 查台账失败: %w", err)
	}
	if s.ID == 0 {
		return State{QtyMilli: 0, UnitCostMicro: 0}, nil
	}
	method, err := costMethod(ctx, db, k)
	if err != nil {
		return State{}, err
	}
	unit := s.AvgCost
	if method == "fifo" || method == "manual" {
		unit, err = layerUnitCost(ctx, db, k)
		if err != nil {
			return State{}, err
		}
	}
	return State{StockID: s.ID, QtyMilli: s.QtyMilli, UnitCostMicro: unit, CostMethod: method}, nil
}

// SetCost 把当前库存单价设为 newCostMicro，返回重估后的状态与本次写入的金额差额（分）。
// 调用方必须提供事务句柄：成本层调整、台账更新与流水要么一起成功，要么一起回滚。
func SetCost(ctx context.Context, tx *gorm.DB, k Key, newCostMicro int64, meta Meta) (State, int64, error) {
	if newCostMicro < 0 {
		return State{}, 0, badReq("新成本不能为负")
	}
	st, err := lockState(ctx, tx, k)
	if err != nil {
		return State{}, 0, err
	}
	oldValue := amountCentOf(st.QtyMilli, st.UnitCostMicro)
	newValue := amountCentOf(st.QtyMilli, newCostMicro)
	return apply(ctx, tx, k, st, newCostMicro, newValue-oldValue, meta)
}

// AdjustBy 在当前库存价值上增加 deltaCent（可为负），返回重估后的状态与**实际**写入的差额。
// 实际差额可能因单价取整与传入值相差 1 分以内；流水与成本层都以实际值为准，账才不会歪。
func AdjustBy(ctx context.Context, tx *gorm.DB, k Key, deltaCent int64, meta Meta) (State, int64, error) {
	if deltaCent == 0 {
		return State{}, 0, nil
	}
	st, err := lockState(ctx, tx, k)
	if err != nil {
		return State{}, 0, err
	}
	oldValue := amountCentOf(st.QtyMilli, st.UnitCostMicro)
	targetValue := oldValue + deltaCent
	if targetValue < 0 {
		return State{}, 0, conflict("调价后库存价值为负，已拒绝")
	}
	newCost := divRoundHalfUpBig(new(big.Int).Mul(big.NewInt(targetValue), big.NewInt(qtyTimesPrice)), st.QtyMilli)
	actual := amountCentOf(st.QtyMilli, newCost) - oldValue
	return apply(ctx, tx, k, st, newCost, actual, meta)
}

func lockState(ctx context.Context, tx *gorm.DB, k Key) (State, error) {
	if tx == nil {
		return State{}, fmt.Errorf("bizcost: 必须在事务内调用")
	}
	if k.TenantID == 0 || k.GoodsID == 0 || k.WarehouseID == 0 {
		return State{}, badReq("调价缺少租户、商品或仓库")
	}
	var s stockRow
	err := tx.WithContext(ctx).Raw("SELECT id, qty_milli, avg_unit_cost_micro FROM biz_stock "+
		"WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ? AND batch_id = ? FOR UPDATE",
		k.TenantID, int64(k.GoodsID), int64(k.WarehouseID), int64(k.BatchID)).Scan(&s).Error
	if err != nil {
		return State{}, fmt.Errorf("bizcost: 锁定台账失败: %w", err)
	}
	if s.ID == 0 {
		return State{}, conflict("该商品在该仓库没有库存台账，无法调成本")
	}
	if s.QtyMilli <= 0 {
		return State{}, conflict("该库存已为 0，调成本没有意义；请先入库或做盘点")
	}
	method, err := costMethod(ctx, tx, k)
	if err != nil {
		return State{}, err
	}
	unit := s.AvgCost
	if method == "fifo" || method == "manual" {
		unit, err = layerUnitCost(ctx, tx, k)
		if err != nil {
			return State{}, err
		}
	}
	return State{StockID: s.ID, QtyMilli: s.QtyMilli, UnitCostMicro: unit, CostMethod: method}, nil
}

// layerUnitCost 取 FIFO/个别计价的账面成本：剩余成本层的加权平均。
// biz_stock.avg_unit_cost_micro 对这两种方法不参与出库计价，可能是 0，
// 直接拿它当「原成本」会把调价差额算成全额（真库用例抓到过 120000 而非 20000）。
func layerUnitCost(ctx context.Context, db *gorm.DB, k Key) (int64, error) {
	var agg struct {
		Qty   int64
		Numer int64
	}
	err := db.WithContext(ctx).Raw("SELECT COALESCE(SUM(qty_left_milli),0) AS qty, "+
		"COALESCE(SUM(qty_left_milli*unit_cost_micro),0) AS numer FROM biz_stock_cost_layer "+
		"WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ? AND batch_id = ? AND qty_left_milli > 0",
		k.TenantID, int64(k.GoodsID), int64(k.WarehouseID), int64(k.BatchID)).Scan(&agg).Error
	if err != nil {
		return 0, fmt.Errorf("bizcost: 汇总成本层失败: %w", err)
	}
	if agg.Qty <= 0 {
		return 0, nil
	}
	return divRoundHalfUpBig(new(big.Int).SetInt64(agg.Numer), agg.Qty), nil
}

func costMethod(ctx context.Context, db *gorm.DB, k Key) (string, error) {
	var g goodsRow
	err := db.WithContext(ctx).Raw("SELECT id, cost_method FROM biz_goods WHERE tenant_id = ? AND id = ?",
		k.TenantID, int64(k.GoodsID)).Scan(&g).Error
	if err != nil {
		return "", fmt.Errorf("bizcost: 查商品计价方法失败: %w", err)
	}
	if g.ID == 0 {
		return "", badReq("商品不存在或不属于本租户")
	}
	m := strings.TrimSpace(g.CostMethod)
	if m == "" {
		m = "moving_avg"
	}
	return m, nil
}

func apply(ctx context.Context, tx *gorm.DB, k Key, st State, newCostMicro, actualDelta int64, meta Meta) (State, int64, error) {
	if st.CostMethod == "fifo" || st.CostMethod == "manual" {
		if err := adjustLayers(ctx, tx, k, actualDelta); err != nil {
			return State{}, 0, err
		}
	}
	res := tx.WithContext(ctx).Exec("UPDATE biz_stock SET avg_unit_cost_micro = ?, updated_at = CURRENT_TIMESTAMP "+
		"WHERE tenant_id = ? AND id = ?", newCostMicro, k.TenantID, st.StockID)
	if res.Error != nil {
		return State{}, 0, fmt.Errorf("bizcost: 更新台账单价失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return State{}, 0, conflict("台账已被删除，调价失败")
	}
	if err := writeLedger(ctx, tx, k, st, newCostMicro, actualDelta, meta); err != nil {
		return State{}, 0, err
	}
	st.UnitCostMicro = newCostMicro
	return st, actualDelta, nil
}

// adjustLayers 把差额按剩余数量比例分摊到 FIFO/个别计价的成本层。
// 层是台账的从属数据：数量合计应与台账一致；这里不改数量，只改单价。
func adjustLayers(ctx context.Context, tx *gorm.DB, k Key, deltaCent int64) error {
	if deltaCent == 0 {
		return nil
	}
	var layers []layerRow
	err := tx.WithContext(ctx).Raw("SELECT id, qty_left_milli, unit_cost_micro FROM biz_stock_cost_layer "+
		"WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ? AND batch_id = ? AND qty_left_milli > 0 ORDER BY seq ASC",
		k.TenantID, int64(k.GoodsID), int64(k.WarehouseID), int64(k.BatchID)).Scan(&layers).Error
	if err != nil {
		return fmt.Errorf("bizcost: 查成本层失败: %w", err)
	}
	totalQty := int64(0)
	for _, l := range layers {
		totalQty += l.QtyLeftMilli
	}
	if totalQty <= 0 {
		return conflict("FIFO/个别计价没有可用成本层，无法调价；请先检查期初或入库成本层")
	}
	deltaUnit := divRoundHalfUpBig(new(big.Int).Mul(big.NewInt(deltaCent), big.NewInt(qtyTimesPrice)), totalQty)
	totalOld := int64(0)
	for _, l := range layers {
		totalOld += amountCentOf(l.QtyLeftMilli, l.UnitCost)
	}
	for i, l := range layers {
		unit := max64(l.UnitCost+deltaUnit, 0)
		if i == len(layers)-1 {
			// 最后一层吸收取整残差：层价值合计 = 调价前合计 + 本次差额。
			want := totalOld + deltaCent
			for j := 0; j < len(layers)-1; j++ {
				want -= amountCentOf(layers[j].QtyLeftMilli, max64(layers[j].UnitCost+deltaUnit, 0))
			}
			if want < 0 {
				want = 0
			}
			if l.QtyLeftMilli > 0 {
				unit = divRoundHalfUpBig(new(big.Int).Mul(big.NewInt(want), big.NewInt(qtyTimesPrice)), l.QtyLeftMilli)
			}
		}
		res := tx.WithContext(ctx).Exec("UPDATE biz_stock_cost_layer SET unit_cost_micro = ?, updated_at = CURRENT_TIMESTAMP "+
			"WHERE tenant_id = ? AND id = ?", unit, k.TenantID, l.ID)
		if res.Error != nil {
			return fmt.Errorf("bizcost: 更新成本层失败: %w", res.Error)
		}
	}
	return nil
}

func writeLedger(ctx context.Context, tx *gorm.DB, k Key, st State, newCostMicro, deltaCent int64, meta Meta) error {
	newID, err := idgen.Next()
	if err != nil {
		return fmt.Errorf("bizcost: 取流水主键失败: %w", err)
	}
	row := ledgerRow{
		ID: int64(newID), TenantID: k.TenantID,
		DocType: meta.DocType, DocID: int64(meta.DocID), DocCode: meta.DocCode, LineID: int64(meta.LineID),
		GoodsID: int64(k.GoodsID), WarehouseID: int64(k.WarehouseID), BatchID: int64(k.BatchID),
		QtyMilli: 0, BeforeMilli: st.QtyMilli, AfterMilli: st.QtyMilli,
		UnitCostMicro: newCostMicro, AmountCent: deltaCent,
		OriginDocType: meta.OriginDocType, OriginDocID: int64(meta.OriginDocID),
		IdemKey: meta.IdemKey, OwnerID: int64(meta.OwnerID), DeptID: int64(meta.DeptID),
	}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		if isDuplicateKey(err) {
			return conflict("该请求已处理（幂等键命中），未重复调价")
		}
		return fmt.Errorf("bizcost: 写调价流水失败: %w", err)
	}
	return nil
}

func isDuplicateKey(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate entry") || strings.Contains(msg, "Error 1062") ||
		strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// amountCentOf 由数量与单价算金额（分）：qty_milli * unit_micro / 1e5，half-up 一次。
func amountCentOf(qtyMilli, unitMicro int64) int64 {
	p := new(big.Int).Mul(big.NewInt(qtyMilli), big.NewInt(unitMicro))
	return divRoundHalfUpBig(p, qtyTimesPrice)
}

// divRoundHalfUpBig 是 half-up 的大数版，负数远离零舍入。
func divRoundHalfUpBig(numer *big.Int, denom int64) int64 {
	if denom == 0 {
		return 0
	}
	d := new(big.Int).SetInt64(denom)
	if d.Sign() < 0 {
		d.Neg(d)
	}
	n := new(big.Int).Set(numer)
	neg := n.Sign() < 0
	if neg {
		n.Neg(n)
	}
	n.Add(n, new(big.Int).Rsh(d, 1))
	q := new(big.Int).Div(n, d)
	if neg {
		return -q.Int64()
	}
	return q.Int64()
}
