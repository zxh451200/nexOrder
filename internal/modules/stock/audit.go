package stock

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 库存单据的动作权限码：动作名来自 docflow 的转移矩阵，前缀是本模块名。
// 用 docflow.PermFor 拼，保证「模块:动作」这一份命名规则只有一处定义。
const (
	permList   = "stock:list"
	permEdit   = "stock:edit"
	permDelete = "stock:delete"
)

// ActionPerm 给出某个动作需要的权限码，如 approve -> stock:approve。
func ActionPerm(action docflow.Action) string { return docflow.PermFor("stock", string(action)) }

// SerialAssignment 是审核时提交的出库序列号（按明细行）。
type SerialAssignment struct {
	LineID idgen.ID
	SNs    []string
}

// AuditOptions 是一次审核调用的上下文。
type AuditOptions struct {
	Scope   *datascope.Scope
	IdemKey string             // 请求头 Idempotency-Key，可为空
	Serials []SerialAssignment // 出库序列号，扫码枪在发货时才给，故只接受审核时传入
}

// DoDocAction 执行一个单据动作。
//
// 状态与动作的合法性全部由 docflow 判定（本包不写第二条状态转移规则），
// 落库走 docflow.ApplyInTx，把「改状态 + 记账/冲账」并成同一事务：
//   - approve（已提交 -> 已审核）：按明细记账；
//   - unapprove / reverse（已审核 -> 草稿 / 已红冲）：把这张单产生过的库存与成本变化原样冲回；
//   - 其余动作（提交/驳回/完成/作废）只改状态，不动库存。
//
// 先改状态再记账：docflow 用条件更新（WHERE id=? AND status=?）抢这一格，
// 两个审核人同时点只有一个 RowsAffected==1，另一个整笔事务回滚，不会重复记账。
func (s *Service) DoDocAction(ctx context.Context, id idgen.ID, action docflow.Action, opts AuditOptions) (*DocView, error) {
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
		var doc StockDoc
		if err := q.First(&doc).Error; err != nil {
			if isNotFound(err) {
				return errDocGone()
			}
			return fmt.Errorf("stock: 查单据失败: %w", err)
		}
		if !specOf(doc.DocType).Known {
			return badReq("未知的库存单据类型：" + doc.DocType)
		}
		if idemScope != "" {
			// 幂等前问一次：同一个 Idempotency-Key 已经记过账，就直接告诉调用方「已处理」，
			// 并发下的硬保证仍是流水表的唯一索引。
			used, err := hasIdemKey(ctx, tx, tid, idemScope+":")
			if err != nil {
				return err
			}
			if used {
				return response.Conflict("error.conflict").WithMsg("该请求已处理（幂等键命中），未重复记账")
			}
		}
		if action == docflow.ActionApprove && specOf(doc.DocType).Opening {
			if err := s.assertOpeningAllowed(ctx, tx, tid, &doc); err != nil {
				return err
			}
		}
		// 期间校验与状态转移都由 docflow.Apply 负责；事务句柄传进去，改状态与记账同生共死。
		if _, err := docflow.ApplyInTx(tx, ctx, s.guard, &StockDoc{}, int64(id), doc.Status, action,
			docflow.Options{TenantID: tid, DocDate: doc.DocDate.Time()}); err != nil {
			return err
		}
		switch action {
		case docflow.ActionApprove:
			return s.postDoc(ctx, tx, tid, &doc, idemScope, opts.Serials)
		case docflow.ActionFinish:
			if specOf(doc.DocType).Transfer {
				return s.receiveTransfer(ctx, tx, tid, &doc, idemScope)
			}
			return nil
		case docflow.ActionUnapprove, docflow.ActionReverse:
			return s.reverseDoc(ctx, tx, tid, &doc, idemScope)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetDoc(ctx, id, opts.Scope)
}

// postDoc 是「按明细记账」的驱动：一行明细可以产生一到两条流水（调拨两笔）。
//
// 成本单价的来源：
//   - 入库侧：明细填了 cost_micro 就用它，没填且有进价按进价，两者都没有则 0（赠品/无成本入库）；
//   - 出库侧：由计价方法决定，内核 applyMove 里算，算完把单价回写明细的 cost_micro，
//     这样审核完成后单据上显示的就是真实出库成本，报表不用再算一遍。
func (s *Service) postDoc(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, idemScope string, serials []SerialAssignment) error {
	spec := specOf(doc.DocType)
	var items []StockDocItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("stock: 查明细失败: %w", err)
	}
	if len(items) == 0 {
		return badReq("单据没有明细，不能审核")
	}
	gm, err := s.loadGoods(ctx, tx, collectGoods(items))
	if err != nil {
		return err
	}
	snByLine := map[idgen.ID][]string{}
	for _, a := range serials {
		snByLine[a.LineID] = a.SNs
	}

	var totalQty, totalAmount int64
	for i := range items {
		it := items[i]
		method := gm[it.GoodsID].CostMethod
		srcDelta := spec.deltaOf(it.QtyMilli, false)
		meta := s.metaOf(doc, &it, idemScope, "")

		cost := receiptCost(&it)
		mv := move{Key: stockKeyOf(tid, it.GoodsID, doc.WarehouseID, it.BatchID), Mode: modeForDelta(srcDelta),
			DeltaMilli: srcDelta, Method: method, InCostMicro: cost, Meta: meta}
		unit, amount, err := applyMove(ctx, tx, mv)
		if err != nil {
			return describeMoveError(err, doc, &it)
		}
		totalQty += srcDelta
		totalAmount += amount

		if spec.Transfer {
			// 调拨两阶段：审核只扣源仓并记一条在途，目标仓收货（finish）时才入库。
			// 目标仓单价沿用源仓算出的出库成本：货动了，价值也动了，但总价值不变。
			dstDelta := spec.deltaOf(it.QtyMilli, true)
			dstAmount := amountCentOf(dstDelta, unit)
			row := StockTransit{
				DocID: doc.ID, LineID: it.ID, GoodsID: it.GoodsID, BatchID: it.BatchID,
				FromWarehouseID: doc.WarehouseID, ToWarehouseID: doc.TargetWarehouseID,
				QtyMilli: dstDelta, UnitCostMicro: unit, AmountCent: dstAmount,
				Status: transitInTransit, OwnerID: doc.OwnerID, DeptID: doc.DeptID,
			}
			row.TenantID = idgen.ID(tid)
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("stock: 记在途失败: %w", err)
			}
			totalQty += dstDelta
			totalAmount += dstAmount
		}

		// 出库序列号：审核时才扫码，落库前先把数量与序列号对齐。
		if srcDelta < 0 {
			if err := s.issueSerials(ctx, tx, tid, doc, &it, unit, snByLine[it.ID]); err != nil {
				return err
			}
		} else if err := s.confirmInboundSerials(ctx, tx, tid, doc, &it); err != nil {
			return err
		}

		// 回写实际成本单价，单据上留下「这行出库成本是多少」的记录。
		if err := tx.WithContext(ctx).Model(&StockDocItem{}).Where("id = ?", int64(it.ID)).
			UpdateColumn("cost_micro", unit).Error; err != nil {
			return fmt.Errorf("stock: 回写成本失败: %w", err)
		}
	}
	// 审核时合计同样后端重算：草稿阶段用户改明细可能没带上最新合计。
	if err := tx.WithContext(ctx).Model(&StockDoc{}).Where("id = ?", int64(doc.ID)).
		Updates(map[string]any{"total_qty_milli": totalQty, "total_amount_cent": totalAmount}).Error; err != nil {
		return fmt.Errorf("stock: 回写合计失败: %w", err)
	}
	return nil
}

