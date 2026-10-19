package finance

import (
	"context"
	"sort"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/pkg/idgen"
)

// 账龄分档口径（按到期日 due_date 相对截止日的逾期天数）：
//
//	未到期 / 1-30 / 31-60 / 61-90 / 90 以上
//
// 没有到期日的账单按「未到期」处理：宁可少报逾期，也不把没约定账期的往来催成坏账。
const (
	bucketNotDue = "not_due"
	bucket1To30  = "1_30"
	bucket31To60 = "31_60"
	bucket61To90 = "61_90"
	bucketOver90 = "over_90"
)

// agingBucket 纯函数：分档规则收在这里，便于无库测试。
func agingBucket(due *time.Time, asOf time.Time) string {
	if due == nil {
		return bucketNotDue
	}
	d := daysBetween(*due, asOf)
	switch {
	case d <= 0:
		return bucketNotDue
	case d <= 30:
		return bucket1To30
	case d <= 60:
		return bucket31To60
	case d <= 90:
		return bucket61To90
	default:
		return bucketOver90
	}
}

// openDirectionFamily 把四种方向归到两张往来表：应收侧（应收+预收）与应付侧（应付+预付）。
func familyOf(direction string) string {
	switch direction {
	case "receivable", "advance_recv":
		return "recv"
	case "payable", "advance_pay":
		return "pay"
	}
	return ""
}

// agingSign 决定一笔余额在账龄表里算「欠我」还是「我欠」：
// 应收/应付的余额是债权/债务，预收/预付是它的反向占用，所以符号相反。
func agingSign(direction string) int64 {
	switch direction {
	case "advance_recv", "advance_pay":
		return -1
	}
	return 1
}

// Aging 账龄表。
//
// 顺序必须是「先按数据范围裁剪，再聚合」：把 scope 条件放到聚合之后再过滤，
// 受限操作者看到的合计里仍然含无权单据的金额，等于把别人家的应收报进自己的表。
// 所以范围条件写在 WHERE 上（SQL 层裁剪），分档在 Go 里做（两个引擎的 DATEDIFF 写法不同）。
func (s *Service) Aging(ctx context.Context, q ListQuery, sc *datascope.Scope) (*AgingView, error) {
	asOf := time.Now().UTC()
	if q.AsOf != nil {
		asOf = dayStart(*q.AsOf)
	}
	tx := s.db.WithContext(ctx).Model(&Bill{}).
		Select("partner_id, direction, amount_cent, settled_cent, due_date").
		Where("status IN ?", []string{"approved", "done", "partially_done"}).
		Where("amount_cent <> settled_cent") // 已核销完的账单不进账龄
	if q.Partner != 0 {
		tx = tx.Where("partner_id = ?", int64(q.Partner))
	}
	if q.Filters["direction"] != nil {
		tx = tx.Where("direction = ?", q.Filters["direction"])
	}
	if q.Family != "" {
		tx = tx.Where("direction IN ?", familyDirections(q.Family))
	}
	// 注意：这里不按 due_date 过滤。截止日只用于分档，
	// 拿它当筛选条件会把「未到期」那一档整个筛掉，账龄表就少了一列。
	tx = scoped(tx, sc, "owner_id")

	var rows []struct {
		PartnerID   int64
		Direction   string
		AmountCent  int64
		SettledCent int64
		DueDate     *time.Time
	}
	if err := tx.Find(&rows).Error; err != nil {
		return nil, err
	}

	type aggKey struct {
		PartnerID int64
		Direction string
	}
	acc := map[aggKey]*AgingRowView{}
	order := make([]aggKey, 0, len(rows))
	total := AgingRowView{}
	for _, r := range rows {
		bal := (r.AmountCent - r.SettledCent) * agingSign(r.Direction)
		if bal == 0 {
			continue
		}
		k := aggKey{r.PartnerID, r.Direction}
		row := acc[k]
		if row == nil {
			row = &AgingRowView{PartnerID: idgen.ID(r.PartnerID), Direction: r.Direction}
			acc[k] = row
			order = append(order, k)
		}
		row.add(agingBucket(r.DueDate, asOf), bal)
		total.add(agingBucket(r.DueDate, asOf), bal)
		total.BillCount += 1
	}
	ids := make([]idgen.ID, 0, len(order))
	for _, k := range order {
		ids = append(ids, idgen.ID(k.PartnerID))
	}
	names := s.partnerNames(ctx, ids)
	out := make([]AgingRowView, 0, len(order))
	for _, k := range order {
		v := *acc[k]
		v.PartnerName = names[k.PartnerID]
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalCent != out[j].TotalCent {
			return out[i].TotalCent > out[j].TotalCent
		}
		return out[i].PartnerName < out[j].PartnerName
	})
	return &AgingView{AsOf: fmtDay(asOf), Rows: out, Total: total}, nil
}

