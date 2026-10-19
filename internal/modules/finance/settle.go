package finance

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 核销规则表：五种核销类型各自的「谁指向谁、方向必须是什么、要不要带收付款单」。
// 收在这里是为了让「预收冲应收不许拿预付账单来冲」这种口径只有一处定义。
type settleRule struct {
	billADir    string
	billBDir    string
	needPayment bool
	paymentDir  string
	samePartner bool
	label       string
}

var settleRules = map[string]settleRule{
	"recv_from_pay":    {billADir: dirReceivable, needPayment: true, paymentDir: dirReceivable, samePartner: true, label: "收款核销应收"},
	"pay_from_pay":     {billADir: dirPayable, needPayment: true, paymentDir: dirPayable, samePartner: true, label: "付款核销应付"},
	"adv_recv_to_recv": {billADir: dirReceivable, billBDir: dirAdvanceRecv, samePartner: true, label: "预收冲应收"},
	"adv_pay_to_pay":   {billADir: dirPayable, billBDir: dirAdvancePay, samePartner: true, label: "预付冲应付"},
	"recv_to_pay":      {billADir: dirReceivable, billBDir: dirPayable, samePartner: true, label: "应收冲应付"},
}

// settleableStatus 是允许被核销的账单/收付款状态：草稿没审核，不能进账。
// 名单取自 docflow.EffectiveStatuses —— 核销口径就是「已生效」，不再在本包抄一遍字面量。
var settleableStatus = docflow.StatusSet(docflow.EffectiveStatuses...)