// reverseDoc 把一张已审核单据造成的库存与成本变化反向冲回。
//
// 做法是镜像流水：读出该单的全部流水，逐条写一条数量取反、单价沿用原值的反向流水。
// 于是「同一库存键的流水之和」始终等于台账变化 —— Σ流水 == 台账 这条不变式
// 不是靠事后修数维持，而是由「每一次库存变化都恰好留下一条可镜像的流水」构造出来的。
//
// 状态机已保证 reverse / unapprove 各自只能成功一次（已红冲的单据没有出边），
// 所以不会出现二次冲销把库存冲多。
func (s *Service) reverseDoc(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, idemScope string) error {
	// 未收货的调拨先取消在途；已收货的调拨在途行已是 received，靠镜像流水回退目标仓。
	if specOf(doc.DocType).Transfer {
		if err := tx.Model(&StockTransit{}).
			Where("tenant_id = ? AND doc_id = ? AND status = ?", tid, int64(doc.ID), transitInTransit).
			Update("status", transitCancelled).Error; err != nil {
			return fmt.Errorf("stock: 取消在途失败: %w", err)
		}
	}
	var rows []StockLedger
	if err := tx.Where("tenant_id = ? AND doc_id = ?", tid, int64(doc.ID)).Order("id ASC").Find(&rows).Error; err != nil {
		return fmt.Errorf("stock: 查待冲流水失败: %w", err)
	}
	if len(rows) == 0 {
		return nil // 这单还没记过账（例如只提交未审核），只改状态即可
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	lineIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		lineIDs = append(lineIDs, r.LineID)
	}
	var items []StockDocItem
	if len(lineIDs) > 0 {
		if err := tx.Where("id IN ?", idList(dedup(lineIDs))).Find(&items).Error; err != nil {
			return fmt.Errorf("stock: 查明细失败: %w", err)
		}
	}
	itemBy := map[idgen.ID]*StockDocItem{}
	for i := range items {
		itemBy[items[i].ID] = &items[i]
	}

	for i := len(rows) - 1; i >= 0; i-- { // 倒序冲回：后进先出地撤销，成本层退回原样
		r := rows[i]
		method := gm[r.GoodsID].CostMethod
		mode := modeReverseReceipt
		if r.QtyMilli < 0 {
			mode = modeReverseIssue
		}
		meta := moveMeta{
			DocType: r.DocType, DocID: r.DocID, DocCode: r.DocCode, LineID: r.LineID,
			OwnerID: r.OwnerID, DeptID: r.DeptID,
			OriginDocType: r.OriginDocType, OriginDocID: r.OriginDocID,
			DocDate: doc.DocDate.Time(),
			IdemKey: lineIdemKey(idemScope, r.LineID, "r"+strconv.FormatInt(int64(r.ID), 36)),
		}
		if idemScope == "" {
			meta.IdemKey = nil
		}
		mv := move{Key: stockKeyOf(tid, r.GoodsID, r.WarehouseID, r.BatchID), Mode: mode,
			DeltaMilli: -r.QtyMilli, Method: method, RevCostMicro: r.UnitCostMicro, Meta: meta}
		if _, _, err := applyMove(ctx, tx, mv); err != nil {
			return describeMoveError(err, doc, itemBy[r.LineID])
		}
	}
	// 序列号回到审核前的状态：入库单退回待入库登记，出库单退回在库。
	if err := s.reverseSerials(ctx, tx, tid, doc); err != nil {
		return err
	}
	return nil
}

