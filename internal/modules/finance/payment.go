package finance

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 收付款方式的取值来自冻结字典 biz_pay_method，本包不新增取值。
var payMethods = map[string]bool{
	"cash": true, "transfer": true, "note": true, "platform": true, "offset": true, "other": true,
}

func checkPayMethod(m string) error {
	if !payMethods[m] {
		return badReq("收付方式取值应为 cash / transfer / note / platform / offset / other，当前为 " + m)
	}
	return nil
}

func (s *Service) getPayment(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*Payment, error) {
	var m Payment
	tx := scoped(s.db.WithContext(ctx).Model(&Payment{}), sc, "owner_id")
	err := tx.Where("id = ?", int64(id)).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Service) ListPayments(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]PaymentView, int64, error) {
	base := s.db.WithContext(ctx).Model(&Payment{})
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	if q.Partner != 0 {
		base = base.Where("partner_id = ?", int64(q.Partner))
	}
	base = between(base, "doc_date", q.From, q.To)
	if kw := escapeLike(q.Keyword); kw != "" {
		base = base.Where("(code LIKE ?)", kw)
	}
	base = scoped(base, sc, "owner_id").Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Payment
	err := base.Order("doc_date DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	pids := make([]idgen.ID, 0, len(rows))
	uids := make([]idgen.ID, 0, len(rows))
	for i := range rows {
		pids = append(pids, rows[i].PartnerID)
		uids = append(uids, rows[i].OwnerID)
	}
	pn := s.partnerNames(ctx, pids)
	un := s.userNames(ctx, uids)
	out := make([]PaymentView, len(rows))
	for i := range rows {
		out[i] = s.paymentView(&rows[i], pn, un)
	}
	// 列表页也要显示「还剩多少可核销」，所以 settled 必须逐行给出；
	// 一条 GROUP BY 批量取回，避免 N+1。
	if len(rows) > 0 {
		sums, err := s.paymentSettledBatch(ctx, ids64(collectIDs(rows, func(p Payment) idgen.ID { return p.ID })))
		if err != nil {
			return nil, 0, err
		}
		for i := range out {
			out[i].SettledCent = sums[out[i].ID]
			out[i].RemainingCent = out[i].AmountCent - out[i].SettledCent
		}
	}
	return out, total, nil
}

func collectIDs(rows []Payment, pick func(Payment) idgen.ID) []idgen.ID {
	out := make([]idgen.ID, len(rows))
	for i := range rows {
		out[i] = pick(rows[i])
	}
	return out
}

func (s *Service) paymentSettledBatch(ctx context.Context, ids []int64) (map[idgen.ID]int64, error) {
	out := make(map[idgen.ID]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		PaymentID int64
		Sum       int64
	}
	err := s.db.WithContext(ctx).Model(&Settle{}).
		Select("payment_id, COALESCE(SUM(amount_cent),0) AS sum").
		Where("payment_id IN ?", ids).Group("payment_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[idgen.ID(r.PaymentID)] = r.Sum
	}
	return out, nil
}

func (s *Service) paymentView(r *Payment, pn, un map[int64]string) PaymentView {
	return PaymentView{
		ID: r.ID, Code: r.Code, DocDate: fmtDay(r.DocDate), Period: r.Period, Status: r.Status,
		OwnerID: r.OwnerID, OwnerName: un[int64(r.OwnerID)], DeptID: r.DeptID,
		PartnerID: r.PartnerID, PartnerName: pn[int64(r.PartnerID)],
		Direction: r.Direction, AmountCent: r.AmountCent, Method: r.Method, Account: r.Account,
		Actions: allowedActions(r.Status), Remark: r.Remark, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) GetPayment(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*PaymentView, error) {
	r, err := s.getPayment(ctx, id, sc)
	if err != nil {
		return nil, err
	}
	pn := s.partnerNames(ctx, []idgen.ID{r.PartnerID})
	un := s.userNames(ctx, []idgen.ID{r.OwnerID})
	v := s.paymentView(r, pn, un)
	settled, err := s.paymentSettled(ctx, id)
	if err != nil {
		return nil, err
	}
	v.SettledCent = settled
	v.RemainingCent = r.AmountCent - settled
	settles, err := s.settlesOfPayment(ctx, id)
	if err != nil {
		return nil, err
	}
	v.Settles = settles
	return &v, nil
}

func (s *Service) CreatePayment(ctx context.Context, ac Actor, f PaymentForm) (*PaymentView, error) {
	if f.PartnerID == 0 {
		return nil, badReq("必须选择往来单位")
	}
	if err := checkDirection(f.Direction); err != nil {
		return nil, err
	}
	if err := checkPayMethod(f.Method); err != nil {
		return nil, err
	}
	if f.AmountCent <= 0 {
		return nil, badReq("收付款金额必须大于 0")
	}
	docDate, err := parseDate(f.DocDate, true)
	if err != nil {
		return nil, err
	}
	if err := s.ensureOpen(ctx, docDate); err != nil {
		return nil, err
	}
	m := Payment{
		DocDate:         docDate,
		Status:          docflow.StatusDraft,
		OwnerID:         ac.UserID,
		DeptID:          idgen.ID(s.deptID(ctx, ac.UserID)),
		Period:          bizperiod.Key(docDate),
		PartnerID:       f.PartnerID,
		Direction:       f.Direction,
		AmountCent:      f.AmountCent,
		TotalAmountCent: f.AmountCent,
		Method:          f.Method,
		Account:         trim(f.Account),
		Remark:          trim(f.Remark),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		code, e := s.seq.NextInTx(tx, ctx, ac.TenantID, "payment", docDate)
		if e != nil {
			return e
		}
		m.Code = code
		return tx.Create(&m).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetPayment(ctx, m.ID, ac.Scope)
}

func (s *Service) UpdatePayment(ctx context.Context, ac Actor, id idgen.ID, f PaymentForm) (*PaymentView, error) {
	cur, err := s.getPayment(ctx, id, ac.Scope)
	if err != nil {
		return nil, err
	}
	if cur.Status != docflow.StatusDraft {
		return nil, conflict("只有草稿收付款单可以修改，当前状态 " + cur.Status)
	}
	if err := checkDirection(f.Direction); err != nil {
		return nil, err
	}
	if err := checkPayMethod(f.Method); err != nil {
		return nil, err
	}
	docDate, err := parseDate(f.DocDate, true)
	if err != nil {
		return nil, err
	}
	if f.AmountCent <= 0 {
		return nil, badReq("收付款金额必须大于 0")
	}
	if err := s.ensureOpen(ctx, cur.DocDate); err != nil {
		return nil, err
	}
	if !docDate.Equal(dayStart(cur.DocDate)) {
		if err := s.ensureOpen(ctx, docDate); err != nil {
			return nil, err
		}
	}
	settled, err := s.paymentSettled(ctx, id)
	if err != nil {
		return nil, err
	}
	if f.AmountCent < settled {
		return nil, badReq("修改后的金额低于已核销额，请先反冲核销")
	}
	upd := map[string]any{
		"doc_date": docDate, "period": bizperiod.Key(docDate), "partner_id": int64(f.PartnerID),
		"direction": f.Direction, "amount_cent": f.AmountCent, "total_amount_cent": f.AmountCent,
		"method": f.Method, "account": trim(f.Account), "remark": trim(f.Remark),
	}
	if err := s.db.WithContext(ctx).Model(&Payment{}).Where("id = ?", int64(id)).Updates(upd).Error; err != nil {
		return nil, err
	}
	return s.GetPayment(ctx, id, ac.Scope)
}

// DeletePayments 删草稿收款单；已被核销的拒删（biz_settle 指向它，删了核销就成了孤账）。
func (s *Service) DeletePayments(ctx context.Context, ac Actor, ids []idgen.ID) error {
	if len(ids) == 0 {
		return badReq("请选择要删除的收付款单")
	}
	var rows []Payment
	tx := scoped(s.db.WithContext(ctx).Model(&Payment{}), ac.Scope, "owner_id")
	if err := tx.Where("id IN ?", ids64(ids)).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return datascope.Forbidden("收付款单", len(ids)-len(rows))
	}
	sums, err := s.paymentSettledBatch(ctx, ids64(ids))
	if err != nil {
		return err
	}
	for i := range rows {
		if err := s.ensureOpen(ctx, rows[i].DocDate); err != nil {
			return err
		}
		if rows[i].Status != docflow.StatusDraft {
			return conflict("收付款单 " + rows[i].Code + " 不是草稿，不能删除")
		}
		if sums[rows[i].ID] != 0 {
			return conflict("收付款单 " + rows[i].Code + " 已有核销记录，请先反冲")
		}
	}
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Payment{}).Error
}
