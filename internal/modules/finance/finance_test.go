package finance

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 真库测试：核销、结账闸、生成判重这些断言 sqlmock 一条都证不了（它只匹配 SQL 文本，从不执行）。
// 没给 DSN 会 skip，而 skip 不等于通过——跑法见包外 README/AGENTS 里的两条命令。

const testUser = int64(9900010001)

type fixture struct {
	svc *Service
	db  *gorm.DB
	ctx context.Context
	ac  Actor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	return &fixture{
		svc: NewService(db),
		db:  db,
		ctx: ctx,
		ac:  Actor{UserID: idgen.ID(testUser), TenantID: dbtest.TenantID, Scope: &datascope.Scope{All: true, UserID: idgen.ID(testUser)}},
	}
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func dayStr(t time.Time) string { return t.Format("2006-01-02") }

// mkPartner 直插一行往来单位（partner 模块是另一条泳道，测试只依赖表结构）。
func (f *fixture) mkPartner(t *testing.T, name string, termDays int) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "code": name, "name": name,
		"roles": "both", "term_days": termDays, "status": "1",
		"created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("biz_partner").Create(row).Error; err != nil {
		t.Fatalf("插入往来单位失败: %v", err)
	}
	return idgen.ID(id)
}

// mkBill 建一张账单并审核到 approved（走 docflow，不自己 UPDATE status）。
func (f *fixture) mkBill(t *testing.T, partner idgen.ID, direction string, amount int64, docDate time.Time) idgen.ID {
	t.Helper()
	v, err := f.svc.CreateBill(f.ctx, f.ac, BillForm{
		PartnerID: partner, Direction: direction, DocDate: ptr(dayStr(docDate)), AmountCent: amount,
	})
	if err != nil {
		t.Fatalf("建账单失败: %v", err)
	}
	f.approve(t, "bill", v.ID)
	return v.ID
}

func (f *fixture) mkPayment(t *testing.T, partner idgen.ID, direction string, amount int64, docDate time.Time) idgen.ID {
	t.Helper()
	v, err := f.svc.CreatePayment(f.ctx, f.ac, PaymentForm{
		PartnerID: partner, Direction: direction, DocDate: ptr(dayStr(docDate)),
		AmountCent: amount, Method: "transfer",
	})
	if err != nil {
		t.Fatalf("建收付款单失败: %v", err)
	}
	f.approve(t, "payment", v.ID)
	return v.ID
}

func (f *fixture) approve(t *testing.T, kind string, id idgen.ID) {
	t.Helper()
	for _, a := range []string{"submit", "approve"} {
		if _, err := f.svc.DocAction(f.ctx, f.ac, kind, id, actionOf(a)); err != nil {
			t.Fatalf("%s %s 失败: %v", kind, a, err)
		}
	}
}

func actionOf(s string) docflow.Action { return docflow.Action(s) }

func (f *fixture) bill(t *testing.T, id idgen.ID) *BillView {
	t.Helper()
	v, err := f.svc.GetBill(f.ctx, id, f.ac.Scope)
	if err != nil {
		t.Fatalf("读账单失败: %v", err)
	}
	return v
}

// settleSumOf 独立于服务实现算一遍 Σbiz_settle，用来对照 settled_cent 冗余列。
func (f *fixture) settleSumOf(t *testing.T, billID idgen.ID) int64 {
	t.Helper()
	var sum int64
	err := f.db.WithContext(f.ctx).Table("biz_settle").
		Select("COALESCE(SUM(amount_cent),0)").
		Where("tenant_id = ? AND (bill_a_id = ? OR bill_b_id = ?)", dbtest.TenantID, int64(billID), int64(billID)).
		Scan(&sum).Error
	if err != nil {
		t.Fatalf("汇总核销失败: %v", err)
	}
	return sum
}

func (f *fixture) settledColumn(t *testing.T, billID idgen.ID) int64 {
	t.Helper()
	var v int64
	if err := f.db.WithContext(f.ctx).Table("biz_bill").Select("settled_cent").
		Where("id = ?", int64(billID)).Scan(&v).Error; err != nil {
		t.Fatalf("读 settled_cent 失败: %v", err)
	}
	return v
}

