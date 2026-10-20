package chain

import (
	"testing"
	"time"

	"nextorder--git/internal/modules/finance"
	"nextorder--git/internal/modules/purchase"
	"nextorder--git/internal/modules/sales"
	"nextorder--git/internal/modules/stock"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// TestFullChain 把「采购下单 → 审核 → 生成入库单 → 入库记账 → 销售下单 → 出库 → 退货 →
// 生成应收应付 → 收款 → 核销 → 账龄 → 盘点 → 结账」串在一块真库里跑完，
// 每一步都断言跨模块的接缝（数量、金额、余额、流水），而不只是「接口没报错」。
//
// 跑法（不给 DSN 会 skip；skip 不等于通过）：
//
//	NEXORDER_TEST_ENGINE=mysql NEXORDER_MYSQL_DSN='root:123456@tcp(127.0.0.1:3306)/mysql' go test ./internal/chain/ -run FullChain -v
func TestFullChain(t *testing.T) {
	e := newEnv(t)
	today := time.Now().UTC().Format("2006-01-02")

	supplier := e.mkPartner(t, "SUP-CHAIN", 30)
	customer := e.mkPartner(t, "CUS-CHAIN", 30)
	wh := e.mkWarehouse(t, "WH-CHAIN")
	goods := e.mkGoods(t, "G-CHAIN", "fifo")

	// ---- 采购：10 件 × 50.00 元，税率 13% ----
	po, err := e.purchase.Save(e.ctx, 0, purchase.Form{
		DocDate: &today, SupplierID: supplier, WarehouseID: wh, OwnerID: idgen.ID(chainUser),
		Items: []purchase.ItemForm{{
			GoodsID: goods, UOM: "pcs", QtyMilli: 10000, UnitPriceMicro: 500000, TaxRateMicro: 130000,
		}},
	}, e.purActor(), e.sc)
	if err != nil {
		t.Fatalf("建采购订单失败: %v", err)
	}
	// 口径与各模块单测一致：TotalAmountCent 是含税合计（净额 50000 + 税 6500），不是净额。
	if po.TaxCent != 6500 || po.TotalAmountCent != 56500 {
		t.Errorf("采购合计口径不对：税=%d 分（期望 6500），含税合计=%d 分（期望 56500）", po.TaxCent, po.TotalAmountCent)
	}
	e.stepP(t, po.ID, "submit")
	e.stepP(t, po.ID, "approve")

	// ---- 由采购订单生成入库单并审核记账 ----
	pin, err := e.stock.GenerateFromUpstream(e.ctx,
		stock.GenerateForm{OriginDocType: "purchase_order", OriginDocID: po.ID, WarehouseID: wh}, e.sc, "chain-pin")
	if err != nil {
		t.Fatalf("从采购订单生成入库单失败: %v", err)
	}
	if pin.TotalQtyMilli != 10000 {
		t.Errorf("入库单数量=%d，应为上游订单的 10000", pin.TotalQtyMilli)
	}
	e.submitApproveDoc(t, pin.ID, "chain-pin")

	if got := e.stockQty(t, goods, wh); got != 10000 {
		t.Errorf("入库审核后库存=%d，期望 10000", got)
	}

	// ---- 销售：6 件 × 80.00 元，出库 ----
	so, err := e.sales.Save(e.ctx, 0, sales.Form{
		DocDate: &today, CustomerID: customer, WarehouseID: wh, OwnerID: idgen.ID(chainUser),
		Items: []sales.ItemForm{{
			GoodsID: goods, UOM: "pcs", QtyMilli: 6000, UnitPriceMicro: 800000, TaxRateMicro: 130000,
		}},
	}, e.salActor(), e.sc)
	if err != nil {
		t.Fatalf("建销售订单失败: %v", err)
	}
	e.stepS(t, so.ID, "submit")
	e.stepS(t, so.ID, "approve")

	sout, err := e.stock.GenerateFromUpstream(e.ctx,
		stock.GenerateForm{OriginDocType: "sales_order", OriginDocID: so.ID, WarehouseID: wh}, e.sc, "chain-sout")
	if err != nil {
		t.Fatalf("从销售订单生成出库单失败: %v", err)
	}
	e.submitApproveDoc(t, sout.ID, "chain-sout")
	if got := e.stockQty(t, goods, wh); got != 4000 {
		t.Errorf("出库后库存=%d，期望 4000", got)
	}

	// ---- 销售退货 2 件，并由退货单生成入库 ----
	if len(so.Items) == 0 {
		t.Fatal("销售订单没有明细行，退货无从取行号")
	}
	sret, err := e.sales.CreateReturn(e.ctx, so.ID, sales.ReturnForm{
		DocDate: &today, CustomerID: customer, WarehouseID: wh, Reason: "外箱破损", ReasonCode: "damage",
		Lines: []sales.ReturnLine{{LineID: so.Items[0].ID, QtyMilli: 2000}},
	}, e.salActor())
	if err != nil {
		t.Fatalf("建销售退货单失败: %v", err)
	}
	if sret.ReasonCode != "damage" {
		t.Errorf("退货原因代码没落库：期望 damage，实际 %q", sret.ReasonCode)
	}
	// 退货单要先进入已生效状态才能驱动库存 —— 这个动作入口原本不存在（本次补上）。
	e.stepReturnS(t, sret.ID, "submit")
	e.stepReturnS(t, sret.ID, "approve")
	sretIn, err := e.stock.GenerateFromUpstream(e.ctx,
		stock.GenerateForm{OriginDocType: "sales_return", OriginDocID: sret.ID, WarehouseID: wh}, e.sc, "chain-sret")
	if err != nil {
		t.Fatalf("从退货单生成入库单失败: %v", err)
	}
	e.submitApproveDoc(t, sretIn.ID, "chain-sret")
	if got := e.stockQty(t, goods, wh); got != 6000 {
		t.Errorf("退货入库后库存=%d，期望 6000", got)
	}

	// ---- 生成应收应付：金额必须等于源单据金额（合计的唯一主人是后端）----
	billsOut, err := e.finance.GenerateBills(e.ctx, e.finActor(),
		finance.GenerateForm{DocType: "sales_out", DocIDs: []idgen.ID{sout.ID}})
	if err != nil {
		t.Fatalf("从出库单生成应收失败: %v", err)
	}
	if len(billsOut.Created) != 1 {
		t.Fatalf("应收账单生成数=%d，期望 1（被拒名单=%v）", len(billsOut.Created), billsOut.Rejected)
	}
	rec := billsOut.Created[0]
	if rec.AmountCent != sout.TotalAmountCent {
		t.Errorf("应收金额=%d 分，出库单金额=%d 分，两边不一致", rec.AmountCent, sout.TotalAmountCent)
	}
	billsIn, err := e.finance.GenerateBills(e.ctx, e.finActor(),
		finance.GenerateForm{DocType: "purchase_in", DocIDs: []idgen.ID{pin.ID}})
	if err != nil {
		t.Fatalf("从入库单生成应付失败: %v", err)
	}
	if len(billsIn.Created) != 1 {
		t.Fatalf("应付账单生成数=%d，期望 1（被拒名单=%v）", len(billsIn.Created), billsIn.Rejected)
	}
	pay := billsIn.Created[0]
	e.stepFin(t, "bill", rec.ID, "submit")
	e.stepFin(t, "bill", rec.ID, "approve")
	e.stepFin(t, "bill", pay.ID, "submit")
	e.stepFin(t, "bill", pay.ID, "approve")

	// ---- 收款 300.00 元并核销应收 ----
	pmt, err := e.finance.CreatePayment(e.ctx, e.finActor(), finance.PaymentForm{
		PartnerID: customer, Direction: "receivable", DocDate: &today, AmountCent: 30000, Method: "transfer",
	})
	if err != nil {
		t.Fatalf("建收款单失败: %v", err)
	}
	e.stepFin(t, "payment", pmt.ID, "submit")
	e.stepFin(t, "payment", pmt.ID, "approve")
	if _, err := e.finance.CreateSettle(e.ctx, e.finActor(), finance.SettleForm{
		SettleType: "recv_from_pay", BillAID: rec.ID, PaymentID: pmt.ID, AmountCent: 30000, SettleDate: &today,
	}); err != nil {
		t.Fatalf("收款核销应收失败: %v", err)
	}
	back, err := e.finance.GetBill(e.ctx, rec.ID, e.sc)
	if err != nil {
		t.Fatalf("读回应收账单失败: %v", err)
	}
	if back.SettledCent != 30000 {
		t.Errorf("核销后 settled_cent=%d，期望 30000", back.SettledCent)
	}
	if got := e.billSettleSum(t, rec.ID); got != back.SettledCent {
		t.Errorf("账实分叉：账单 settled_cent=%d，但 Σbiz_settle=%d", back.SettledCent, got)
	}

	// ---- 账龄：合计必须等于「已生效账单的未核销余额」----
	aging, err := e.finance.Aging(e.ctx, finance.ListQuery{Family: "recv"}, e.sc)
	if err != nil {
		t.Fatalf("账龄查询失败: %v", err)
	}
	wantOpen := e.sum(t, `SELECT COALESCE(SUM(amount_cent - settled_cent),0) FROM biz_bill
		WHERE tenant_id = ? AND direction IN ('receivable','advance_recv') AND status IN ('approved','done','partially_done')`,
		dbtest.TenantID)
	if aging.Total.TotalCent != wantOpen {
		t.Errorf("账龄合计=%d 分，未核销余额=%d 分，两边不一致", aging.Total.TotalCent, wantOpen)
	}

	// ---- 盘点：实盘 5 件，审核后把库存调到 5000 并留下流水 ----
	st, err := e.stock.SaveStocktake(e.ctx, 0, stock.StocktakeForm{
		DocDate: sd(t, today), WarehouseID: wh, OwnerID: idgen.ID(chainUser),
		Items: []stock.StocktakeItemForm{{GoodsID: goods, ActualMilli: 5000}},
	}, e.sc)
	if err != nil {
		t.Fatalf("建盘点单失败: %v", err)
	}
	if _, err := e.stock.DoStocktakeAction(e.ctx, st.ID, "submit", stock.AuditOptions{Scope: e.sc}); err != nil {
		t.Fatalf("盘点提交失败: %v", err)
	}
	if _, err := e.stock.DoStocktakeAction(e.ctx, st.ID, "approve", stock.AuditOptions{Scope: e.sc}); err != nil {
		t.Fatalf("盘点审核失败: %v", err)
	}
	if got := e.stockQty(t, goods, wh); got != 5000 {
		t.Errorf("盘点后库存=%d，期望 5000", got)
	}

	// ---- 结账：封住本期后任何写入都必须被拦，反结账后才恢复 ----
	if err := e.finance.ClosePeriod(e.ctx, e.finActor(), today[:7], "月结"); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	if _, err := e.finance.CreateBill(e.ctx, e.finActor(), finance.BillForm{
		PartnerID: customer, Direction: "receivable", DocDate: &today, AmountCent: 1,
	}); err == nil {
		t.Error("已结账期间竟然还能新建账单（结账闸失效）")
	}
	if err := e.finance.ReopenPeriod(e.ctx, e.finActor(), today[:7]); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	if _, err := e.finance.CreateBill(e.ctx, e.finActor(), finance.BillForm{
		PartnerID: customer, Direction: "receivable", DocDate: &today, AmountCent: 100,
	}); err != nil {
		t.Errorf("反结账后仍不能建账单: %v", err)
	}

	// ---- 收尾不变式 ----
	if n := e.count(t, `SELECT COUNT(*) FROM biz_stock_ledger WHERE tenant_id = ?`, dbtest.TenantID); n == 0 {
		t.Fatal("库存流水一条都没有：整条链路其实没记账，后面的对账断言都是空的")
	}
	if n := e.count(t, `SELECT COUNT(*) FROM biz_settle WHERE tenant_id = ?`, dbtest.TenantID); n == 0 {
		t.Fatal("核销表为空，核销那一步其实没落库")
	}
	if diffs, err := e.stock.CheckLedgerBalance(e.ctx); err != nil {
		t.Fatalf("对账查询失败: %v", err)
	} else if len(diffs) > 0 {
		t.Errorf("台账与流水不平，%d 项差异，首项=%+v", len(diffs), diffs[0])
	}
	if n := e.count(t, `SELECT COUNT(*) FROM biz_stock WHERE tenant_id = ? AND qty_milli < 0`, dbtest.TenantID); n > 0 {
		t.Errorf("出现负库存 %d 行：出库/盘点没有被 CAS 挡住", n)
	}
	if n := e.count(t, `SELECT COUNT(*) FROM biz_bill b WHERE b.tenant_id = ? AND b.settled_cent <>
		(SELECT COALESCE(SUM(s.amount_cent),0) FROM biz_settle s WHERE s.tenant_id = b.tenant_id
		  AND (s.bill_a_id = b.id OR s.bill_b_id = b.id))`, dbtest.TenantID); n > 0 {
		t.Errorf("%d 张账单的 settled_cent 与 Σbiz_settle 不一致", n)
	}
}

// sd 把 YYYY-MM-DD 转成 stock.Date（盘点表单用的日期载体）。
func sd(t *testing.T, s string) stock.Date {
	t.Helper()
	d, err := stock.ParseDate(s)
	if err != nil {
		t.Fatalf("日期 %q 解析失败: %v", s, err)
	}
	return d
}
