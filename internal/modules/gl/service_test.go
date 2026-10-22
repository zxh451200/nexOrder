package gl

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

func testCtx() context.Context { return tenant.With(context.Background(), idgen.ID(dbtest.TenantID)) }

type line struct {
	code          string
	debit, credit int64
}

func mkVoucher(t *testing.T, db *gorm.DB, code, day string, lines []line) {
	t.Helper()
	id, _ := idgen.Next()
	now := time.Now().UTC()
	var debit, credit int64
	for _, l := range lines {
		debit += l.debit
		credit += l.credit
	}
	if err := db.Exec(`INSERT INTO biz_voucher
		(id, tenant_id, code, voucher_date, period, status, source_type, source_id, source_code, summary,
		 total_debit_cent, total_credit_cent, owner_id, dept_id, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(id), dbtest.TenantID, code, day, day[:7], "exported", "test", 0, code, "测试凭证",
		debit, credit, 1, 1, now, now).Error; err != nil {
		t.Fatalf("插入凭证失败: %v", err)
	}
	for i, l := range lines {
		iid, _ := idgen.Next()
		if err := db.Exec(`INSERT INTO biz_voucher_item
			(id, tenant_id, voucher_id, line_no, summary, account_code, account_name, debit_cent, credit_cent, aux_type, aux_id, aux_name, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			int64(iid), dbtest.TenantID, int64(id), i+1, "测试", l.code, l.code, l.debit, l.credit, "", 0, "", now, now).Error; err != nil {
			t.Fatalf("插入分录失败: %v", err)
		}
	}
}

func TestTrialBalanceAndStatements(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	if err := svc.SaveOpenings(ctx, OpeningForm{Period: "2026-10", Items: []OpeningItem{
		{AccountCode: "1002", DebitCent: 100000},
		{AccountCode: "4001", CreditCent: 100000},
	}}); err != nil {
		t.Fatalf("保存期初失败: %v", err)
	}
	mkVoucher(t, db, "PZ-1", "2026-10-05", []line{{"1002", 100000, 0}, {"6001", 0, 100000}})
	mkVoucher(t, db, "PZ-2", "2026-10-10", []line{{"6602", 10000, 0}, {"1002", 0, 10000}})

	tb, err := svc.TrialBalance(ctx, "2026-10")
	if err != nil {
		t.Fatalf("科目余额表失败: %v", err)
	}
	if !tb.Balanced || tb.TotalDebit != 110000 || tb.TotalCredit != 110000 {
		t.Fatalf("科目余额表不平或合计错: %+v", tb)
	}
	byCode := map[string]TrialRow{}
	for _, r := range tb.Rows {
		byCode[r.Code] = r
	}
	if byCode["1002"].ClosingDebit != 190000 {
		t.Fatalf("银行存款期末应 190000，实际 %+v", byCode["1002"])
	}
	if byCode["6602"].ClosingDebit != 10000 || byCode["4001"].ClosingCredit != 100000 {
		t.Fatalf("明细科目余额不对: %+v / %+v", byCode["6602"], byCode["4001"])
	}

	inc, err := svc.IncomeStatement(ctx, "2026-10")
	if err != nil {
		t.Fatalf("利润表失败: %v", err)
	}
	if inc.Revenue != 100000 || inc.Expense != 10000 || inc.Profit != 90000 {
		t.Fatalf("利润表数字不对: %+v", inc)
	}

	bs, err := svc.BalanceSheet(ctx, "2026-10")
	if err != nil {
		t.Fatalf("资产负债表失败: %v", err)
	}
	if !bs.Balanced || bs.TotalAssets != 190000 || bs.TotalEquity != 190000 {
		t.Fatalf("资产负债表不平: %+v", bs)
	}
	if bs.CurrentProfit != 90000 {
		t.Fatalf("本年利润应 90000，实际 %d", bs.CurrentProfit)
	}
}

func TestUnknownAccountVisible(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	mkVoucher(t, db, "PZ-X", "2026-11-01", []line{{"9999", 100, 0}, {"1002", 0, 100}})
	tb, err := svc.TrialBalance(ctx, "2026-11")
	if err != nil {
		t.Fatalf("科目余额表失败: %v", err)
	}
	found := false
	for _, r := range tb.Rows {
		if r.Code == "9999" && r.PeriodDebit == 100 {
			found = true
		}
	}
	if !found {
		t.Fatal("未登记科目 9999 必须出现在余额表里，不能静默丢账")
	}
}