// assertInvariant 就是任务点名的那条不变式：冗余列必须与 Σbiz_settle 对齐。
func (f *fixture) assertInvariant(t *testing.T, ids ...idgen.ID) {
	t.Helper()
	for _, id := range ids {
		sum := f.settleSumOf(t, id)
		col := f.settledColumn(t, id)
		if sum != col {
			t.Fatalf("不变式破了：账单 %d 的 settled_cent=%d，但 Σbiz_settle=%d", int64(id), col, sum)
		}
	}
}

func ptr(s string) *string { return &s }

func errStatus(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望 %d，实际放行", want)
	}
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("期望 response.Error(%d)，实际 %T: %v", want, err, err)
	}
	if re.Status != want {
		t.Fatalf("期望 HTTP %d，实际 %d（%v）", want, re.Status, err)
	}
}

func isConflict(t *testing.T, err error) {
	t.Helper()
	errStatus(t, err, 409)
}

func isBadRequest(t *testing.T, err error) {
	t.Helper()
	errStatus(t, err, 400)
}

// TestPartialSettleKeepsSettledCentAligned 部分核销后 settled_cent 与 Σsettle 一致。
func TestPartialSettleKeepsSettledCentAligned(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "客户甲", 30)
	docDate := day(2026, 3, 5)
	billID := f.mkBill(t, partner, "receivable", 100_000, docDate)
	payID := f.mkPayment(t, partner, "receivable", 100_000, docDate)

	for i, amount := range []int64{30_000, 25_000, 45_000} {
		if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
			SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: amount,
			SettleDate: ptr(dayStr(docDate.AddDate(0, 0, i))), Remark: "部分核销",
		}); err != nil {
			t.Fatalf("第 %d 次核销失败: %v", i+1, err)
		}
		f.assertInvariant(t, billID)
	}
	v := f.bill(t, billID)
	if v.SettledCent != 100_000 || v.BalanceCent != 0 {
		t.Fatalf("三次部分核销后应核满：settled=%d balance=%d", v.SettledCent, v.BalanceCent)
	}
	// 核满之后再核必须被拒（余额为 0）
	if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: 1, SettleDate: ptr(dayStr(docDate)),
	}); err == nil {
		t.Fatal("已核满的账单还能被核 0.01 元")
	}
	f.assertInvariant(t, billID)
}

// TestSettleWithPaymentKeepsBothSidesAligned 收款核销应收：账单侧走冗余列，收款侧没有冗余列，
// 剩余额度必须由 Σbiz_settle 实时得出，否则一笔收款可以被核两次。
func TestSettleWithPaymentKeepsBothSidesAligned(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "客户乙", 0)
	docDate := day(2026, 4, 10)
	billID := f.mkBill(t, partner, "receivable", 80_000, docDate)
	payID := f.mkPayment(t, partner, "receivable", 50_000, docDate)

	if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: 20_000, SettleDate: ptr(dayStr(docDate)),
	}); err != nil {
		t.Fatalf("收款核销应收失败: %v", err)
	}
	f.assertInvariant(t, billID)
	pv, err := f.svc.GetPayment(f.ctx, payID, f.ac.Scope)
	if err != nil {
		t.Fatalf("读收款单失败: %v", err)
	}
	if pv.SettledCent != 20_000 || pv.RemainingCent != 30_000 {
		t.Fatalf("收款单已核销/剩余应为 20000/30000，实际 %d/%d", pv.SettledCent, pv.RemainingCent)
	}
	// 超过收款剩余额度必须被拒
	_, err = f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: 30_001, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)
	f.assertInvariant(t, billID)
}

// TestSettleOverBalanceRejected 核销金额超过账单余额必须拒（400），且不留下半条核销。
func TestSettleOverBalanceRejected(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "客户丙", 0)
	docDate := day(2026, 5, 1)
	billID := f.mkBill(t, partner, "receivable", 10_000, docDate)
	payID := f.mkPayment(t, partner, "receivable", 99_000, docDate)

	_, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: 10_001, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)

	f.assertInvariant(t, billID)
	if got := f.settledColumn(t, billID); got != 0 {
		t.Fatalf("被拒的核销仍然改了 settled_cent：%d", got)
	}
	var n int64
	if err := f.db.WithContext(f.ctx).Model(&Settle{}).Count(&n).Error; err != nil {
		t.Fatalf("数核销行失败: %v", err)
	}
	if n != 0 {
		t.Fatalf("被拒的核销留下了 %d 行 biz_settle", n)
	}
}