// CreateSettle 落一条核销。支持部分核销：金额可以小于账单余额。
//
// 三件事必须同时成立，缺一条核销就成了假账：
//  1. 超额被拒（余额校验 + 条件更新下推到 SQL，并发下两个人不能核同一笔余额）；
//  2. 核销行与账单 settled_cent 同事务写入；
//  3. 核销日期与账单所属期间都要过结账闸。
func (s *Service) CreateSettle(ctx context.Context, ac Actor, f SettleForm) (*SettleView, error) {
	rule, ok := settleRules[trim(f.SettleType)]
	if !ok {
		return nil, badReq("核销类型取值应为 recv_from_pay / pay_from_pay / adv_recv_to_recv / adv_pay_to_pay / recv_to_pay，当前为 " + f.SettleType)
	}
	if f.AmountCent == 0 {
		return nil, badReq("核销金额不能为 0")
	}
	if f.BillAID == 0 {
		return nil, badReq("必须选择被核销的账单")
	}
	if rule.billBDir != "" && f.BillBID == 0 {
		return nil, badReq(rule.label + " 必须选择对冲的另一张账单")
	}
	if rule.needPayment && f.PaymentID == 0 {
		return nil, badReq(rule.label + " 必须选择收付款单")
	}
	if !rule.needPayment && f.PaymentID != 0 {
		return nil, badReq(rule.label + " 不应携带收付款单")
	}
	settleDate, err := parseDate(f.SettleDate, true)
	if err != nil {
		return nil, err
	}
	if err := s.ensureOpen(ctx, settleDate); err != nil {
		return nil, err
	}

	amount := f.AmountCent
	billA, err := s.pickBill(ctx, f.BillAID, ac.Scope)
	if err != nil {
		return nil, err
	}
	if billA.Direction != rule.billADir {
		return nil, badReq(rule.label + " 的第一张账单方向应为 " + rule.billADir + "，实际为 " + billA.Direction)
	}
	if !settleableStatus[billA.Status] {
		return nil, conflict("账单 " + billA.Code + " 未审核（状态 " + billA.Status + "），不能被核销")
	}
	if err := s.ensureOpen(ctx, billA.DocDate); err != nil {
		return nil, err
	}

	var billB *Bill
	if rule.billBDir != "" {
		billB, err = s.pickBill(ctx, f.BillBID, ac.Scope)
		if err != nil {
			return nil, err
		}
		if billB.Direction != rule.billBDir {
			return nil, badReq(rule.label + " 的对冲账单方向应为 " + rule.billBDir + "，实际为 " + billB.Direction)
		}
		if !settleableStatus[billB.Status] {
			return nil, conflict("账单 " + billB.Code + " 未审核（状态 " + billB.Status + "），不能被核销")
		}
		if err := s.ensureOpen(ctx, billB.DocDate); err != nil {
			return nil, err
		}
		if billA.ID == billB.ID {
			return nil, badReq("同一张账单不能自己冲自己")
		}
	}

	var pay *Payment
	if rule.needPayment {
		pay, err = s.pickPayment(ctx, f.PaymentID, ac.Scope)
		if err != nil {
			return nil, err
		}
		if pay.Direction != rule.paymentDir {
			return nil, badReq(rule.label + " 的收付款单方向应为 " + rule.paymentDir + "，实际为 " + pay.Direction)
		}
		if !settleableStatus[pay.Status] {
			return nil, conflict("收付款单 " + pay.Code + " 未审核（状态 " + pay.Status + "），不能被核销")
		}
		if err := s.ensureOpen(ctx, pay.DocDate); err != nil {
			return nil, err
		}
	}

	if rule.samePartner {
		if billB != nil && billA.PartnerID != billB.PartnerID {
			return nil, badReq(rule.label + " 要求两张账单属于同一往来单位")
		}
		if pay != nil && pay.PartnerID != billA.PartnerID {
			return nil, badReq(rule.label + " 要求收付款单与账单属于同一往来单位")
		}
	}

	row := Settle{
		SettleType: f.SettleType,
		BillAID:    billA.ID,
		PaymentID:  f.PaymentID,
		AmountCent: amount,
		SettleDate: settleDate,
		Period:     bizperiod.Key(settleDate),
		OwnerID:    ac.UserID,
		DeptID:     idgen.ID(s.deptID(ctx, ac.UserID)),
		Remark:     trim(f.Remark),
	}
	if billB != nil {
		row.BillBID = billB.ID
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if pay != nil {
			// 收款单上没有 settled_cent 冗余列，剩余额度靠 Σbiz_settle 实时算；
			// 并发下两个人各核一半会双双通过校验，所以先把这一行锁住再算。
			var locked Payment
			e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, "id = ?", int64(pay.ID)).Error
			if e != nil {
				return e
			}
			var sum int64
			e = tx.Model(&Settle{}).Where("payment_id = ?", int64(pay.ID)).
				Select("COALESCE(SUM(amount_cent),0)").Scan(&sum).Error
			if e != nil {
				return e
			}
			remaining := locked.AmountCent - sum
			if err := checkWithin(remaining, amount, "收付款单 "+locked.Code); err != nil {
				return err
			}
		}
		if err := checkWithin(billA.balance(), amount, "账单 "+billA.Code); err != nil {
			return err
		}
		if billB != nil {
			if err := checkWithin(billB.balance(), amount, "账单 "+billB.Code); err != nil {
				return err
			}
		}
		if e := tx.Create(&row).Error; e != nil {
			return e
		}
		if e := s.increaseSettled(tx, billA.ID, amount); e != nil {
			return e
		}
		if billB != nil {
			return s.increaseSettled(tx, billB.ID, amount)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	views, e := s.settleViews(ctx, []Settle{row})
	if e != nil || len(views) == 0 {
		return nil, e
	}
	return &views[0], nil
}

// checkWithin 是「核销额不许超过余额」的表达式：按余额符号同向比较，红字账单同样成立。
func checkWithin(balance, amount int64, what string) error {
	if balance == 0 {
		return badReq(what + " 已无余额可核销")
	}
	if (balance > 0) != (amount > 0) {
		return badReq(what + " 的核销方向与余额方向不一致")
	}
	over := false
	if balance > 0 {
		over = amount > balance
	} else {
		over = amount < balance
	}
	if over {
		return badReq(what + " 核销金额超过余额（余额 " + strconv64(balance) + " 分，本次 " + strconv64(amount) + " 分）")
	}
	return nil
}

// increaseSettled / decreaseSettled 是 settled_cent 的两个也是唯一的改动入口。
// 余额充足性写在 WHERE 里而不是先读后写：条件更新不命中就是被人抢先了，直接拒。
func (s *Service) increaseSettled(tx *gorm.DB, billID idgen.ID, amount int64) error {
	q := tx.Model(&Bill{}).Where("id = ?", int64(billID))
	if amount > 0 {
		q = q.Where("amount_cent - settled_cent >= ?", amount)
	} else {
		q = q.Where("amount_cent - settled_cent <= ?", amount)
	}
	res := q.Update("settled_cent", gorm.Expr("settled_cent + ?", amount))
	return settledResult(res, "核销金额超过账单余额")
}

func (s *Service) decreaseSettled(tx *gorm.DB, billID idgen.ID, amount int64) error {
	q := tx.Model(&Bill{}).Where("id = ?", int64(billID))
	if amount > 0 {
		q = q.Where("settled_cent >= ?", amount)
	} else {
		q = q.Where("settled_cent <= ?", amount)
	}
	res := q.Update("settled_cent", gorm.Expr("settled_cent - ?", amount))
	return settledResult(res, "反冲金额超过已核销额")
}

func settledResult(res *gorm.DB, msg string) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return conflict(msg + "，或单据状态已变动，请刷新后重试")
	}
	return nil
}

