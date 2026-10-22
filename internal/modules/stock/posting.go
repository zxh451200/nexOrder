package stock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// 库存单据类型与字典 biz_stock_doc_type 一一对应；取值冻结，要新增必须改字典。
const (
	docPurchaseIn = "purchase_in"
	docSalesOut   = "sales_out"
	docTransfer   = "transfer"
	docOtherIn    = "other_in"
	docOtherOut   = "other_out"
	docLoss       = "loss"
	docGain       = "gain"
	docOpening    = "opening"
)

// moveMode 是内核的一次作用方式。反审核/红冲走镜像模式：每冲一条就写一条反向流水，
// 于是「同一库存键的流水之和」始终等于台账变化，Σ流水 == 台账这条不变式由构造保证。
type moveMode int

const (
	modeReceipt        moveMode = iota // 入库：按给定成本增加库存
	modeIssue                          // 出库：按计价方法算成本
	modeReverseIssue                   // 冲销一次出库：数量回增，成本沿用原出库单价
	modeReverseReceipt                 // 冲销一次入库：数量回减，成本退回原入库层
)

func (m moveMode) String() string {
	switch m {
	case modeReceipt:
		return "receipt"
	case modeIssue:
		return "issue"
	case modeReverseIssue:
		return "reverse_issue"
	default:
		return "reverse_receipt"
	}
}

// move 是一行明细在一个仓库上造成的一次台账变动。
type move struct {
	Key          stockKey
	Mode         moveMode
	DeltaMilli   int64 // 带符号：入库为正、出库为负（红冲与报损因此都能为负）
	Method       string
	InCostMicro  int64 // modeReceipt：入库成本单价（>=0）
	RevCostMicro int64 // 镜像模式：沿用的原流水单价，保证金额也精确互抵
	Meta         moveMeta
}

// moveMeta 是流水行的单据归属与幂等信息。
type moveMeta struct {
	DocType       string
	DocID         idgen.ID
	DocCode       string
	LineID        idgen.ID
	OwnerID       idgen.ID
	DeptID        idgen.ID
	LocationID    idgen.ID
	OriginDocType string
	OriginDocID   idgen.ID
	IdemKey       *string
	DocDate       time.Time
}

// directionOf 给出单据类型的库存方向。未知类型三个返回值全 false（不猜方向 = 不猜库存变化）。
func directionOf(docType string) (in, out, transfer bool) {
	switch docType {
	case docPurchaseIn, docOtherIn, docGain, docOpening:
		return true, false, false
	case docSalesOut, docOtherOut, docLoss:
		return false, true, false
	case docTransfer:
		return true, true, true
	}
	return false, false, false
}

var (
	// errInsufficientStock 是 CAS 扣减没扣到：库存不足（或该库存键还没有台账行）。
	errInsufficientStock = errors.New("stock: 库存不足")
	// errDuplicateIdem 表示同一幂等键已经记过账：整笔事务回滚，不产生第二条流水。
	errDuplicateIdem = errors.New("stock: 重复提交（幂等键已存在）")
)

// isDuplicateKey 认两引擎的唯一键冲突：MySQL/MariaDB 是 1062 Duplicate entry，PG 是 SQLSTATE 23505。
// 只按驱动给出的错误码文本判断，不把别的错当成键冲突。
func isDuplicateKey(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate entry") || strings.Contains(msg, "Error 1062") ||
		strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}

// stockRow 是台账行的读取投影（id 用于回写单价）。
type stockRow struct {
	ID       int64
	QtyMilli int64
	AvgCost  int64
}

func readStockRow(ctx context.Context, tx *gorm.DB, k stockKey) (stockRow, error) {
	var r stockRow
	err := tx.WithContext(ctx).Raw("SELECT id, qty_milli, avg_unit_cost_micro AS avg_cost FROM biz_stock "+
		"WHERE tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ?",
		k.tenantID, int64(k.warehouseID), int64(k.goodsID), int64(k.batchID)).Scan(&r).Error
	if err != nil {
		return r, fmt.Errorf("stock: 读回台账失败: %w", err)
	}
	if r.ID == 0 {
		return r, errInsufficientStock
	}
	return r, nil
}