// TestAdvanceReceiptClearsAdvanceBill 预收冲应收：预收账单要被核掉，两张账单同时被消耗。
func TestAdvanceReceiptClearsAdvanceBill(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "客户丁", 0)
	docDate := day(2026, 6, 1)
	recvID := f.mkBill(t, partner, "receivable", 70_000, docDate)
	advID := f.mkBill(t, partner, "advance_recv", 40_000, docDate)

	if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "adv_recv_to_recv", BillAID: recvID, BillBID: advID, AmountCent: 40_000, SettleDate: ptr(dayStr(docDate)),
	}); err != nil {
		t.Fatalf("预收冲应收失败: %v", err)
	}
	f.assertInvariant(t, recvID, advID)

	adv := f.bill(t, advID)
	if adv.BalanceCent != 0 {
		t.Fatalf("预收账单应被核平，实际余额 %d", adv.BalanceCent)
	}
	recv := f.bill(t, recvID)
	if recv.SettledCent != 40_000 || recv.BalanceCent != 30_000 {
		t.Fatalf("应收账单应为已核销 40000 / 余 30000，实际 %d / %d", recv.SettledCent, recv.BalanceCent)
	}
	// 再冲一次：预收已无余额
	_, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "adv_recv_to_recv", BillAID: recvID, BillBID: advID, AmountCent: 1, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)

	// 方向配错要拒：拿预付账单去冲应收
	payAdvID := f.mkBill(t, partner, "advance_pay", 5_000, docDate)
	_, err = f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "adv_recv_to_recv", BillAID: recvID, BillBID: payAdvID, AmountCent: 1_000, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)
	f.assertInvariant(t, recvID, advID, payAdvID)
}

// TestRecvToPayOffset 应收冲应付：同一往来单位双边对冲，两张账单都记已核销。
func TestRecvToPayOffset(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "既是客户又是供应商", 0)
	docDate := day(2026, 7, 1)
	recv := f.mkBill(t, partner, "receivable", 60_000, docDate)
	pay := f.mkBill(t, partner, "payable", 35_000, docDate)

	if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_to_pay", BillAID: recv, BillBID: pay, AmountCent: 35_000, SettleDate: ptr(dayStr(docDate)),
	}); err != nil {
		t.Fatalf("应收冲应付失败: %v", err)
	}
	f.assertInvariant(t, recv, pay)
	if b := f.bill(t, pay).BalanceCent; b != 0 {
		t.Fatalf("应付账单应被核平，实际 %d", b)
	}
	if b := f.bill(t, recv).BalanceCent; b != 25_000 {
		t.Fatalf("应收账单应余 25000，实际 %d", b)
	}
	// 不同往来单位不能对冲
	other := f.mkPartner(t, "另一个单位", 0)
	otherPay := f.mkBill(t, other, "payable", 10_000, docDate)
	_, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_to_pay", BillAID: recv, BillBID: otherPay, AmountCent: 1_000, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)
	f.assertInvariant(t, recv, pay, otherPay)
}

// TestReverseSettleRestoresBalance 反冲核销后余额还原，且不变式仍成立。
func TestReverseSettleRestoresBalance(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "客户戊", 0)
	docDate := day(2026, 8, 1)
	recv := f.mkBill(t, partner, "receivable", 50_000, docDate)
	adv := f.mkBill(t, partner, "advance_recv", 30_000, docDate)

	sv, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "adv_recv_to_recv", BillAID: recv, BillBID: adv, AmountCent: 30_000, SettleDate: ptr(dayStr(docDate)),
	})
	if err != nil {
		t.Fatalf("核销失败: %v", err)
	}
	f.assertInvariant(t, recv, adv)
	if f.bill(t, recv).BalanceCent != 20_000 {
		t.Fatalf("核销后应收余额应为 20000")
	}

	rv, err := f.svc.ReverseSettle(f.ctx, f.ac, sv.ID, ptr(dayStr(docDate.AddDate(0, 0, 3))), "开错了")
	if err != nil {
		t.Fatalf("反冲失败: %v", err)
	}
	if rv.AmountCent != -30_000 || rv.ReversalOf != sv.ID {
		t.Fatalf("反冲行应为 -30000 且指向原核销，实际 %d / %d", rv.AmountCent, int64(rv.ReversalOf))
	}
	f.assertInvariant(t, recv, adv)

	if b := f.bill(t, recv).BalanceCent; b != 50_000 {
		t.Fatalf("反冲后应收余额应还原为 50000，实际 %d", b)
	}
	if b := f.bill(t, adv).BalanceCent; b != 30_000 {
		t.Fatalf("反冲后预收余额应还原为 30000，实际 %d", b)
	}
	// 同一笔核销不许反冲两次
	if _, err := f.svc.ReverseSettle(f.ctx, f.ac, sv.ID, ptr(dayStr(docDate)), ""); err == nil {
		t.Fatal("同一条核销被反冲了两次")
	} else {
		isConflict(t, err)
	}
	// 反冲行不能再被反冲
	if _, err := f.svc.ReverseSettle(f.ctx, f.ac, rv.ID, ptr(dayStr(docDate)), ""); err == nil {
		t.Fatal("反冲行竟然还能再反冲")
	}
	f.assertInvariant(t, recv, adv)
}

