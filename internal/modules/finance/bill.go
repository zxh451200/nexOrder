package finance

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// Actor 是一次写入的操作者。Scope 由 handler 按令牌解析（数据范围），
// 服务层不接受「没有范围」的写法：读接口同样必须带范围，否则越权的单据会进合计。
type Actor struct {
	UserID   idgen.ID
	TenantID int64
	Scope    *datascope.Scope
}

// deptID 取操作者所属部门，落到单据的 dept_id 上，让「本部门及以下」范围将来能按部门裁剪。
func (s *Service) deptID(ctx context.Context, userID idgen.ID) int64 {
	if userID == 0 {
		return 0
	}
	var v struct{ DeptID int64 }
	if err := s.db.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND deleted_at IS NULL", int64(userID)).Scan(&v).Error; err != nil {
		return 0
	}
	return v.DeptID
}

// 往来方向的四个取值与字典 biz_finance_direction 一一对应（dict_sync 测试守着两边不许分叉）。
// 归侧、符号、SQL 里的反向判定都从这一组常量派生：本文件之外不再出现方向字面量。
const (
	dirReceivable  = "receivable"
	dirPayable     = "payable"
	dirAdvanceRecv = "advance_recv"
	dirAdvancePay  = "advance_pay"
)

var directions = map[string]bool{
	dirReceivable: true, dirPayable: true, dirAdvanceRecv: true, dirAdvancePay: true,
}

// recvFamily / payFamily：应收侧与应付侧各自包含的两个方向。预收挂在应收侧、预付挂在应付侧，
// 它们是同一种往来的反向占用，所以账龄与对账单归到同一张表里算。
var (
	recvFamily = []string{dirReceivable, dirAdvanceRecv}
	payFamily  = []string{dirPayable, dirAdvancePay}
	// advanceDirections 是「反向占用」的两个方向：Go 侧算符号、SQL 侧算未核销余额必须用同一份名单，
	// 否则账龄合计与「未核销余额」会给出两个答案。
	advanceDirections = []string{dirAdvanceRecv, dirAdvancePay}
)

// inFamily 判断方向属于哪一侧（返回 "recv" / "pay"，都不属于则返回空串）。
func familyOf(direction string) string {
	for _, d := range recvFamily {
		if d == direction {
			return "recv"
		}
	}
	for _, d := range payFamily {
		if d == direction {
			return "pay"
		}
	}
	return ""
}

// isAdvance 报告方向是不是预收/预付这种反向占用。
func isAdvance(direction string) bool {
	for _, d := range advanceDirections {
		if d == direction {
			return true
		}
	}
	return false
}

func checkDirection(d string) error {
	if !directions[d] {
		return badReq("往来方向取值应为 receivable / payable / advance_recv / advance_pay，当前为 " + d)
	}
	return nil
}

// ---- 账单 ----

func (s *Service) billQuery(ctx context.Context, q ListQuery, sc *datascope.Scope) *gorm.DB {
	tx := s.db.WithContext(ctx).Model(&Bill{})
	for col, v := range q.Filters {
		tx = tx.Where(col+" = ?", v)
	}
	if q.Partner != 0 {
		tx = tx.Where("partner_id = ?", int64(q.Partner))
	}
	tx = between(tx, "doc_date", q.From, q.To)
	if kw := escapeLike(q.Keyword); kw != "" {
		tx = tx.Where("(code LIKE ?)", kw)
	}
	return scoped(tx, sc, "owner_id")
}