func (r *AgingRowView) add(bucket string, cent int64) {
	switch bucket {
	case bucketNotDue:
		r.NotDueCent += cent
	case bucket1To30:
		r.D1To30Cent += cent
	case bucket31To60:
		r.D31To60Cent += cent
	case bucket61To90:
		r.D61To90Cent += cent
	case bucketOver90:
		r.Over90Cent += cent
	}
	r.TotalCent += cent
	r.BillCount++
}

func familyDirections(family string) []string {
	switch family {
	case "recv":
		return []string{"receivable", "advance_recv"}
	case "pay":
		return []string{"payable", "advance_pay"}
	}
	return nil
}

// Statement 往来对账单：某往来单位在期间内的发生额与余额。
//
// 流水口径：
//   - 账单：应收/应付按 +发生额计入「增加」，预收/预付是反向占用，计入「减少」；
//   - 收付款：收款/付款减少本方往来余额（预收、预付同样按方向归入一侧）；
//   - 核销：只表达勾对关系，不改变往来总额，作为备注行给出（反冲行为负数）。
//
// 期末余额 = 期初 + Σ流水；另外单独给出「未核销余额」（Σ账单余额），
// 两者不是一回事：前者是往来总额，后者是还没勾对的部分。
func (s *Service) Statement(ctx context.Context, q ListQuery, sc *datascope.Scope) (*StatementView, error) {
	if q.Partner == 0 {
		return nil, badReq("请选择往来单位")
	}
	if q.Family == "" {
		q.Family = "recv"
	}
	dirs := familyDirections(q.Family)
	if len(dirs) == 0 {
		return nil, badReq("对账单口径应为 recv（应收侧）或 pay（应付侧）")
	}
	from := dayStart(time.Now().UTC().AddDate(0, -1, 0))
	to := dayStart(time.Now().UTC())
	if q.From != nil {
		from = dayStart(*q.From)
	}
	if q.To != nil {
		to = dayStart(*q.To)
	}
	if to.Before(from) {
		return nil, badReq("结束日期不能早于开始日期")
	}

	billRows, err := s.statementBills(ctx, q.Partner, dirs, sc, &from, nil)
	if err != nil {
		return nil, err
	}
	openingBills, err := s.statementBills(ctx, q.Partner, dirs, sc, nil, &from)
	if err != nil {
		return nil, err
	}
	payRows, err := s.statementPayments(ctx, q.Partner, dirs, sc, from, to)
	if err != nil {
		return nil, err
	}
	openingPays, err := s.statementPaymentsBefore(ctx, q.Partner, dirs, sc, from)
	if err != nil {
		return nil, err
	}
	settles, err := s.statementSettles(ctx, q.Partner, dirs, sc, from, to)
	if err != nil {
		return nil, err
	}

	type ev struct {
		date    time.Time
		kind    string
		code    string
		dir     string
		subject string
		delta   int64
		remark  string
	}
	var evs []ev
	opening := int64(0)
	for _, r := range openingBills {
		opening += billDelta(r.Direction, r.AmountCent)
	}
	for _, r := range openingPays {
		opening += payDelta(r.Direction, r.AmountCent)
	}
	for _, r := range billRows {
		evs = append(evs, ev{date: r.DocDate, kind: "bill", code: r.Code, dir: r.Direction,
			subject: billSubject(r.Direction), delta: billDelta(r.Direction, r.AmountCent), remark: r.Remark})
	}
	for _, r := range payRows {
		evs = append(evs, ev{date: r.DocDate, kind: "payment", code: r.Code, dir: r.Direction,
			subject: paySubject(r.Direction), delta: payDelta(r.Direction, r.AmountCent), remark: r.Remark})
	}
	for _, r := range settles {
		evs = append(evs, ev{date: r.SettleDate, kind: "settle", code: r.Code, dir: r.Direction,
			subject: settleSubject(r.SettleType), delta: 0, remark: remarkSignedCent(r.AmountCent)})
	}
	sort.SliceStable(evs, func(i, j int) bool {
		if !evs[i].date.Equal(evs[j].date) {
			return evs[i].date.Before(evs[j].date)
		}
		return evs[i].code < evs[j].code
	})

	names := s.partnerNames(ctx, []idgen.ID{q.Partner})
	v := &StatementView{PartnerID: q.Partner, PartnerName: names[int64(q.Partner)], Family: q.Family,
		From: fmtDay(from), To: fmtDay(to), OpeningCent: opening}
	bal := opening
	for _, e := range evs {
		row := StatementRowView{DocDate: fmtDay(e.date), Kind: e.kind, Code: e.code,
			Direction: e.dir, Subject: e.subject, Remark: e.remark}
		switch e.kind {
		case "bill":
			if e.delta >= 0 {
				v.BillInCent += e.delta
				row.InCent = e.delta
			} else {
				v.BillOutCent += -e.delta
				row.OutCent = -e.delta
			}
		case "payment":
			if e.delta >= 0 {
				v.PayInCent += e.delta
				row.InCent = e.delta
			} else {
				v.PayOutCent += -e.delta
				row.OutCent = -e.delta
			}
		}
		bal += e.delta
		row.BalanceCent = bal
		v.Rows = append(v.Rows, row)
	}
	v.ClosingCent = bal

	// 未核销余额同样要在裁剪后的集合里算
	remain, err := s.unsettledByPartner(ctx, q.Partner, dirs, sc)
	if err != nil {
		return nil, err
	}
	v.UnsettledCent = remain
	if v.Rows == nil {
		v.Rows = []StatementRowView{}
	}
	return v, nil
}