// TestClosedPeriodBlocksFinanceWrites 已结账期间内的账单、收付款、核销一律不许增删改（403），
// 反结账后放行。这是「结账是横切闸门」的验收：只挡前端按钮的话，一个 curl 就能改封账数据。
func TestClosedPeriodBlocksFinanceWrites(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "客户己", 0)
	docDate := day(2026, 9, 20)

	if _, err := f.svc.CreateBill(f.ctx, f.ac, BillForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(docDate)), AmountCent: 10_000,
	}); err != nil {
		t.Fatalf("结账前应能建账单: %v", err)
	}
	// 先把账单审到 approved、把收款单建在未结账的 10 月，
	// 这样结账之后被拒的原因只剩「期间」一条，不会被 409 的状态错误盖住。
	var existing []Bill
	if err := f.db.WithContext(f.ctx).Find(&existing).Error; err != nil || len(existing) == 0 {
		t.Fatalf("取既有账单失败: %v (n=%d)", err, len(existing))
	}
	billID := existing[0].ID
	f.approve(t, "bill", billID)
	otherPayDate := day(2026, 10, 5)
	payID := f.mkPayment(t, partner, "receivable", 20_000, otherPayDate)

	if err := f.svc.period.Close(f.ctx, dbtest.TenantID, bizperiod.Key(docDate), testUser, "月结"); err != nil {
		t.Fatalf("结账失败: %v", err)
	}

	_, err := f.svc.CreateBill(f.ctx, f.ac, BillForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(docDate)), AmountCent: 20_000,
	})
	errStatus(t, err, 403)

	_, err = f.svc.CreatePayment(f.ctx, f.ac, PaymentForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(docDate)), AmountCent: 5_000, Method: "cash",
	})
	errStatus(t, err, 403)

	// 封账期间内的既有账单：改、删、状态推进、核销全部被拒
	if err := f.svc.DeleteBills(f.ctx, f.ac, []idgen.ID{billID}); !isForbidden(err) {
		t.Fatalf("已结账期间内的账单竟然能删: %v", err)
	}
	_, err = f.svc.DocAction(f.ctx, f.ac, "bill", billID, docflow.ActionSubmit)
	errStatus(t, err, 403)
	_, err = f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: 1_000,
		SettleDate: ptr(dayStr(otherPayDate)),
	})
	errStatus(t, err, 403) // 核销落在未结账期间，但被核的账单在封账期间内

	// 反结账后放行
	if err := f.svc.period.Reopen(f.ctx, dbtest.TenantID, bizperiod.Key(docDate)); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	v, err := f.svc.CreateBill(f.ctx, f.ac, BillForm{
		PartnerID: partner, Direction: "payable", DocDate: ptr(dayStr(docDate)), AmountCent: 30_000,
	})
	if err != nil {
		t.Fatalf("反结账后应能建账单: %v", err)
	}
	if v.AmountCent != 30_000 || v.Status != "draft" {
		t.Fatalf("账单视图不正确: %+v", v)
	}
	// 对未结账期间重复反结账必须冲突（bizperiod 的口径）
	if err := f.svc.period.Reopen(f.ctx, dbtest.TenantID, bizperiod.Key(docDate)); err == nil {
		t.Fatal("对未结账期间反结账应报冲突")
	}
}

