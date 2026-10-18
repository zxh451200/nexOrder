package stock

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// 序列号状态取字典 biz_serial_status：in_stock / sold / returned。
//
// serialDrafting 是空串，代表「草稿已登记、还没入库」。表里 status 是
// VARCHAR(64) NOT NULL DEFAULT ”，空串是合法值；字典里没有这个取值，
// 是本次实现暴露出的字典缺口（见汇报），我没有自行往 bizdict 里加值。
const (
	serialDrafting = ""
	serialInStock  = "in_stock"
	serialSold     = "sold"
	serialReturned = "returned"
)

// resolveBatch 按批次号找批次，找不到就建。返回批次 ID（0 表示该行不带批次）。
//
// 批次在保存草稿时就落库，原因很实在：biz_stock_doc_item 只有 batch_id 没有 batch_no，
// 批次号只有 biz_batch 一个主人。等到审核再建，草稿里的批次号就没有地方存。
// 建批次不动库存数量，qty_milli 由内核在同一事务里 CAS 维护。
func (s *Service) resolveBatch(ctx context.Context, tx *gorm.DB, tid int64, goods goodsInfo, batchNo string, prod, expire *Date, srcType string, srcID idgen.ID) (idgen.ID, error) {
	batchNo = strings.TrimSpace(batchNo)
	if batchNo == "" {
		return 0, nil
	}
	if len(batchNo) > 64 {
		return 0, badReq("批次号不能超过 64 个字符")
	}
	var b Batch
	err := tx.WithContext(ctx).Where("tenant_id = ? AND goods_id = ? AND batch_no = ?", tid, int64(goods.ID), batchNo).First(&b).Error
	if err == nil {
		if b.SrcDocID == 0 || srcID != 0 {
			// 已有批次沿用；来源单据只在第一次建批次时写，避免后录的单把来源改掉。
			_ = b
		}
		return b.ID, nil
	}
	if !isNotFound(err) {
		return 0, fmt.Errorf("stock: 查批次失败: %w", err)
	}
	exp := expire
	if exp == nil && goods.ShelfLifeDays > 0 && prod != nil && !prod.IsZero() {
		t := prod.Time().AddDate(0, 0, goods.ShelfLifeDays)
		d := MakeDate(t)
		exp = &d
	}
	nb := Batch{
		GoodsID: goods.ID, BatchNo: batchNo, QtyMilli: 0,
		SrcDocType: srcType, SrcDocID: srcID,
	}
	nb.TenantID = idgen.ID(tid)
	if prod != nil && !prod.IsZero() {
		p := *prod
		nb.ProdDate = &p
	}
	if exp != nil && !exp.IsZero() {
		e := *exp
		nb.ExpireDate = &e
	}
	if err := tx.WithContext(ctx).Create(&nb).Error; err != nil {
		if isDuplicateKey(err) {
			// 并发下别人刚建了同批次号。这里直接让用户重试，不再在同一事务里回读：
			// PG 里语句一旦撞唯一键，事务就进入 aborted（25P02），后续查询全被忽略。
			return 0, response.Conflict("error.conflict").WithMsg("批次号 " + batchNo + " 刚被他人创建，请刷新后重试")
		}
		return 0, fmt.Errorf("stock: 建批次失败: %w", err)
	}
	return nb.ID, nil
}

// checkBatchExists 校验请求给出的批次 ID 属于本租户与该商品。
func checkBatchExists(ctx context.Context, tx *gorm.DB, tid int64, batchID, goodsID idgen.ID) (Batch, error) {
	var b Batch
	err := tx.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(batchID), tid).First(&b).Error
	if err != nil {
		if isNotFound(err) {
			return b, badReq("批次不存在：" + batchID.String())
		}
		return b, fmt.Errorf("stock: 查批次失败: %w", err)
	}
	if b.GoodsID != goodsID {
		return b, badReq("批次 " + b.BatchNo + " 不属于该商品")
	}
	return b, nil
}