// ReverseSettle 反冲一条核销：写一条 amount_cent 为负、reversal_of 指向原行的核销，
// 并把两张账单的 settled_cent 退回去。原行不删——账目事实只能被冲销，不能被抹掉。
func (s *Service) ReverseSettle(ctx context.Context, ac Actor, id idgen.ID, settleDate *string, remark string) (*SettleView, error) {
	var orig Settle
	err := s.db.WithContext(ctx).Model(&Settle{}).Where("id = ?", int64(id)).First(&orig).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	if orig.ReversalOf != 0 {
		return nil, conflict("反冲行不能再被反冲")
	}
	var dup int64
	if err := s.db.WithContext(ctx).Model(&Settle{}).Where("reversal_of = ?", int64(id)).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, conflict("这条核销已经反冲过了")
	}
	date, err := parseDate(settleDate, true)
	if err != nil {
		return nil, err
	}
	if err := s.ensureOpen(ctx, date); err != nil {
		return nil, err
	}
	reverseDate := date
	deptID := s.deptID(ctx, ac.UserID)

	billIDs := []idgen.ID{orig.BillAID}
	if orig.BillBID != 0 {
		billIDs = append(billIDs, orig.BillBID)
	}
	// 反冲会把已封账期间的余额改回去，所以两张账单各自的期间也必须未结账；
	// 只校验反冲日期的期间是不够的。
	// 这一步必须在开事务之前做完：bizperiod 用的是连接池，事务里再取一条连接会在
	// 小池子（测试里是 MaxOpenConns(1)）上直接把自己锁死。
	for _, bid := range billIDs {
		var b Bill
		e := s.db.WithContext(ctx).First(&b, "id = ?", int64(bid)).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found").WithMsg("核销涉及的账单已不存在，无法反冲")
		}
		if e != nil {
			return nil, e
		}
		if e := s.ensureOpen(ctx, b.DocDate); e != nil {
			return nil, e
		}
	}
	rev := Settle{
		SettleType: orig.SettleType,
		BillAID:    orig.BillAID,
		BillBID:    orig.BillBID,
		PaymentID:  orig.PaymentID,
		AmountCent: -orig.AmountCent,
		SettleDate: reverseDate,
		Period:     bizperiod.Key(reverseDate),
		ReversalOf: orig.ID,
		OwnerID:    ac.UserID,
		DeptID:     idgen.ID(deptID),
		Remark:     trim(remark),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if orig.PaymentID != 0 {
			var locked Payment
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, "id = ?", int64(orig.PaymentID)).Error; e != nil {
				return e
			}
		}
		if e := tx.Create(&rev).Error; e != nil {
			return e
		}
		for _, bid := range billIDs {
			if e := s.decreaseSettled(tx, bid, orig.AmountCent); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	views, e := s.settleViews(ctx, []Settle{rev})
	if e != nil {
		return nil, e
	}
	return &views[0], nil
}

// ---- 核销行的查询与视图 ----