// lockStockInc 把数量加到台账行上：没有这行就建，有就原子累加。
//
// 为什么不用「先查不存在再插入」：两个并发同时插同一个 (tenant,warehouse,goods,batch) 会撞唯一键，
// 而撞键时本事务已经改过别的行，回滚代价大。用一条 upsert 把「建 + 累加」压成原子操作，
// 与 bizdoc 取号同思路：语句条数固定，与并发数无关。
// 返回变动后的数量：行被本事务锁住，读回的就是自己刚写的值。
func lockStockInc(ctx context.Context, tx *gorm.DB, k stockKey, deltaMilli int64) (int64, error) {
	if deltaMilli <= 0 {
		return 0, badReq("入库数量必须大于 0")
	}
	newID, err := idgen.Next()
	if err != nil {
		return 0, fmt.Errorf("stock: 取台账主键失败: %w", err)
	}
	var sql string
	var args []any
	if tx.Dialector.Name() == "postgres" {
		// PG：EXCLUDED 指本冲突行将要插入的值，delta 只绑一次。
		sql = `INSERT INTO biz_stock (id, tenant_id, goods_id, warehouse_id, batch_id, qty_milli, avg_unit_cost_micro, created_at, updated_at)
			VALUES (?,?,?,?,?,?,0,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
			ON CONFLICT (tenant_id, warehouse_id, goods_id, batch_id)
			DO UPDATE SET qty_milli = biz_stock.qty_milli + EXCLUDED.qty_milli, updated_at = CURRENT_TIMESTAMP`
		args = []any{int64(newID), k.tenantID, int64(k.goodsID), int64(k.warehouseID), int64(k.batchID), deltaMilli}
	} else {
		// MySQL/MariaDB：ON DUPLICATE KEY UPDATE 里再绑一次 delta，避开已废弃的 VALUES() 函数。
		sql = `INSERT INTO biz_stock (id, tenant_id, goods_id, warehouse_id, batch_id, qty_milli, avg_unit_cost_micro, created_at, updated_at)
			VALUES (?,?,?,?,?,?,0,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
			ON DUPLICATE KEY UPDATE qty_milli = qty_milli + ?, updated_at = CURRENT_TIMESTAMP`
		args = []any{int64(newID), k.tenantID, int64(k.goodsID), int64(k.warehouseID), int64(k.batchID), deltaMilli, deltaMilli}
	}
	if err := tx.WithContext(ctx).Exec(sql, args...).Error; err != nil {
		return 0, fmt.Errorf("stock: 增加库存失败: %w", err)
	}
	r, err := readStockRow(ctx, tx, k)
	if err != nil {
		return 0, err
	}
	return r.QtyMilli, nil
}

