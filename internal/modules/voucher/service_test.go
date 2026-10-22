package voucher

import (
	"context"
	"strings"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

func testCtx() context.Context { return tenant.With(context.Background(), idgen.ID(dbtest.TenantID)) }

func allScope() *datascope.Scope { return &datascope.Scope{All: true, UserID: 1} }

func TestLinesForMapsDirections(t *testing.T) {
	s := &Service{}
	pay := s.linesFor("payment", sourceRow{Code: "PM-1", Direction: "receivable", AmountCent: 100}, 0, 0)
	if len(pay) != 2 || pay[0].AccountCode != accBank.Code || pay[1].AccountCode != accAR.Code {
		t.Fatalf("收款应 借银行/贷应收，实际 %+v", pay)
	}
	income := s.linesFor("expense", sourceRow{Code: "EX-1", Kind: "income", AmountCent: 100}, 0, 0)
	if len(income) != 2 || income[0].AccountCode != accBank.Code || income[1].AccountCode != accOtherIncome.Code {
		t.Fatalf("其他收入应 借银行/贷其他业务收入，实际 %+v", income)
	}
	neg := s.linesFor("purchase_in", sourceRow{Code: "IN-1", AmountCent: -100}, 0, 0)
	if neg[0].AccountCode != accAP.Code || neg[0].DebitCent != 100 || neg[1].AccountCode != accInventory.Code || neg[1].CreditCent != 100 {
		t.Fatalf("负数金额应自动换借贷方向，实际 %+v", neg)
	}
}

func TestGenerateAndExport(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	id, _ := idgen.Next()
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO biz_stock_doc
		(id, tenant_id, code, doc_date, status, owner_id, dept_id, period, total_qty_milli, total_amount_cent,
		 doc_type, warehouse_id, partner_id, estimated, invoiced_cent, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(id), dbtest.TenantID, "IN-VCH-1", "2026-11-01", "approved", 1, 10, "2026-11",
		1000, 10000, "purchase_in", 1, 2, false, 0, now, now).Error; err != nil {
		t.Fatalf("插入入库单失败: %v", err)
	}

	res, err := svc.Generate(ctx, GenerateForm{DocType: "purchase_in", DocIDs: []idgen.ID{idgen.ID(id)}}, allScope())
	if err != nil {
		t.Fatalf("生成凭证失败: %v", err)
	}
	if len(res.Generated) != 1 || len(res.Generated[0].Items) != 2 {
		t.Fatalf("应生成 1 张两行凭证，实际 %+v", res)
	}
	v := res.Generated[0]
	if v.TotalDebitCent != 10000 || v.TotalCreditCent != 10000 {
		t.Fatalf("借贷不平: %+v", v)
	}
	if v.Items[0].AccountCode != accInventory.Code || v.Items[1].AccountCode != accAP.Code {
		t.Fatalf("采购入库科目不对: %+v", v.Items)
	}

	// 幂等：同一单据再生成一次应进 skipped，而不是第二张凭证。
	res2, err := svc.Generate(ctx, GenerateForm{DocType: "purchase_in", DocIDs: []idgen.ID{idgen.ID(id)}}, allScope())
	if err != nil {
		t.Fatalf("重复生成失败: %v", err)
	}
	if len(res2.Generated) != 0 || len(res2.Skipped) != 1 || res2.Skipped[0].Reason != "已生成凭证" {
		t.Fatalf("重复生成应跳过，实际 %+v", res2)
	}

	data, name, err := svc.ExportCSV(ctx, []idgen.ID{v.ID})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if !strings.HasPrefix(name, "voucher-") || !strings.HasSuffix(name, ".csv") {
		t.Fatalf("文件名不对: %s", name)
	}
	body := string(data)
	if !strings.HasPrefix(body, "\xEF\xBB\xBF") || !strings.Contains(body, "1405") || !strings.Contains(body, "2202") || !strings.Contains(body, "100.00") {
		t.Fatalf("CSV 内容不对: %s", body)
	}
	if got, err := svc.Get(ctx, v.ID); err != nil || got.Status != "exported" {
		t.Fatalf("导出后状态应为 exported，实际 %+v / %v", got, err)
	}
	if err := svc.Delete(ctx, []idgen.ID{v.ID}); err == nil {
		t.Fatal("已导出凭证不应允许删除")
	}
}

func TestYuan(t *testing.T) {
	cases := map[int64]string{0: "0.00", 5: "0.05", 100: "1.00", -1234: "-12.34"}
	for in, want := range cases {
		if got := yuan(in); got != want {
			t.Errorf("yuan(%d) = %s，期望 %s", in, got, want)
		}
	}
}

func TestSalesVoucherIncludesCOGS(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	id, _ := idgen.Next()
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO biz_stock_doc
		(id, tenant_id, code, doc_date, status, owner_id, dept_id, period, total_qty_milli, total_amount_cent,
		 doc_type, warehouse_id, partner_id, estimated, invoiced_cent, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(id), dbtest.TenantID, "OUT-VCH-1", "2026-11-02", "approved", 1, 10, "2026-11",
		1000, 20000, "sales_out", 1, 2, false, 0, now, now).Error; err != nil {
		t.Fatalf("插入销售出库失败: %v", err)
	}
	ledgerID, _ := idgen.Next()
	if err := db.Exec(`INSERT INTO biz_stock_ledger
		(id, tenant_id, doc_type, doc_id, doc_code, line_id, goods_id, warehouse_id, batch_id, qty_milli,
		 before_milli, after_milli, unit_cost_micro, amount_cent, origin_doc_type, origin_doc_id, owner_id, dept_id, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(ledgerID), dbtest.TenantID, "sales_out", int64(id), "OUT-VCH-1", 0, 1, 1, 0, -1000,
		2000, 1000, 80000, -8000, "", 0, 1, 10, now, now).Error; err != nil {
		t.Fatalf("插入成本流水失败: %v", err)
	}
	res, err := svc.Generate(ctx, GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{idgen.ID(id)}}, allScope())
	if err != nil {
		t.Fatalf("生成销售凭证失败: %v", err)
	}
	if len(res.Generated) != 1 || len(res.Generated[0].Items) != 4 {
		t.Fatalf("销售凭证应 4 行（收入/AR/成本/库存），实际 %+v", res)
	}
	if res.Generated[0].Items[2].AccountCode != accCOGS.Code || res.Generated[0].Items[2].DebitCent != 8000 {
		t.Fatalf("COGS 行不对: %+v", res.Generated[0].Items)
	}
}

func TestManualVoucherApprovalFlow(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := testCtx()
	v, err := svc.CreateManual(ctx, ManualForm{
		VoucherDate: "2026-11-05", Summary: "手工调整",
		Items: []ManualItemForm{
			{AccountCode: "1002", AccountName: "银行存款", DebitCent: 10000},
			{AccountCode: "4001", AccountName: "实收资本", CreditCent: 10000},
		},
	})
	if err != nil {
		t.Fatalf("录入手工凭证失败: %v", err)
	}
	if v.Status != "draft" || len(v.Items) != 2 {
		t.Fatalf("手工凭证应为草稿两行，实际 %+v", v)
	}
	if _, _, err := svc.ExportCSV(ctx, []idgen.ID{v.ID}); err == nil {
		t.Fatal("手工凭证未审核不应允许导出")
	}
	if _, err := svc.Act(ctx, v.ID, "submit"); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := svc.Act(ctx, v.ID, "approve"); err != nil {
		t.Fatalf("审核失败: %v", err)
	}
	if _, _, err := svc.ExportCSV(ctx, []idgen.ID{v.ID}); err != nil {
		t.Fatalf("审核后导出失败: %v", err)
	}
}

func TestManualVoucherRejectsUnbalanced(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	_, err := svc.CreateManual(testCtx(), ManualForm{
		VoucherDate: "2026-11-05", Summary: "不平",
		Items: []ManualItemForm{
			{AccountCode: "1002", DebitCent: 100},
			{AccountCode: "4001", CreditCent: 99},
		},
	})
	if err == nil {
		t.Fatal("借贷不平必须拒绝")
	}
}