func isForbidden(err error) bool {
	var re *response.Error
	return errors.As(err, &re) && re.Status == 403
}

// TestAgingAggregatesAfterScopePruning 账龄：先按数据范围裁剪再聚合。
// 用「仅本人」的受限范围（Depts 为空 -> 条件是 owner_id = ?）证明合计里不含他人单据。
func TestAgingAggregatesAfterScopePruning(t *testing.T) {
	f := newFixture(t)
	me := idgen.ID(testUser)
	other := idgen.ID(9900010002)
	partnerA := f.mkPartner(t, "账龄客户A", 0)
	partnerB := f.mkPartner(t, "账龄客户B", 0)
	asOf := day(2026, 12, 31)

	// 我的两张：一张未到期、一张逾期 45 天
	f.insertRawBill(t, me, partnerA, 100_000, day(2026, 12, 1), ptrTime(day(2027, 1, 15)))
	f.insertRawBill(t, me, partnerA, 60_000, day(2026, 9, 1), ptrTime(day(2026, 11, 16)))
	// 别人的一张：逾期 100 天，绝不能进我的合计
	f.insertRawBill(t, other, partnerB, 999_000, day(2026, 8, 1), ptrTime(day(2026, 9, 22)))

	limited := &datascope.Scope{UserID: me}
	v, err := f.svc.Aging(f.ctx, ListQuery{AsOf: &asOf, Family: "recv", Filters: map[string]any{}}, limited)
	if err != nil {
		t.Fatalf("账龄查询失败: %v", err)
	}
	if v.Total.TotalCent != 160_000 {
		t.Fatalf("受限范围的账龄合计应只含本人 160000，实际 %d（越权的单据被算进来了）", v.Total.TotalCent)
	}
	if v.Total.NotDueCent != 100_000 || v.Total.D31To60Cent != 60_000 {
		t.Fatalf("分档不正确：未到期 %d / 31-60 %d", v.Total.NotDueCent, v.Total.D31To60Cent)
	}
	if len(v.Rows) != 1 {
		t.Fatalf("受限范围下应只剩一个往来单位，实际 %d 行", len(v.Rows))
	}
	if v.Rows[0].PartnerName == "" {
		t.Fatal("账龄行没有带出往来单位名称，前端会拿到裸 ID")
	}

	all, err := f.svc.Aging(f.ctx, ListQuery{AsOf: &asOf, Family: "recv", Filters: map[string]any{}}, &datascope.Scope{All: true})
	if err != nil {
		t.Fatalf("全部范围账龄失败: %v", err)
	}
	if all.Total.TotalCent != 1_159_000 {
		t.Fatalf("超管范围应含全部 1159000，实际 %d", all.Total.TotalCent)
	}
}

// insertRawBill 直接写 approved 状态的账单行，用于构造账龄/对账单的历史数据（不绕服务层的校验）。
func (f *fixture) insertRawBill(t *testing.T, owner idgen.ID, partner idgen.ID, amount int64, docDate time.Time, due *time.Time) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "code": "BL-RAW-" + strconv64(int64(id)),
		"doc_date": dayStart(docDate), "status": "approved", "owner_id": int64(owner), "dept_id": 0,
		"period": bizperiod.Key(docDate), "partner_id": int64(partner), "direction": "receivable",
		"currency": "CNY", "amount_cent": amount, "settled_cent": 0, "is_opening": false,
		"created_at": now, "updated_at": now,
	}
	if due != nil {
		row["due_date"] = dayStart(*due)
	}
	if err := f.db.WithContext(f.ctx).Table("biz_bill").Create(row).Error; err != nil {
		t.Fatalf("插入账单失败: %v", err)
	}
	return idgen.ID(id)
}