type stmtBill struct {
	Code        string
	DocDate     time.Time
	Direction   string
	AmountCent  int64
	SettledCent int64
	Remark      string
}

type stmtPayment struct {
	Code       string
	DocDate    time.Time
	Direction  string
	AmountCent int64
	Remark     string
}

type stmtSettle struct {
	Code       string
	SettleDate time.Time
	Direction  string
	SettleType string
	AmountCent int64
}

// billDelta / payDelta：账单与收付款对「本方往来余额」的影响符号。
// 应收、应付单增加余额；预收、预付与收付款冲减余额（红字账单 amount_cent 为负，自然反号）。
func billDelta(direction string, amount int64) int64 {
	switch direction {
	case "advance_recv", "advance_pay":
		return -amount
	}
	return amount
}

func payDelta(direction string, amount int64) int64 {
	switch direction {
	case "receivable", "payable":
		return -amount
	case "advance_recv", "advance_pay":
		return amount
	}
	return amount
}

func billSubject(d string) string {
	switch d {
	case "receivable":
		return "应收增加"
	case "payable":
		return "应付增加"
	case "advance_recv":
		return "预收"
	case "advance_pay":
		return "预付"
	}
	return d
}

func paySubject(d string) string {
	switch d {
	case "receivable":
		return "收款"
	case "payable":
		return "付款"
	case "advance_recv":
		return "预收款"
	case "advance_pay":
		return "预付款"
	}
	return d
}

func settleSubject(t string) string {
	if r, ok := settleRules[t]; ok {
		return "核销：" + r.label
	}
	return "核销"
}