// ListBills 分页列表。settled_cent 直接读表，但视图上的 balanceCent 由它算出，
// 前端不需要知道冗余列的存在也不会算错。
func (s *Service) ListBills(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]BillView, int64, error) {
	base := s.billQuery(ctx, q, sc).Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Bill
	err := base.Order("doc_date DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return s.billViews(ctx, rows), total, nil
}

func (s *Service) billViews(ctx context.Context, rows []Bill) []BillView {
	pids := make([]idgen.ID, 0, len(rows))
	uids := make([]idgen.ID, 0, len(rows))
	origins := map[string][]int64{}
	for i := range rows {
		pids = append(pids, rows[i].PartnerID)
		uids = append(uids, rows[i].OwnerID)
		if t := originTable(rows[i].OriginDocType); t != "" && rows[i].OriginDocID != 0 {
			origins[t] = append(origins[t], int64(rows[i].OriginDocID))
		}
	}
	pn := s.partnerNames(ctx, pids)
	un := s.userNames(ctx, uids)
	oc := s.originCodes(ctx, origins)
	out := make([]BillView, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = s.billView(r, pn, un, oc)
	}
	return out
}

func (s *Service) billView(r *Bill, pn, un map[int64]string, oc map[string]string) BillView {
	v := BillView{
		ID: r.ID, Code: r.Code, DocDate: fmtDay(r.DocDate), Period: r.Period, Status: r.Status,
		OwnerID: r.OwnerID, OwnerName: un[int64(r.OwnerID)], DeptID: r.DeptID,
		PartnerID: r.PartnerID, PartnerName: pn[int64(r.PartnerID)],
		Direction: r.Direction, Currency: r.Currency,
		AmountCent: r.AmountCent, SettledCent: r.SettledCent, BalanceCent: r.balance(),
		DueDate: fmtDayPtr(r.DueDate), IsOpening: r.IsOpening,
		OriginDocType: r.OriginDocType, OriginDocID: r.OriginDocID,
		TotalAmountCent: r.TotalAmountCent, TotalQtyMilli: r.TotalQtyMilli,
		Remark: r.Remark, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if v.OriginDocID != 0 {
		v.OriginCode = oc[originTable(r.OriginDocType)+":"+idstr(r.OriginDocID)]
	}
	v.Actions = allowedActions(r.Status)
	return v
}

func idstr(id idgen.ID) string { return strconv64(int64(id)) }

// GetBill 详情：带明细行与全部核销行（含反冲），核销界面按 balanceCent 显示余额。
func (s *Service) GetBill(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*BillView, error) {
	r, err := s.getBill(ctx, id, sc)
	if err != nil {
		return nil, err
	}
	pn := s.partnerNames(ctx, []idgen.ID{r.PartnerID})
	un := s.userNames(ctx, []idgen.ID{r.OwnerID})
	oc := s.originCodes(ctx, map[string][]int64{})
	if t := originTable(r.OriginDocType); t != "" && r.OriginDocID != 0 {
		oc = s.originCodes(ctx, map[string][]int64{t: {int64(r.OriginDocID)}})
	}
	v := s.billView(r, pn, un, oc)
	var items []BillItem
	if err := s.db.WithContext(ctx).Where("doc_id = ?", int64(id)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	v.Items = make([]BillItemView, len(items))
	for i := range items {
		it := &items[i]
		v.Items[i] = BillItemView{
			ID: it.ID, LineNo: it.LineNo, GoodsID: it.GoodsID, SkuID: it.SkuID, Uom: it.Uom,
			QtyMilli: it.QtyMilli, UnitPriceMicro: it.UnitPriceMicro, AmountCent: it.AmountCent,
			DiscountCent: it.DiscountCent, TaxRateMicro: it.TaxRateMicro, TaxCent: it.TaxCent,
			TotalCent: addCents(it.AmountCent, -it.DiscountCent, it.TaxCent), Remark: it.Remark,
		}
	}
	settles, err := s.settlesOfBill(ctx, id)
	if err != nil {
		return nil, err
	}
	v.Settles = settles
	return &v, nil
}

func (s *Service) getBill(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*Bill, error) {
	var m Bill
	tx := scoped(s.db.WithContext(ctx).Model(&Bill{}), sc, "owner_id")
	err := tx.Where("id = ?", int64(id)).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// CreateBill 手工建账单（期初、预收、预付、其他往来都走这里）。
func (s *Service) CreateBill(ctx context.Context, ac Actor, f BillForm) (*BillView, error) {
	if err := checkDirection(f.Direction); err != nil {
		return nil, err
	}
	if f.PartnerID == 0 {
		return nil, badReq("必须选择往来单位")
	}
	if f.AmountCent == 0 {
		return nil, badReq("账单金额不能为 0")
	}
	docDate, err := parseDate(f.DocDate, true)
	if err != nil {
		return nil, err
	}
	dueDate, err := parseDate(f.DueDate, false)
	if err != nil {
		return nil, err
	}
	if err := s.ensureOpen(ctx, docDate); err != nil {
		return nil, err
	}
	currency := upper3(f.Currency)
	m := Bill{
		Code:       "",
		DocDate:    docDate,
		Status:     docflow.StatusDraft,
		OwnerID:    ac.UserID,
		DeptID:     idgen.ID(s.deptID(ctx, ac.UserID)),
		Period:     bizperiod.Key(docDate),
		PartnerID:  f.PartnerID,
		Direction:  f.Direction,
		DueDate:    datePtr(dueDate),
		Currency:   currency,
		AmountCent: f.AmountCent,
		IsOpening:  f.IsOpening,
		Remark:     trim(f.Remark),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		code, e := s.seq.NextInTx(tx, ctx, ac.TenantID, "bill", docDate)
		if e != nil {
			return e
		}
		m.Code = code
		if e := tx.Create(&m).Error; e != nil {
			return e
		}
		return s.replaceItems(tx, ctx, ac.TenantID, m.ID, docDate, f.Items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetBill(ctx, m.ID, ac.Scope)
}

// UpdateBill 只允许改草稿单，且改动后的金额不能低于已核销额（否则 settled_cent > amount_cent，账就歪了）。
func (s *Service) UpdateBill(ctx context.Context, ac Actor, id idgen.ID, f BillForm) (*BillView, error) {
	cur, err := s.getBill(ctx, id, ac.Scope)
	if err != nil {
		return nil, err
	}
	if cur.Status != docflow.StatusDraft {
		return nil, conflict("只有草稿账单可以修改，当前状态 " + cur.Status)
	}
	if err := checkDirection(f.Direction); err != nil {
		return nil, err
	}
	docDate, err := parseDate(f.DocDate, true)
	if err != nil {
		return nil, err
	}
	dueDate, err := parseDate(f.DueDate, false)
	if err != nil {
		return nil, err
	}
	if err := s.ensureOpen(ctx, cur.DocDate); err != nil {
		return nil, err
	}
	if !docDate.Equal(dayStart(cur.DocDate)) {
		if err := s.ensureOpen(ctx, docDate); err != nil {
			return nil, err
		}
	}
	if f.AmountCent == 0 {
		return nil, badReq("账单金额不能为 0")
	}
	if f.AmountCent < cur.SettledCent {
		return nil, badReq("修改后的金额低于已核销额，请先反冲核销")
	}
	upd := map[string]any{
		"doc_date": docDate, "period": bizperiod.Key(docDate), "partner_id": int64(f.PartnerID),
		"direction": f.Direction, "currency": upper3(f.Currency), "amount_cent": f.AmountCent,
		"due_date": datePtr(dueDate), "is_opening": f.IsOpening, "remark": trim(f.Remark),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&Bill{}).Where("id = ?", int64(id)).Updates(upd).Error; e != nil {
			return e
		}
		return s.replaceItems(tx, ctx, ac.TenantID, id, docDate, f.Items)
	})
	if err != nil {
		return nil, err
	}
	return s.GetBill(ctx, id, ac.Scope)
}

// replaceItems 重写明细行并重算合计。明细行随主单生死（表上没有软删列），整批替换最省事也不会留孤行。
func (s *Service) replaceItems(tx *gorm.DB, ctx context.Context, tenantID int64, billID idgen.ID, docDate time.Time, items []BillItemForm) error {
	if err := tx.Where("doc_id = ?", int64(billID)).Delete(&BillItem{}).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	var qty, sum int64
	rows := make([]BillItem, 0, len(items))
	for i, it := range items {
		lineNo := it.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		amount := it.AmountCent
		if amount == 0 {
			amount = amountFromLine(it.UnitPriceMicro, it.QtyMilli)
		}
		tax := it.TaxCent
		if tax == 0 && it.TaxRateMicro != 0 {
			tax = taxCent(addCents(amount, -it.DiscountCent), it.TaxRateMicro)
		}
		rows = append(rows, BillItem{
			TenantModel:    databaseTenant(tenantID),
			DocID:          billID,
			LineNo:         lineNo,
			GoodsID:        it.GoodsID,
			SkuID:          it.SkuID,
			Uom:            trim(it.Uom),
			QtyMilli:       it.QtyMilli,
			UnitPriceMicro: it.UnitPriceMicro,
			AmountCent:     amount,
			DiscountCent:   it.DiscountCent,
			TaxRateMicro:   it.TaxRateMicro,
			TaxCent:        tax,
			Remark:         trim(it.Remark),
		})
		qty += it.QtyMilli
		sum = addCents(sum, amount, -it.DiscountCent, tax)
	}
	if err := tx.Create(&rows).Error; err != nil {
		return err
	}
	return tx.Model(&Bill{}).Where("id = ?", int64(billID)).
		Updates(map[string]any{"total_qty_milli": qty, "total_amount_cent": sum}).Error
}

// DeleteBills 软删账单。已有核销的账单不许删：删了核销行就指向一张不存在的账单，Σsettle 与余额再也对不上。
func (s *Service) DeleteBills(ctx context.Context, ac Actor, ids []idgen.ID) error {
	if len(ids) == 0 {
		return badReq("请选择要删除的账单")
	}
	var rows []Bill
	tx := scoped(s.db.WithContext(ctx).Model(&Bill{}), ac.Scope, "owner_id")
	if err := tx.Where("id IN ?", ids64(ids)).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return datascope.Forbidden("账单", len(ids)-len(rows))
	}
	for i := range rows {
		// 期间闸先于状态判断：封账之后的任何写入理由都只剩「期间已结账」，
		// 不该被其它业务错误盖住（否则 403 会变成 409，审计与前端都判不出来）。
		if err := s.ensureOpen(ctx, rows[i].DocDate); err != nil {
			return err
		}
		if rows[i].Status != docflow.StatusDraft {
			return conflict("账单 " + rows[i].Code + " 不是草稿，不能删除")
		}
		has, err := s.hasSettles(ctx, rows[i].ID)
		if err != nil {
			return err
		}
		if has {
			return conflict("账单 " + rows[i].Code + " 已有核销记录，请先反冲")
		}
	}
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Bill{}).Error
}