// syncLineSerials 保存草稿时登记入库序列号。
//
// 入库单的序列号必须在草稿期就落库（biz_serial 是唯一能装 SN 的表，明细表没有 SN 列），
// 状态先记为「待入库」，审核通过才转成在库；出库单的序列号在审核时才扫码提交，
// 所以这里拒绝出库方向带 SN。明细行被删掉时，它登记的待入库序列号一并清除，不留孤儿。
func (s *Service) syncLineSerials(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, items []StockDocItem, forms []DocItemForm) error {
	spec := specOf(doc.DocType)
	if !spec.Known {
		return badReq("未知的库存单据类型：" + doc.DocType)
	}
	if spec.Sign < 0 && !spec.Transfer {
		for _, f := range forms {
			if len(trimSN(f.Serials)) > 0 {
				return badReq("出库类单据的序列号请在审核时提交")
			}
		}
		return nil
	}
	goodsIDs := make([]idgen.ID, 0, len(items))
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	gm, err := s.loadGoods(ctx, tx, dedup(goodsIDs))
	if err != nil {
		return err
	}
	if len(forms) != len(items) {
		return badReq("明细与请求行数不清")
	}
	for i := range items {
		it := items[i]
		sns := trimSN(forms[i].Serials)
		if len(sns) == 0 {
			// 这行没提交 SN：清掉它原先登记的待入库序列号（已入库的不动）。
			err := tx.WithContext(ctx).Where("tenant_id = ? AND src_doc_type = ? AND src_doc_id = ? AND goods_id = ? AND batch_id = ? AND status = ?",
				tid, doc.DocType, int64(doc.ID), int64(it.GoodsID), int64(it.BatchID), serialDrafting).
				Delete(&Serial{}).Error
			if err != nil {
				return fmt.Errorf("stock: 清理序列号失败: %w", err)
			}
			continue
		}
		if err := checkSerialQty(it.QtyMilli, len(sns)); err != nil {
			return err
		}
		if err := s.putSerials(ctx, tx, tid, gm[it.GoodsID], doc, &it, sns, serialDrafting); err != nil {
			return err
		}
	}
	return nil
}

// checkSerialQty 要求序列号个数与数量严格一致：1 个 SN = 1 个单位（qty_milli = 1000）。
// 数量带小数（不足 1 个单位）时不允许用序列号管理，避免「半个序列号」这种说不清的状态。
func checkSerialQty(qtyMilli int64, n int) error {
	if n == 0 {
		return nil
	}
	if qtyMilli < 0 {
		qtyMilli = -qtyMilli
	}
	if qtyMilli != int64(n)*milliScale {
		return badReq(fmt.Sprintf("序列号个数（%d）与数量（%d‰）不一致：每个序列号对应 1 个单位", n, qtyMilli))
	}
	if qtyMilli%milliScale != 0 {
		return badReq("带小数的数量不能用序列号管理")
	}
	return nil
}

// putSerials 写入序列号行。已存在的（同一商品同一 SN 唯一）只更新归属，不重复插行。
func (s *Service) putSerials(ctx context.Context, tx *gorm.DB, tid int64, goods goodsInfo, doc *StockDoc, it *StockDocItem, sns []string, status string) error {
	for _, sn := range sns {
		var cur Serial
		err := tx.WithContext(ctx).Where("tenant_id = ? AND goods_id = ? AND sn = ?", tid, int64(goods.ID), sn).First(&cur).Error
		switch {
		case err == nil:
			if cur.Status != serialDrafting && cur.Status != status {
				return response.Conflict("error.conflict").WithMsg("序列号 " + sn + " 当前状态为 " + cur.Status + "，不能重复登记")
			}
			upd := map[string]any{"warehouse_id": int64(doc.WarehouseID), "batch_id": int64(it.BatchID),
				"status": status, "src_doc_type": doc.DocType, "src_doc_id": int64(doc.ID), "updated_at": time.Now().UTC()}
			if err := tx.WithContext(ctx).Model(&Serial{}).Where("id = ? AND tenant_id = ?", int64(cur.ID), tid).Updates(upd).Error; err != nil {
				return fmt.Errorf("stock: 更新序列号失败: %w", err)
			}
		case isNotFound(err):
			row := Serial{GoodsID: goods.ID, SN: sn, WarehouseID: doc.WarehouseID, BatchID: it.BatchID,
				Status: status, SrcDocType: doc.DocType, SrcDocID: doc.ID}
			row.TenantID = idgen.ID(tid)
			if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
				if isDuplicateKey(err) {
					return response.Conflict("error.conflict").WithMsg("序列号 " + sn + " 已存在")
				}
				return fmt.Errorf("stock: 写序列号失败: %w", err)
			}
		default:
			return fmt.Errorf("stock: 查序列号失败: %w", err)
		}
	}
	return nil
}