func remarkSignedCent(cent int64) string { return strconv64(cent) + " 分" }

func (s *Service) statementBills(ctx context.Context, partner idgen.ID, dirs []string, sc *datascope.Scope, from, before *time.Time) ([]stmtBill, error) {
	tx := s.db.WithContext(ctx).Model(&Bill{}).
		Select("code, doc_date, direction, amount_cent, settled_cent, remark").
		Where("partner_id = ? AND direction IN ? AND status IN ?", int64(partner), dirs,
			[]string{"approved", "done", "partially_done"})
	if from != nil {
		tx = tx.Where("doc_date >= ?", *from)
	}
	if before != nil {
		tx = tx.Where("doc_date < ?", *before)
	}
	var rows []stmtBill
	err := scoped(tx, sc, "owner_id").Order("doc_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) statementPayments(ctx context.Context, partner idgen.ID, dirs []string, sc *datascope.Scope, from, to time.Time) ([]stmtPayment, error) {
	tx := s.db.WithContext(ctx).Model(&Payment{}).
		Select("code, doc_date, direction, amount_cent, remark").
		Where("partner_id = ? AND direction IN ? AND doc_date >= ? AND doc_date < ? AND status IN ?",
			int64(partner), dirs, from, to.AddDate(0, 0, 1), []string{"approved", "done", "partially_done"})
	var rows []stmtPayment
	err := scoped(tx, sc, "owner_id").Order("doc_date ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) statementPaymentsBefore(ctx context.Context, partner idgen.ID, dirs []string, sc *datascope.Scope, from time.Time) ([]stmtPayment, error) {
	tx := s.db.WithContext(ctx).Model(&Payment{}).
		Select("code, doc_date, direction, amount_cent, remark").
		Where("partner_id = ? AND direction IN ? AND doc_date < ? AND status IN ?",
			int64(partner), dirs, from, []string{"approved", "done", "partially_done"})
	var rows []stmtPayment
	err := scoped(tx, sc, "owner_id").Find(&rows).Error
	return rows, err
}

// statementSettles 取该往来单位期间内的核销流水（作为备注行，不改变余额）。
func (s *Service) statementSettles(ctx context.Context, partner idgen.ID, dirs []string, sc *datascope.Scope, from, to time.Time) ([]stmtSettle, error) {
	sub := s.db.Session(&gorm.Session{NewDB: true}).Model(&Bill{}).Select("id").
		Where("partner_id = ? AND direction IN ?", int64(partner), dirs)
	var rows []struct {
		ID         int64
		SettleDate time.Time
		SettleType string
		AmountCent int64
	}
	err := s.db.WithContext(ctx).Model(&Settle{}).
		Select("id, settle_date, settle_type, amount_cent").
		Where("(bill_a_id IN (?) OR bill_b_id IN (?)) AND settle_date >= ? AND settle_date < ?",
			sub, sub, from, to.AddDate(0, 0, 1)).
		Order("settle_date ASC, id ASC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]stmtSettle, len(rows))
	for i, r := range rows {
		out[i] = stmtSettle{Code: strconv64(r.ID), SettleDate: r.SettleDate, SettleType: r.SettleType, AmountCent: r.AmountCent}
	}
	return out, nil
}

func (s *Service) unsettledByPartner(ctx context.Context, partner idgen.ID, dirs []string, sc *datascope.Scope) (int64, error) {
	tx := s.db.WithContext(ctx).Model(&Bill{}).
		Select("COALESCE(SUM((amount_cent - settled_cent) * CASE WHEN direction IN ('advance_recv','advance_pay') THEN -1 ELSE 1 END),0)").
		Where("partner_id = ? AND direction IN ? AND status IN ?", int64(partner), dirs,
			[]string{"approved", "done", "partially_done"})
	var sum int64
	if err := scoped(tx, sc, "owner_id").Scan(&sum).Error; err != nil {
		return 0, err
	}
	return sum, nil
}