// metaOf 组流水的单据归属。tag 用于调拨目标仓那一笔，避免与源仓那一笔的幂等键相同。
func (s *Service) metaOf(doc *StockDoc, it *StockDocItem, idemScope, tag string) moveMeta {
	return moveMeta{
		DocType: doc.DocType, DocID: doc.ID, DocCode: doc.Code, LineID: it.ID,
		OwnerID: doc.OwnerID, DeptID: doc.DeptID, LocationID: it.LocationID,
		OriginDocType: doc.OriginDocType, OriginDocID: doc.OriginDocID,
		DocDate: doc.DocDate.Time(),
		IdemKey: lineIdemKey(idemScope, it.ID, tag),
	}
}

// modeForDelta 由 delta 的正负决定内核模式：正数入库、负数出库。
func modeForDelta(delta int64) moveMode {
	if delta >= 0 {
		return modeReceipt
	}
	return modeIssue
}

// receiptCost 取入库成本单价：优先明细成本，其次进价，都没有就是 0（无成本入库）。
func receiptCost(it *StockDocItem) int64 {
	if it.CostMicro != 0 {
		return it.CostMicro
	}
	if it.UnitPriceMicro != 0 {
		return it.UnitPriceMicro
	}
	return 0
}

// describeMoveError 把内核错误包上单据上下文，让页面能指出是哪一行出问题。
func describeMoveError(err error, doc *StockDoc, it *StockDocItem) error {
	var re *response.Error
	if errors.As(err, &re) {
		return err // BadRequest/Conflict 这类已带用户可读文案，原样返回
	}
	line := ""
	if it != nil {
		line = fmt.Sprintf("，明细第 %d 行", it.LineNo)
	}
	switch {
	case errors.Is(err, errInsufficientStock):
		return response.Conflict("error.conflict").WithMsg("库存不足：单据 " + doc.Code + line)
	case errors.Is(err, errDuplicateIdem):
		return response.Conflict("error.conflict").WithMsg("重复提交：该请求已记账，单据 " + doc.Code)
	case errors.Is(err, errInsufficientLayers):
		return response.Conflict("error.conflict").WithMsg("成本层不足：单据 " + doc.Code + line)
	}
	return fmt.Errorf("stock: 单据 %s 记账失败%w", doc.Code, err)
}

// assertOpeningAllowed 保证期初单据只在开账前使用：
// 只要该 (商品, 仓库) 已经出现过非期初流水，就说明业务已开账，期初不再允许审核。
// 表结构里没有「开账标志」列，所以用流水本身来判断，不加列也不新建状态。
func (s *Service) assertOpeningAllowed(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc) error {
	var items []StockDocItem
	if err := tx.Where("doc_id = ?", int64(doc.ID)).Find(&items).Error; err != nil {
		return fmt.Errorf("stock: 查期初明细失败: %w", err)
	}
	goodsIDs := collectGoods(items)
	var n int64
	err := tx.WithContext(ctx).Model(&StockLedger{}).
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id IN ? AND doc_type <> ?", tid, int64(doc.WarehouseID), idList(goodsIDs), docOpening).
		Count(&n).Error
	if err != nil {
		return fmt.Errorf("stock: 查开账状态失败: %w", err)
	}
	if n > 0 {
		return response.Conflict("error.conflict").WithMsg("该仓库已发生非期初的库存业务，期初建账只能在开账前进行；请改用其他入库单或先红冲后续单据")
	}
	return nil
}

// collectGoods 取明细里的商品 ID（去重前交给 loadGoods）。
func collectGoods(items []StockDocItem) []idgen.ID {
	out := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		out = append(out, it.GoodsID)
	}
	return dedup(out)
}

// DocActions 返回某状态下可用的动作，供前端只渲染有效按钮。
func DocActions(status string) []string {
	return actionNames(status)
}

// trimSN 清理序列号输入：去空格、去空、按大小写原样保留（SN 本身区分大小写）。
func trimSN(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