func (s *Service) ListSettles(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]SettleView, int64, error) {
	base := s.db.WithContext(ctx).Model(&Settle{})
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	if q.Partner != 0 {
		// 核销行上没有 partner_id：从账单侧筛，等价于「这个往来单位的核销」
		base = base.Where("bill_a_id IN (?) OR bill_b_id IN (?)",
			s.db.Session(&gorm.Session{NewDB: true}).Model(&Bill{}).Select("id").Where("partner_id = ?", int64(q.Partner)),
			s.db.Session(&gorm.Session{NewDB: true}).Model(&Bill{}).Select("id").Where("partner_id = ?", int64(q.Partner)))
	}
	base = between(base, "settle_date", q.From, q.To)
	base = scoped(base, sc, "owner_id").Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Settle
	err := base.Order("settle_date DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	views, err := s.settleViews(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	return views, total, nil
}

func (s *Service) settlesOfBill(ctx context.Context, id idgen.ID) ([]SettleView, error) {
	var rows []Settle
	err := s.db.WithContext(ctx).Model(&Settle{}).
		Where("bill_a_id = ? OR bill_b_id = ?", int64(id), int64(id)).
		Order("settle_date ASC, id ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return s.settleViews(ctx, rows)
}

func (s *Service) settlesOfPayment(ctx context.Context, id idgen.ID) ([]SettleView, error) {
	var rows []Settle
	err := s.db.WithContext(ctx).Model(&Settle{}).Where("payment_id = ?", int64(id)).
		Order("settle_date ASC, id ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return s.settleViews(ctx, rows)
}

func (s *Service) settleViews(ctx context.Context, rows []Settle) ([]SettleView, error) {
	if len(rows) == 0 {
		return []SettleView{}, nil
	}
	billIDs := make([]idgen.ID, 0, len(rows)*2)
	payIDs := make([]idgen.ID, 0, len(rows))
	for i := range rows {
		billIDs = append(billIDs, rows[i].BillAID, rows[i].BillBID)
		payIDs = append(payIDs, rows[i].PaymentID)
	}
	bc := s.billCodes(ctx, billIDs)
	pc := s.paymentCodes(ctx, payIDs)
	out := make([]SettleView, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = SettleView{
			ID: r.ID, SettleType: r.SettleType,
			BillAID: r.BillAID, BillACode: bc[int64(r.BillAID)],
			BillBID: r.BillBID, BillBCode: bc[int64(r.BillBID)],
			PaymentID: r.PaymentID, PaymentCode: pc[int64(r.PaymentID)],
			AmountCent: r.AmountCent, SettleDate: fmtDay(r.SettleDate), Period: r.Period,
			ReversalOf: r.ReversalOf, Remark: r.Remark, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (s *Service) billCodes(ctx context.Context, ids []idgen.ID) map[int64]string {
	out := map[int64]string{}
	key := uniqIDs(ids)
	if len(key) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Code string
	}
	if err := s.db.WithContext(ctx).Table("biz_bill").Select("id, code").
		Where("id IN ?", key).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Code
	}
	return out
}

func (s *Service) paymentCodes(ctx context.Context, ids []idgen.ID) map[int64]string {
	out := map[int64]string{}
	key := uniqIDs(ids)
	if len(key) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Code string
	}
	if err := s.db.WithContext(ctx).Table("biz_payment").Select("id, code").
		Where("id IN ?", key).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Code
	}
	return out
}

// pickBill / pickPayment：范围外与不存在的目标要区分开——
// 存在但看不见给 403（越权），压根没有给 404，两者都不透露对方的数据。
func (s *Service) pickBill(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*Bill, error) {
	var m Bill
	err := scoped(s.db.WithContext(ctx).Model(&Bill{}), sc, "owner_id").
		Where("id = ?", int64(id)).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		var n int64
		if e := s.db.WithContext(ctx).Model(&Bill{}).Where("id = ?", int64(id)).Count(&n).Error; e == nil && n > 0 {
			return nil, datascope.Forbidden("账单", 1)
		}
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Service) pickPayment(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*Payment, error) {
	var m Payment
	err := scoped(s.db.WithContext(ctx).Model(&Payment{}), sc, "owner_id").
		Where("id = ?", int64(id)).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		var n int64
		if e := s.db.WithContext(ctx).Model(&Payment{}).Where("id = ?", int64(id)).Count(&n).Error; e == nil && n > 0 {
			return nil, datascope.Forbidden("收付款单", 1)
		}
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}