// lockStockDec 是防超卖的那一句：单语句 CAS，扣不到就返回 errInsufficientStock。
//
// UPDATE ... WHERE qty_milli >= ? 把「检查」与「扣减」压进同一条语句。两个并发各自读到 100 再各扣 100 时，
// 只有一个 RowsAffected==1：另一个的条件在行上按最新已提交版本重新求值（InnoDB 的写操作读当前值而非事务快照），
// 拿到 0 行，于是被拒。这条性质 sqlmock 证不了，只有真库并发测试能证，见 stock_db_test.go。
func lockStockDec(ctx context.Context, tx *gorm.DB, k stockKey, qtyMilli int64) (stockRow, error) {
	if qtyMilli <= 0 {
		return stockRow{}, badReq("出库数量必须大于 0")
	}
	res := tx.WithContext(ctx).Exec("UPDATE biz_stock SET qty_milli = qty_milli - ?, updated_at = CURRENT_TIMESTAMP "+
		"WHERE tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ? AND qty_milli >= ?",
		qtyMilli, k.tenantID, int64(k.warehouseID), int64(k.goodsID), int64(k.batchID), qtyMilli)
	if res.Error != nil {
		return stockRow{}, fmt.Errorf("stock: 扣减库存失败: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return stockRow{}, errInsufficientStock
	}
	return readStockRow(ctx, tx, k)
}

// setAvgCost 回写台账单价。调用方持有该行的锁（本事务刚 CAS/INSERT 过），所以是普通赋值。
// tenant_id 显式带上：这一句走原生 SQL，不经过框架的租户回调。
//
// 这里只看 Error，不看 RowsAffected：MySQL 驱动报的是「真正改变了的行数」，
// 新单价与旧单价相同（同价重复入库、入库后单价没动的红冲）时匹配到行但值为 0 变化，
// 当成失败会把合法记账判错。真库并发用例就是这么挂出来的。
func setAvgCost(ctx context.Context, tx *gorm.DB, tenantID, stockID, avgMicro int64) error {
	if stockID == 0 {
		return badReq("台账行不存在，无法更新成本")
	}
	if avgMicro < 0 {
		return response.Conflict("error.conflict").WithMsg("成本计算出现负单价，已拒绝记账")
	}
	res := tx.WithContext(ctx).Exec("UPDATE biz_stock SET avg_unit_cost_micro = ?, updated_at = CURRENT_TIMESTAMP WHERE tenant_id = ? AND id = ?",
		avgMicro, tenantID, stockID)
	if res.Error != nil {
		return fmt.Errorf("stock: 更新移动加权成本失败: %w", res.Error)
	}
	return nil
}

// applyMove 是库存记账内核：单据审核、反审核、红冲、盘点差异全部走这一个函数。
//
// 一次调用按顺序做四件事，任何一步失败由上层事务整体回滚：
//  1. 台账数量原子变动（入库 upsert / 出库 CAS），并取得该行的锁；
//  2. 成本维护（FIFO/个别计价消耗或退回成本层，移动加权更新单价）；
//  3. 批次现存量同步（batch_id 非 0 时，同样 CAS）；
//  4. 写流水（带 before_milli / after_milli 与 idem_key）。
//
// 先拿台账行锁再动成本层，所以同一库存键的记账天然串行，成本层序号与消耗次序不会交错。
//
// 返回流水的单价（恒 >=0）与金额（带符号：入库为正、出库为负）。
func applyMove(ctx context.Context, tx *gorm.DB, mv move) (unitCost, amountCent int64, err error) {
	if mv.DeltaMilli == 0 {
		return 0, 0, badReq("库存变动数量不能为 0")
	}
	if mv.Key.tenantID == 0 || mv.Key.goodsID == 0 || mv.Key.warehouseID == 0 {
		return 0, 0, badReq("记账缺少租户、商品或仓库")
	}
	var before, after int64
	switch {
	case mv.DeltaMilli > 0:
		a, e := lockStockInc(ctx, tx, mv.Key, mv.DeltaMilli)
		if e != nil {
			return 0, 0, e
		}
		after = a
		before = after - mv.DeltaMilli
		unitCost, amountCent, e = costInbound(ctx, tx, mv, before)
		if e != nil {
			return 0, 0, e
		}
	default:
		qty := -mv.DeltaMilli
		row, e := lockStockDec(ctx, tx, mv.Key, qty)
		if e != nil {
			return 0, 0, e
		}
		after = row.QtyMilli
		before = after + qty
		unitCost, amountCent, e = costOutbound(ctx, tx, mv, before, row)
		if e != nil {
			return 0, 0, e
		}
	}

	if mv.Key.batchID != 0 {
		if e := adjustBatchQty(ctx, tx, mv.Key, mv.DeltaMilli); e != nil {
			return 0, 0, e
		}
	}
	if e := writeLedger(ctx, tx, mv, unitCost, amountCent, before, after); e != nil {
		return 0, 0, e
	}
	return unitCost, amountCent, nil
}

// costInbound 处理数量增加侧的成本维护，返回流水单价与金额（金额为正）。
func costInbound(ctx context.Context, tx *gorm.DB, mv move, beforeMilli int64) (int64, int64, error) {
	qty := mv.DeltaMilli
	switch mv.Mode {
	case modeReceipt:
		cost := mv.InCostMicro
		if cost < 0 {
			return 0, 0, badReq("入库成本不能为负")
		}
		if err := maintainLayersOnReceipt(ctx, tx, mv, cost, beforeMilli); err != nil {
			return 0, 0, err
		}
		return cost, mulDivQtyCost(qty, cost), nil

	case modeReverseIssue:
		// 冲销出库：货回库，按当初出库的单价退回成本层，金额与原流水精确互抵。
		cost := mv.RevCostMicro
		if cost < 0 {
			return 0, 0, badReq("红冲成本不能为负")
		}
		if useLayers(mv.Method) {
			if err := restoreLayers(ctx, tx, mv.Key, qty, cost, mv.Meta.DocType, mv.Meta.DocID); err != nil {
				return 0, 0, err
			}
		} else if mv.Method == costMovingAvg {
			if err := applyMovingAvg(ctx, tx, mv.Key, beforeMilli, qty, cost); err != nil {
				return 0, 0, err
			}
		}
		return cost, mulDivQtyCost(qty, cost), nil
	}
	return 0, 0, badReq("入库方向不支持该记账模式：" + mv.Mode.String())
}

// maintainLayersOnReceipt 入库时按计价方法维护成本：建层（FIFO/个别计价）或更新移动加权。
// beforeMilli 必须是本笔入库前的库存数量，移动加权要用它做加权基数。
func maintainLayersOnReceipt(ctx context.Context, tx *gorm.DB, mv move, cost, beforeMilli int64) error {
	if useLayers(mv.Method) {
		return createLayer(ctx, tx, mv.Key, mv.DeltaMilli, cost, mv.Meta.DocType, mv.Meta.DocID)
	}
	if mv.Method == costMovingAvg {
		return applyMovingAvg(ctx, tx, mv.Key, beforeMilli, mv.DeltaMilli, cost)
	}
	return nil
}

// costOutbound 处理数量减少侧的成本，返回单价与带符号金额（金额为负）。
// row 是本次 CAS 扣减后读回的台账行（数量已是 after）。
func costOutbound(ctx context.Context, tx *gorm.DB, mv move, beforeMilli int64, row stockRow) (int64, int64, error) {
	qty := -mv.DeltaMilli
	switch mv.Mode {
	case modeIssue:
		unit, err := issueUnitCost(ctx, tx, mv, qty, row)
		if err != nil {
			return 0, 0, err
		}
		return unit, -mulDivQtyCost(qty, unit), nil

	case modeReverseReceipt:
		// 冲销入库：把这张单当初入进来的成本层退掉。层还在（常见情形：刚审核就红冲）时
		// 单价与原流水完全一致、金额精确互抵；层被后续单据消耗过就按 FIFO 取当前层成本，
		// 这是表结构没有「流水-成本层」外键时唯一能自洽的做法。
		if useLayers(mv.Method) {
			numer, _, err := unpostReceiptLayers(ctx, tx, mv.Key, qty, mv.Meta.DocType, mv.Meta.DocID)
			if errors.Is(err, errInsufficientLayers) {
				return 0, 0, response.Conflict("error.conflict").WithMsg("红冲失败：该入库批次的库存已被后续单据消耗，无法原样冲回")
			}
			if err != nil {
				return 0, 0, err
			}
			unit := costFromNumer(numer, qty)
			return unit, -divRoundHalfUpBig(numer, qtyTimesPrice), nil
		}
		// 无成本层的商品（移动加权/全月平均）：用原入库单价倒推成本。
		cost := mv.RevCostMicro
		if mv.Method == costMovingAvg {
			newAvg := row.AvgCost
			if row.QtyMilli > 0 {
				newAvg = weightedAvgMinus(row.QtyMilli, row.AvgCost, qty, cost)
			} else if row.QtyMilli == 0 {
				newAvg = 0
			}
			if err := setAvgCost(ctx, tx, mv.Key.tenantID, row.ID, newAvg); err != nil {
				return 0, 0, err
			}
		}
		return cost, -mulDivQtyCost(qty, cost), nil
	}
	return 0, 0, badReq("出库方向不支持该记账模式：" + mv.Mode.String())
}

// issueUnitCost 按商品计价方法取出库单价（正数）。
func issueUnitCost(ctx context.Context, tx *gorm.DB, mv move, qty int64, row stockRow) (int64, error) {
	switch mv.Method {
	case costFIFO:
		c, err := consumeLayers(ctx, tx, mv.Key, qty)
		if errors.Is(err, errInsufficientLayers) {
			return 0, response.Conflict("error.conflict").WithMsg("FIFO 成本层不足：该商品历史库存没有对应成本层，请先用期初单建立成本层")
		}
		if err != nil {
			return 0, err
		}
		return costFromNumer(c.numer, c.consumed), nil

	case costManual:
		if mv.Key.batchID == 0 {
			return 0, errNoLayerForManual
		}
		c, err := consumeLayers(ctx, tx, mv.Key, qty)
		if errors.Is(err, errInsufficientLayers) {
			return 0, response.Conflict("error.conflict").WithMsg("个别计价的该批次没有可用成本层")
		}
		if err != nil {
			return 0, err
		}
		return costFromNumer(c.numer, c.consumed), nil

	case costMonthAvg:
		return monthAvgCostMicro(ctx, tx, mv.Key, mv.Meta.DocDate)

	default: // moving_avg、month_avg 之外的空值：按台账移动加权单价出库
		return row.AvgCost, nil
	}
}

// applyMovingAvg 更新移动加权单价。beforeMilli 是本次入库前的库存数量。
func applyMovingAvg(ctx context.Context, tx *gorm.DB, k stockKey, beforeMilli, inQtyMilli, inCostMicro int64) error {
	row, err := readStockRow(ctx, tx, k)
	if err != nil {
		return err
	}
	newAvg := weightedAvg(beforeMilli, row.AvgCost, inQtyMilli, inCostMicro)
	return setAvgCost(ctx, tx, k.tenantID, row.ID, newAvg)
}

// weightedAvgMinus 从移动加权里剔掉一批货，返回剩下的新单价。
//
// leftQtyMilli 是**退出之后**剩下的数量（内核在 CAS 之后读回的台账行），
// 所以退出前的总量是 left+out，退出前的单价就是 leftCostMicro：
// 新单价 = ((left+out)*原单价 - out*退出单价) / left。
// 少算那一项 out*原单价会把剩余单价压得偏低，纯函数用例 TestWeightedAvgMinus 就是盯这条的。
func weightedAvgMinus(leftQtyMilli, leftCostMicro, outQtyMilli, outCostMicro int64) int64 {
	if leftQtyMilli <= 0 {
		return leftCostMicro
	}
	numer := bigMulSub(leftQtyMilli+outQtyMilli, leftCostMicro, outQtyMilli, outCostMicro)
	if numer.Sign() <= 0 {
		return 0
	}
	return divRoundHalfUpBig(numer, leftQtyMilli)
}

// adjustBatchQty 同步批次现存量：出库同样用 CAS，批次不会比台账多扣一次。
func adjustBatchQty(ctx context.Context, tx *gorm.DB, k stockKey, deltaMilli int64) error {
	if deltaMilli > 0 {
		res := tx.WithContext(ctx).Exec("UPDATE biz_batch SET qty_milli = qty_milli + ?, updated_at = CURRENT_TIMESTAMP "+
			"WHERE tenant_id = ? AND id = ?", deltaMilli, k.tenantID, int64(k.batchID))
		if res.Error != nil {
			return fmt.Errorf("stock: 增加批次库存失败: %w", res.Error)
		}
		if res.RowsAffected != 1 {
			return badReq("批次不存在或不属于本租户")
		}
		return nil
	}
	qty := -deltaMilli
	res := tx.WithContext(ctx).Exec("UPDATE biz_batch SET qty_milli = qty_milli - ?, updated_at = CURRENT_TIMESTAMP "+
		"WHERE tenant_id = ? AND id = ? AND qty_milli >= ?", qty, k.tenantID, int64(k.batchID), qty)
	if res.Error != nil {
		return fmt.Errorf("stock: 扣减批次库存失败: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return errInsufficientStock
	}
	return nil
}

// writeLedger 落一条流水。IdemKey 为 nil 时写 NULL（无幂等键，允许多行并存）；
// 带键时撞 uk_biz_stock_ledger_idem 就返回 errDuplicateIdem，整笔事务回滚，绝不产生第二条流水。
// qty_milli 允许负数（红冲、报损），这里不做 qty>0 校验。
func writeLedger(ctx context.Context, tx *gorm.DB, mv move, unitCost, amount, before, after int64) error {
	row := StockLedger{
		DocType: mv.Meta.DocType, DocID: mv.Meta.DocID, DocCode: mv.Meta.DocCode,
		LineID: mv.Meta.LineID, GoodsID: mv.Key.goodsID, WarehouseID: mv.Key.warehouseID, BatchID: mv.Key.batchID,
		LocationID: mv.Meta.LocationID,
		QtyMilli:   mv.DeltaMilli, BeforeMilli: before, AfterMilli: after,
		UnitCostMicro: unitCost, AmountCent: amount,
		OriginDocType: mv.Meta.OriginDocType, OriginDocID: mv.Meta.OriginDocID,
		IdemKey: mv.Meta.IdemKey, OwnerID: mv.Meta.OwnerID, DeptID: mv.Meta.DeptID,
	}
	row.TenantID = idgen.ID(mv.Key.tenantID)
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		if isDuplicateKey(err) {
			return errDuplicateIdem
		}
		return fmt.Errorf("stock: 写流水失败: %w", err)
	}
	return nil
}

// hasIdemKey 报告某个幂等键是否已记账。事务内先问一次，好给调用方一个明确的「已处理」；
// 真正的并发兜底仍是唯一索引。
func hasIdemKey(ctx context.Context, tx *gorm.DB, tenantID int64, key string) (bool, error) {
	if strings.TrimSpace(key) == "" {
		return false, nil
	}
	var n int64
	err := tx.WithContext(ctx).Raw("SELECT COUNT(1) FROM biz_stock_ledger WHERE tenant_id = ? AND idem_key = ?", tenantID, key).Scan(&n).Error
	if err != nil {
		return false, fmt.Errorf("stock: 查幂等键失败: %w", err)
	}
	return n > 0, nil
}