// TestStatementBalances 对账单：期初 + 本期发生 = 期末，且未核销余额单独给出。
func TestStatementBalances(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "对账单客户", 0)
	base := day(2026, 1, 1)
	opening := f.insertRawBill(t, idgen.ID(testUser), partner, 20_000, base.AddDate(0, 0, -20), nil)
	_ = opening
	// 本期两张应收 + 一张红字退货 + 一笔收款
	in1 := f.insertRawBill(t, idgen.ID(testUser), partner, 50_000, day(2026, 2, 3), ptrTime(day(2026, 3, 5)))
	in2 := f.insertRawBill(t, idgen.ID(testUser), partner, -10_000, day(2026, 2, 10), ptrTime(day(2026, 3, 12)))
	pay := f.mkPayment(t, partner, "receivable", 25_000, day(2026, 2, 20))
	if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: in1, PaymentID: pay, AmountCent: 25_000, SettleDate: ptr(dayStr(day(2026, 2, 20))),
	}); err != nil {
		t.Fatalf("核销失败: %v", err)
	}

	v, err := f.svc.Statement(f.ctx, ListQuery{Partner: partner, Family: "recv",
		From: ptrTime(day(2026, 2, 1)), To: ptrTime(day(2026, 2, 28)), Filters: map[string]any{}}, f.ac.Scope)
	if err != nil {
		t.Fatalf("对账单失败: %v", err)
	}
	if v.OpeningCent != 20_000 {
		t.Fatalf("期初应为 20000，实际 %d", v.OpeningCent)
	}
	if v.BillInCent != 50_000 || v.BillOutCent != 10_000 {
		t.Fatalf("本期账单发生额应为 增 50000 / 减 10000，实际 %d / %d", v.BillInCent, v.BillOutCent)
	}
	if v.PayOutCent != 25_000 {
		t.Fatalf("收款应减少往来余额 25000，实际 %d", v.PayOutCent)
	}
	if v.ClosingCent != 35_000 {
		t.Fatalf("期末余额应为 35000，实际 %d", v.ClosingCent)
	}
	// 未核销余额 = Σ(账单金额 − 已核销) = 20000 + (50000-25000) + (-10000) = 35000
	if v.UnsettledCent != 35_000 {
		t.Fatalf("未核销余额应为 35000，实际 %d", v.UnsettledCent)
	}
	if v.PartnerName == "" {
		t.Fatal("对账单没有带出往来单位名称")
	}
	// 2 张本期账单 + 1 笔收款 + 1 条核销备注行；期初那张只在期初余额里，不重复成流水
	if got := len(v.Rows); got != 4 {
		t.Fatalf("流水行数应为 4，实际 %d", got)
	}
	f.assertInvariant(t, in1, in2)
}

func ptrTime(t time.Time) *time.Time { return &t }