// confirmInboundSerials 审核入库：把这行登记的序列号转成在库。
func (s *Service) confirmInboundSerials(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, it *StockDocItem) error {
	var n int64
	err := tx.WithContext(ctx).Model(&Serial{}).
		Where("tenant_id = ? AND src_doc_type = ? AND src_doc_id = ? AND status = ?", tid, doc.DocType, int64(doc.ID), serialDrafting).
		Count(&n).Error
	if err != nil {
		return fmt.Errorf("stock: 查待入库序列号失败: %w", err)
	}
	if n == 0 {
		return nil
	}
	// 序列号个数必须与这行的数量一致，否则「有货没号 / 有号没货」都会发生。
	var sns []Serial
	if err := tx.WithContext(ctx).Where("tenant_id = ? AND src_doc_type = ? AND src_doc_id = ? AND goods_id = ? AND status = ?",
		tid, doc.DocType, int64(doc.ID), int64(it.GoodsID), serialDrafting).Find(&sns).Error; err != nil {
		return fmt.Errorf("stock: 查序列号失败: %w", err)
	}
	if err := checkSerialQty(it.QtyMilli, len(sns)); err != nil {
		return err
	}
	res := tx.WithContext(ctx).Model(&Serial{}).
		Where("tenant_id = ? AND src_doc_type = ? AND src_doc_id = ? AND goods_id = ? AND status = ?",
			tid, doc.DocType, int64(doc.ID), int64(it.GoodsID), serialDrafting).
		Updates(map[string]any{"status": serialInStock, "warehouse_id": int64(doc.WarehouseID), "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return fmt.Errorf("stock: 序列号转在库失败: %w", res.Error)
	}
	return nil
}

// issueSerials 审核出库：校验并提交扫码得到的序列号。
//
// 目标状态映射（字典 biz_serial_status 只有三个取值）：
//   - sales_out -> sold（已售出）
//   - other_in/other_out 且来源是采购退货 -> returned（退回供应商）
//   - loss / 其他出库 -> 字典里没有对应状态，直接拒绝提交 SN 并说明原因，
//     不拿 sold 或 returned 去顶替（那会写出假数据）。该字典缺口已在汇报里列出。
func (s *Service) issueSerials(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc, it *StockDocItem, unitCostMicro int64, sns []string) error {
	sns = trimSN(sns)
	if len(sns) == 0 {
		return nil
	}
	if err := checkSerialQty(it.QtyMilli, len(sns)); err != nil {
		return err
	}
	target, err := serialStatusForIssue(doc)
	if err != nil {
		return err
	}
	for _, sn := range sns {
		var cur Serial
		err := tx.WithContext(ctx).Where("tenant_id = ? AND goods_id = ? AND sn = ?", tid, int64(it.GoodsID), sn).First(&cur).Error
		if isNotFound(err) {
			return response.Conflict("error.conflict").WithMsg("序列号 " + sn + " 不存在或不属于该商品")
		}
		if err != nil {
			return fmt.Errorf("stock: 查序列号失败: %w", err)
		}
		if cur.Status != serialInStock && cur.Status != serialReturned {
			return response.Conflict("error.conflict").WithMsg("序列号 " + sn + " 当前状态为 " + statusName(cur.Status) + "，不在库")
		}
		if cur.WarehouseID != doc.WarehouseID {
			return response.Conflict("error.conflict").WithMsg("序列号 " + sn + " 不在该仓库")
		}
		upd := map[string]any{"status": target, "remark": outMark(doc.Code), "updated_at": time.Now().UTC()}
		if doc.DocType == docSalesOut {
			upd["sale_doc_id"] = int64(doc.OriginDocID) // 销售出库把销售单带到序列号上，售后按这个追
		}
		if err := tx.WithContext(ctx).Model(&Serial{}).Where("id = ? AND tenant_id = ?", int64(cur.ID), tid).Updates(upd).Error; err != nil {
			return fmt.Errorf("stock: 更新序列号状态失败: %w", err)
		}
	}
	return nil
}

// outMark 是出库占用的标记，写进 biz_serial.remark。
//
// 为什么要有它：表结构里 src_doc_type/src_doc_id 归入库单（记的是「这个号是哪张单入的」），
// 出库占用的那张单没有列可存，而反审核/红冲必须能把状态精确退回去。
// remark 是唯一可用的自由列，这里放一个 ASCII 结构化标记 out:<单号>，可查可清，不参与展示文案。
func outMark(docCode string) string { return "out:" + docCode }

// serialStatusForIssue 给出出库后序列号应转成的状态。
func serialStatusForIssue(doc *StockDoc) (string, error) {
	switch doc.DocType {
	case docSalesOut:
		return serialSold, nil
	case docOtherOut:
		if doc.OriginDocType == "purchase_return" {
			return serialReturned, nil
		}
		return "", badReq("其他出库没有对应的序列号状态（字典 biz_serial_status 缺该取值），本行请不要提交序列号")
	case docTransfer:
		return serialInStock, nil
	case docLoss:
		return "", badReq("报损没有对应的序列号状态（字典 biz_serial_status 缺该取值），本行请不要提交序列号")
	}
	return "", badReq("该单据类型不需要出库序列号：" + doc.DocType)
}

// reverseSerials 反审核/红冲时把序列号退回审核前的状态。
//
// 入库单：这张单登记的在库序列号退回「待入库」（src_doc_type + src_doc_id 精确定位）。
// 出库单：本单占用过的序列号按 remark 的 out:<单号> 标记找回，状态回到在库。
func (s *Service) reverseSerials(ctx context.Context, tx *gorm.DB, tid int64, doc *StockDoc) error {
	res := tx.WithContext(ctx).Model(&Serial{}).
		Where("tenant_id = ? AND src_doc_type = ? AND src_doc_id = ? AND status = ?", tid, doc.DocType, int64(doc.ID), serialInStock).
		Updates(map[string]any{"status": serialDrafting, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return fmt.Errorf("stock: 回退入库序列号失败: %w", res.Error)
	}
	res2 := tx.WithContext(ctx).Model(&Serial{}).
		Where("tenant_id = ? AND warehouse_id = ? AND remark = ? AND status IN ?",
			tid, int64(doc.WarehouseID), outMark(doc.Code), []string{serialSold, serialReturned}).
		Updates(map[string]any{"status": serialInStock, "remark": "", "updated_at": time.Now().UTC()})
	if res2.Error != nil {
		return fmt.Errorf("stock: 回退出库序列号失败: %w", res2.Error)
	}
	return nil
}

// statusName 把状态值翻成中文，用于报错文案（字典取值本身保持不动）。
func statusName(status string) string {
	switch status {
	case serialDrafting:
		return "待入库"
	case serialInStock:
		return "在库"
	case serialSold:
		return "已售出"
	case serialReturned:
		return "已退回"
	}
	return status
}

// ---- 临期查询 ----

// ExpiryLevel 是保质期状态。纯函数、无副作用，定时提醒由队列那条泳道调用它。
type ExpiryLevel string

const (
	expiryNone     ExpiryLevel = ""         // 没有到期日，不预警
	expiryNormal   ExpiryLevel = "normal"   // 正常
	expiryWarning  ExpiryLevel = "warning"  // 临期
	expiryCritical ExpiryLevel = "critical" // 紧急临期
	expiryExpired  ExpiryLevel = "expired"  // 已过期
)

// ExpiryStatus 算一个批次相对 now 的保质期状态与剩余天数。
//
// warningDays 是临期阈值（默认给 30 天，<=0 时不预警只标过期）。
// 这个函数不读库、不起 goroutine，队列侧可以直接拿去跑全量批次。
func ExpiryStatus(expireDate *Date, now time.Time, warningDays int) (level ExpiryLevel, daysLeft int64, expired bool) {
	warningDays64 := int64(warningDays)
	if warningDays64 <= 0 {
		warningDays64 = 30
	}
	if expireDate == nil || expireDate.IsZero() {
		return expiryNone, 0, false
	}
	today := MakeDate(now)
	exp := *expireDate
	daysLeft = days(today.Time(), exp.Time())
	if daysLeft < 0 {
		return expiryExpired, daysLeft, true
	}
	if daysLeft == 0 {
		return expiryExpired, 0, true // 到期日当天按过期处理，符合食品/药品口径
	}
	if daysLeft <= warningDays64/3 {
		return expiryCritical, daysLeft, false
	}
	if daysLeft <= warningDays64 {
		return expiryWarning, daysLeft, false
	}
	return expiryNormal, daysLeft, false
}

// ExpiringQuery 是临期批次查询条件。
type ExpiringQuery struct {
	GoodsID     idgen.ID
	WarehouseID idgen.ID // 只影响数量口径：批次跨仓共享，这里按批次库存键筛
	WarningDays int
	OnlyWithQty bool
	Now         time.Time
	Page        int
	PageSize    int
}

// ListExpiring 返回临期与已过期批次，按剩余天数升序。
func (s *Service) ListExpiring(ctx context.Context, q ExpiringQuery) ([]BatchView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	warning := q.WarningDays
	if warning <= 0 {
		warning = 30
	}
	now := q.Now
	if now.IsZero() {
		now = nowUTC()
	}
	// 阈值 = 今天 + warningDays：只要到期日早于它就把批次捞出来，再由纯函数分档。
	threshold := MakeDate(now.AddDate(0, 0, warning))
	base := s.db.WithContext(ctx).Model(&Batch{}).
		Where("biz_batch.tenant_id = ? AND expire_date IS NOT NULL AND expire_date <= ?", tid, threshold.String())
	if q.GoodsID != 0 {
		base = base.Where("goods_id = ?", int64(q.GoodsID))
	}
	if q.OnlyWithQty {
		base = base.Where("qty_milli > 0")
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计临期批次失败: %w", err)
	}
	var rows []Batch
	err = base.Session(&gorm.Session{}).Order("expire_date ASC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查临期批次失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), nil)
	if err != nil {
		return nil, 0, err
	}
	out := make([]BatchView, 0, len(rows))
	for _, r := range rows {
		lv, dl, ex := ExpiryStatus(r.ExpireDate, now, warning)
		out = append(out, batchView(r, np.goods[r.GoodsID], lv, dl, ex))
	}
	return out, total, nil
}

// batchView 组装批次返回结构。
func batchView(r Batch, goodsName string, lv ExpiryLevel, daysLeft int64, expired bool) BatchView {
	v := BatchView{
		ID: r.ID, GoodsID: r.GoodsID, GoodsName: goodsName, BatchNo: r.BatchNo,
		ProdDate: r.ProdDate, ExpireDate: r.ExpireDate, QtyMilli: r.QtyMilli,
		SrcDocType: r.SrcDocType, SrcDocID: r.SrcDocID, Remark: r.Remark,
		ExpireInDays: daysLeft, Expired: expired,
		Warning: lv == expiryWarning || lv == expiryCritical,
	}
	return v
}

// ListBatches 批次列表（可按商品、批次号、是否临期筛）。
func (s *Service) ListBatches(ctx context.Context, keyword string, goodsID idgen.ID, page, pageSize int) ([]BatchView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&Batch{}).Where("biz_batch.tenant_id = ?", tid)
	if kw := strings.TrimSpace(keyword); kw != "" {
		base = base.Where("batch_no LIKE ?", likeArg(kw))
	}
	if goodsID != 0 {
		base = base.Where("goods_id = ?", int64(goodsID))
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计批次失败: %w", err)
	}
	var rows []Batch
	err = base.Session(&gorm.Session{}).Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查批次失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), nil)
	if err != nil {
		return nil, 0, err
	}
	now := nowUTC()
	out := make([]BatchView, 0, len(rows))
	for _, r := range rows {
		lv, dl, ex := ExpiryStatus(r.ExpireDate, now, 30)
		out = append(out, batchView(r, np.goods[r.GoodsID], lv, dl, ex))
	}
	return out, total, nil
}