func TestPeriodCloseAndReopen(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	if err := svc.SaveOpenings(ctx, OpeningForm{Period: "2026-10", Items: []OpeningItem{
		{AccountCode: "1002", DebitCent: 100000},
		{AccountCode: "4001", CreditCent: 100000},
	}}); err != nil {
		t.Fatalf("保存期初失败: %v", err)
	}
	mkVoucher(t, db, "PZ-C1", "2026-10-05", []line{{"1002", 100000, 0}, {"6001", 0, 100000}})
	mkVoucher(t, db, "PZ-C2", "2026-10-10", []line{{"6602", 10000, 0}, {"1002", 0, 10000}})

	if err := svc.ClosePeriod(ctx, "2026-10", 1); err != nil {
		t.Fatalf("期末结转失败: %v", err)
	}
	var n int64
	if err := db.Table("biz_voucher").Where("tenant_id = ? AND source_type = ? AND source_code = ? AND status = ?",
		dbtest.TenantID, "period_close", "2026-10", "approved").Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("应生成 1 张已审核结转凭证，实际 %d / %v", n, err)
	}
	inc, err := svc.IncomeStatement(ctx, "2026-10")
	if err != nil {
		t.Fatalf("结转后利润表失败: %v", err)
	}
	if inc.Revenue != 0 || inc.Expense != 0 || inc.Profit != 0 {
		t.Fatalf("结转后损益科目应清零，实际 %+v", inc)
	}
	bs, err := svc.BalanceSheet(ctx, "2026-10")
	if err != nil || !bs.Balanced || bs.CurrentProfit != 0 {
		t.Fatalf("结转后资产负债表应平衡且无未结转损益: %+v / %v", bs, err)
	}
	if err := svc.ReopenPeriod(ctx, "2026-10"); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	inc, err = svc.IncomeStatement(ctx, "2026-10")
	if err != nil || inc.Profit != 90000 {
		t.Fatalf("反结账后利润应恢复 90000，实际 %+v / %v", inc, err)
	}
}

func TestYearCloseTransfersProfit(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	if err := svc.SaveOpenings(ctx, OpeningForm{Period: "2026-12", Items: []OpeningItem{
		{AccountCode: "1002", DebitCent: 100000},
		{AccountCode: "4001", CreditCent: 100000},
	}}); err != nil {
		t.Fatalf("保存期初失败: %v", err)
	}
	mkVoucher(t, db, "PZ-Y1", "2026-12-05", []line{{"1002", 100000, 0}, {"6001", 0, 100000}})
	mkVoucher(t, db, "PZ-Y2", "2026-12-10", []line{{"6602", 10000, 0}, {"1002", 0, 10000}})
	if err := svc.ClosePeriod(ctx, "2026-12", 1); err != nil {
		t.Fatalf("12 月结转失败: %v", err)
	}
	if err := svc.CloseYear(ctx, "2026", 1); err != nil {
		t.Fatalf("年结失败: %v", err)
	}
	bs, err := svc.BalanceSheet(ctx, "2026-12")
	if err != nil {
		t.Fatalf("年结后资产负债表失败: %v", err)
	}
	if !bs.Balanced {
		t.Fatalf("年结后资产负债表不平: %+v", bs)
	}
	found := false
	for _, r := range bs.Equity {
		if r.Code == "4104" && r.AmountCent == 90000 {
			found = true
		}
		if r.Code == "3103" && r.AmountCent != 0 {
			t.Errorf("年结后 3103 应清零，实际 %+v", r)
		}
	}
	if !found {
		t.Fatalf("年结后 4104 应有 90000，实际 %+v", bs.Equity)
	}
	if err := svc.ReopenYear(ctx, "2026"); err != nil {
		t.Fatalf("反年结失败: %v", err)
	}
	bs, err = svc.BalanceSheet(ctx, "2026-12")
	if err != nil {
		t.Fatalf("反年结后资产负债表失败: %v", err)
	}
	for _, r := range bs.Equity {
		if r.Code == "4104" {
			t.Fatalf("反年结后 4104 应清零，实际 %+v", r)
		}
	}
}