// TestGenerateBillsFromSourceDoc 从出库单生成应收、入库单生成应付，重复生成必须被判住。
func TestGenerateBillsFromSourceDoc(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "出库客户", 30)
	outID := f.insertRawStockDoc(t, "sales_out", partner, day(2026, 3, 1), 123_400, "approved")
	inID := f.insertRawStockDoc(t, "purchase_in", partner, day(2026, 3, 2), 50_000, "approved")
	f.insertRawStockDocItems(t, outID, []stockLine{{1, 2_000, 41_700_000, 83_400}, {2, 1_000, 40_000_000, 40_000}})

	res, err := f.svc.GenerateBills(f.ctx, f.ac, GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{idgen.ID(outID)}})
	if err != nil {
		t.Fatalf("生成应收失败: %v", err)
	}
	if len(res.Created) != 1 {
		t.Fatalf("应生成 1 张账单，实际 %d", len(res.Created))
	}
	v := res.Created[0]
	if v.Direction != "receivable" || v.AmountCent != 123_400 {
		t.Fatalf("应收账单口径不对: dir=%s amount=%d", v.Direction, v.AmountCent)
	}
	if v.OriginDocType != "sales_out" || v.OriginCode == "" {
		t.Fatalf("账单没有回带来源单据: %+v", v)
	}
	if v.DueDate == nil {
		t.Fatal("账期 30 天却没有到期日")
	}
	// 明细行按源单落地，且合计与主表金额一致
	dv, err := f.svc.GetBill(f.ctx, v.ID, f.ac.Scope)
	if err != nil {
		t.Fatalf("读账单详情失败: %v", err)
	}
	if len(dv.Items) != 2 || dv.TotalAmountCent != 123_400 {
		t.Fatalf("明细应 2 行且合计 123400，实际 %d 行 / %d", len(dv.Items), dv.TotalAmountCent)
	}

	// 重复生成：判住
	again, err := f.svc.GenerateBills(f.ctx, f.ac, GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{idgen.ID(outID)}})
	if err != nil {
		t.Fatalf("重复生成应被跳过而不是报错: %v", err)
	}
	if len(again.Created) != 0 || len(again.Skipped) != 1 {
		t.Fatalf("重复生成没有被判住: created=%d skipped=%d", len(again.Created), len(again.Skipped))
	}
	// 同一次请求里重复 id 也只生成一张
	f.svc.GenerateBills(f.ctx, f.ac, GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{idgen.ID(outID), idgen.ID(outID)}})

	// 入库单生成应付
	res2, err := f.svc.GenerateBills(f.ctx, f.ac, GenerateForm{DocType: "purchase_in", DocIDs: []idgen.ID{idgen.ID(inID)}})
	if err != nil || len(res2.Created) != 1 {
		t.Fatalf("生成应付失败: %v (%+v)", err, res2)
	}
	if res2.Created[0].Direction != "payable" {
		t.Fatalf("入库单应生成应付，实际 %s", res2.Created[0].Direction)
	}
	// 未审核的源单不许生成
	pendID := f.insertRawStockDoc(t, "sales_out", partner, day(2026, 3, 3), 10_000, "draft")
	res3, err := f.svc.GenerateBills(f.ctx, f.ac, GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{idgen.ID(pendID)}})
	if err != nil {
		t.Fatalf("未审核源单应被拒而不是报错: %v", err)
	}
	if len(res3.Created) != 0 || len(res3.Rejected) != 1 {
		t.Fatalf("未审核源单没被拦住: %+v", res3)
	}
	// 已结账期间内的源单不许补生成账单
	docDate := day(2026, 4, 1)
	closedID := f.insertRawStockDoc(t, "sales_out", partner, docDate, 20_000, "approved")
	if err := f.svc.period.Close(f.ctx, dbtest.TenantID, bizperiod.Key(docDate), testUser, ""); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	if _, err := f.svc.GenerateBills(f.ctx, f.ac, GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{idgen.ID(closedID)}}); !isForbidden(err) {
		t.Fatalf("已结账期间的源单竟然生成了账单: %v", err)
	}
}

type stockLine struct {
	lineNo         int
	qtyMilli       int64
	unitPriceMicro int64
	amountCent     int64
}

func (f *fixture) insertRawStockDoc(t *testing.T, docType string, partner idgen.ID, docDate time.Time, amount int64, status string) int64 {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "code": "OUT-" + strconv64(int64(id)),
		"doc_date": dayStart(docDate), "status": status, "owner_id": testUser, "dept_id": 0,
		"period": bizperiod.Key(docDate), "doc_type": docType, "warehouse_id": 0, "target_warehouse_id": 0,
		"partner_id": int64(partner), "total_qty_milli": 3_000, "total_amount_cent": amount,
		"created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("biz_stock_doc").Create(row).Error; err != nil {
		t.Fatalf("插入库存单据失败: %v", err)
	}
	return int64(id)
}

func (f *fixture) insertRawStockDocItems(t *testing.T, docID int64, lines []stockLine) {
	t.Helper()
	now := time.Now().UTC()
	for _, l := range lines {
		id, err := idgen.Next()
		if err != nil {
			t.Fatalf("取主键失败: %v", err)
		}
		row := map[string]any{
			"id": int64(id), "tenant_id": dbtest.TenantID, "doc_id": docID, "line_no": l.lineNo,
			"uom": "pcs", "qty_milli": l.qtyMilli, "unit_price_micro": l.unitPriceMicro,
			"amount_cent": l.amountCent, "discount_cent": 0, "tax_rate_micro": 0, "tax_cent": 0,
			"created_at": now, "updated_at": now,
		}
		if err := f.db.WithContext(f.ctx).Table("biz_stock_doc_item").Create(row).Error; err != nil {
			t.Fatalf("插入库存单据明细失败: %v", err)
		}
	}
}