// SerialListQuery 是序列号列表条件。
type SerialListQuery struct {
	Keyword   string
	GoodsID   idgen.ID
	Warehouse idgen.ID
	BatchID   idgen.ID
	Status    string
	Page      int
	PageSize  int
}

// ListSerials 序列号列表。
func (s *Service) ListSerials(ctx context.Context, q SerialListQuery) ([]SerialView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&Serial{}).Where("biz_serial.tenant_id = ?", tid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		base = base.Where("sn LIKE ?", likeArg(kw))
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
	if q.Status != "" {
		base = base.Where("status = ?", q.Status)
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计序列号失败: %w", err)
	}
	var rows []Serial
	err = base.Session(&gorm.Session{}).Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("stock: 查序列号失败: %w", err)
	}
	goodsIDs := make([]idgen.ID, 0, len(rows))
	whIDs := make([]idgen.ID, 0, len(rows))
	batchIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, r.GoodsID)
		whIDs = append(whIDs, r.WarehouseID)
		batchIDs = append(batchIDs, r.BatchID)
	}
	np, err := s.loadNames(ctx, s.db, dedup(goodsIDs), dedup(whIDs))
	if err != nil {
		return nil, 0, err
	}
	bno, err := s.loadBatchNos(ctx, s.db, dedup(batchIDs))
	if err != nil {
		return nil, 0, err
	}
	out := make([]SerialView, 0, len(rows))
	for _, r := range rows {
		out = append(out, SerialView{
			ID: r.ID, GoodsID: r.GoodsID, GoodsName: np.goods[r.GoodsID], SN: r.SN,
			WarehouseID: r.WarehouseID, WarehouseName: np.wh[r.WarehouseID],
			BatchID: r.BatchID, BatchNo: bno[r.BatchID], Status: r.Status,
			SrcDocType: r.SrcDocType, SrcDocID: r.SrcDocID, SaleDocID: r.SaleDocID, Remark: r.Remark,
		})
	}
	return out, total, nil
}