// TestDraftBillCannotBeSettled 未审核的账单不能被核销；草稿账单才能改删。
func TestDraftBillCannotBeSettled(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "草稿客户", 0)
	v, err := f.svc.CreateBill(f.ctx, f.ac, BillForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(day(2026, 5, 5))), AmountCent: 10_000,
	})
	if err != nil {
		t.Fatalf("建账单失败: %v", err)
	}
	payID := f.mkPayment(t, partner, "receivable", 5_000, day(2026, 5, 6))
	_, err = f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: v.ID, PaymentID: payID, AmountCent: 1_000, SettleDate: ptr(dayStr(day(2026, 5, 6))),
	})
	if err == nil {
		t.Fatal("草稿账单竟然可以被核销")
	}
	isConflict(t, err)

	// 草稿可以改，改完金额不能低于已核销（这里还没核销，允许改小）
	if _, err := f.svc.UpdateBill(f.ctx, f.ac, v.ID, BillForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(day(2026, 5, 5))), AmountCent: 8_000,
	}); err != nil {
		t.Fatalf("草稿账单应可修改: %v", err)
	}
	// 审核后不许改
	f.approve(t, "bill", v.ID)
	if _, err := f.svc.UpdateBill(f.ctx, f.ac, v.ID, BillForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(day(2026, 5, 5))), AmountCent: 9_000,
	}); err == nil {
		t.Fatal("已审核账单竟然可以改金额")
	} else {
		isConflict(t, err)
	}
	// 反审核退回草稿后又能改了（矩阵里的 unapprove）
	if _, err := f.svc.DocAction(f.ctx, f.ac, "bill", v.ID, docflow.ActionUnapprove); err != nil {
		t.Fatalf("反审核失败: %v", err)
	}
	if _, err := f.svc.UpdateBill(f.ctx, f.ac, v.ID, BillForm{
		PartnerID: partner, Direction: "receivable", DocDate: ptr(dayStr(day(2026, 5, 5))), AmountCent: 7_000,
	}); err != nil {
		t.Fatalf("反审核后应能修改: %v", err)
	}
}

// TestBillCannotBeDeletedOrReversedAfterSettle 已有核销的账单不许删、不许反审核、不许红冲。
func TestBillCannotBeDeletedOrReversedAfterSettle(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "核销过的客户", 0)
	docDate := day(2026, 6, 6)
	billID := f.mkBill(t, partner, "receivable", 40_000, docDate)
	payID := f.mkPayment(t, partner, "receivable", 40_000, docDate)
	if _, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, PaymentID: payID, AmountCent: 10_000, SettleDate: ptr(dayStr(docDate)),
	}); err != nil {
		t.Fatalf("核销失败: %v", err)
	}
	if err := f.svc.DeleteBills(f.ctx, f.ac, []idgen.ID{billID}); err == nil {
		t.Fatal("已核销的账单竟然能删")
	} else {
		isConflict(t, err)
	}
	if _, err := f.svc.DocAction(f.ctx, f.ac, "bill", billID, docflow.ActionUnapprove); err == nil {
		t.Fatal("已核销的账单竟然能反审核")
	}
	if _, err := f.svc.DocAction(f.ctx, f.ac, "bill", billID, docflow.ActionReverse); err == nil {
		t.Fatal("已核销的账单竟然能红冲")
	}
	f.assertInvariant(t, billID)
}

// TestSettleRejectsUnknownType 五种之外的核销类型必须被拒（字典是冻结的，不许自己造值）。
func TestSettleRejectsUnknownType(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "乱类型客户", 0)
	docDate := day(2026, 7, 7)
	billID := f.mkBill(t, partner, "receivable", 10_000, docDate)
	for _, bad := range []string{"", "offset", "recv_from_recv", "ADV_RECV_TO_RECV"} {
		_, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
			SettleType: bad, BillAID: billID, AmountCent: 1, SettleDate: ptr(dayStr(docDate)),
		})
		isBadRequest(t, err)
	}
	// 方向与类型不匹配：拿应收账单做「付款核销应付」
	otherPay := f.mkPayment(t, partner, "payable", 1_000, docDate)
	_, err := f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "pay_from_pay", BillAID: billID, PaymentID: otherPay, AmountCent: 1, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)
	// 没带收款单的「收款核销应收」直接被拒：收款才是这条核销的资金来源
	_, err = f.svc.CreateSettle(f.ctx, f.ac, SettleForm{
		SettleType: "recv_from_pay", BillAID: billID, AmountCent: 1, SettleDate: ptr(dayStr(docDate)),
	})
	isBadRequest(t, err)
	f.assertInvariant(t, billID)
}
