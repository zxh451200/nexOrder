package invoice

import (
	"testing"
	"time"

	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 暂估入库的到票回冲：发票金额高于暂估价时，差额必须真正落到库存成本上。
// 这条用例是本轮补齐的核心——早先版本把勾稽金额限制在暂估价以内，diff 恒为 0，
// 「到票回冲」只剩一个永远不进的分支。
func TestEstimatedReceiptWriteoffWithoutStockGoesToCOGS(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC()
	for _, goods := range []int64{902, 903} {
		if err := f.db.Exec(`INSERT INTO biz_goods (id, tenant_id, code, name, unit, cost_method, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`,
			goods, dbtest.TenantID, "G-COGS-"+string(rune('A'+goods-902)), "已售商品", "件", "moving_avg", "1", now, now).Error; err != nil {
			t.Fatalf("建商品失败: %v", err)
		}
	}
	docID := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, true)
	inv := f.mkInvoice(t, DirectionInput, f.partner, 12000, "2026-10-23")
	if _, err := f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: docID, AmountCent: 12000, Settle: true}, f.sc); err != nil {
		t.Fatalf("暂估结清勾稽失败: %v", err)
	}
	f.act(t, inv.ID, docflow.ActionSubmit)
	v := f.act(t, inv.ID, docflow.ActionApprove)

	// 库存为 0 时不应再 409；差额全部进销售成本段。
	if len(v.Links) != 1 || v.Links[0].AdjustCent != 0 || v.Links[0].CogsCent != 2000 {
		t.Fatalf("库存为 0 时应全部记 COGS，实际 links=%+v", v.Links)
	}
	var invAmt, cogsAmt int64
	if err := f.db.Table("biz_invoice_adjust").
		Select("COALESCE(SUM(amount_cent),0) AS inv, COALESCE(SUM(cogs_cent),0) AS cogs").
		Where("tenant_id = ? AND invoice_id = ?", dbtest.TenantID, int64(inv.ID)).
		Row().Scan(&invAmt, &cogsAmt); err != nil {
		t.Fatalf("查调整行失败: %v", err)
	}
	if invAmt != 0 || cogsAmt != 2000 {
		t.Fatalf("调整行应 库存 0 / COGS 2000，实际 %d/%d", invAmt, cogsAmt)
	}
	var ledger int64
	if err := f.db.Table("biz_stock_ledger").
		Where("tenant_id = ? AND doc_type = ? AND origin_doc_type = ?", dbtest.TenantID, "cost_adjust", "invoice").
		Count(&ledger).Error; err != nil {
		t.Fatalf("查调价流水失败: %v", err)
	}
	if ledger != 0 {
		t.Fatalf("库存为 0 时不应写库存调价流水，实际 %d 条", ledger)
	}

	// 反审核只恢复单据标记与勾稽汇总，不碰不存在的库存流水。
	f.act(t, inv.ID, docflow.ActionUnapprove)
	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 0 || !estimated {
		t.Fatalf("反审核后应 invoiced=0 estimated=true，实际 %d/%v", invoiced, estimated)
	}
}

func TestEstimatedReceiptWriteoffRevaluesCost(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC()
	for _, goods := range []int64{900, 901} {
		if err := f.db.Exec(`INSERT INTO biz_goods (id, tenant_id, code, name, unit, cost_method, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`,
			goods, dbtest.TenantID, "G-INV-"+string(rune('A'+goods-900)), "发票商品", "件", "moving_avg", "1", now, now).Error; err != nil {
			t.Fatalf("建商品失败: %v", err)
		}
		stockID, err := idgen.Next()
		if err != nil {
			t.Fatalf("取台账主键失败: %v", err)
		}
		if err := f.db.Exec(`INSERT INTO biz_stock (id, tenant_id, goods_id, warehouse_id, batch_id, qty_milli, avg_unit_cost_micro, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`,
			int64(stockID), dbtest.TenantID, goods, 501, 0, 1000, 500000, now, now).Error; err != nil {
			t.Fatalf("建台账失败: %v", err)
		}
	}

	docID := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, true)
	inv := f.mkInvoice(t, DirectionInput, f.partner, 12000, "2026-10-22")
	if _, err := f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: docID, AmountCent: 12000, Settle: true}, f.sc); err != nil {
		t.Fatalf("暂估结清勾稽失败: %v", err)
	}
	f.act(t, inv.ID, docflow.ActionSubmit)
	f.act(t, inv.ID, docflow.ActionApprove)

	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 12000 || estimated {
		t.Fatalf("结清后应 invoiced=12000 estimated=false，实际 %d/%v", invoiced, estimated)
	}
	var adjustSum int64
	if err := f.db.Table("biz_invoice_adjust").Select("COALESCE(SUM(amount_cent),0)").
		Where("tenant_id = ? AND invoice_id = ?", dbtest.TenantID, int64(inv.ID)).Scan(&adjustSum).Error; err != nil {
		t.Fatalf("查调整行失败: %v", err)
	}
	if adjustSum != 2000 {
		t.Fatalf("到票差额应为 2000 分，实际 %d", adjustSum)
	}
	for _, goods := range []int64{900, 901} {
		var avg int64
		if err := f.db.Table("biz_stock").Select("avg_unit_cost_micro").
			Where("tenant_id = ? AND goods_id = ? AND warehouse_id = 501 AND batch_id = 0",
				dbtest.TenantID, goods).Scan(&avg).Error; err != nil {
			t.Fatalf("查单价失败: %v", err)
		}
		if avg != 600000 {
			t.Fatalf("商品 %d 到票后单价应为 600000，实际 %d", goods, avg)
		}
	}
	// 调价流水合计必须等于差额，且数量为 0。
	var ledgerSum int64
	var ledgerQty int64
	if err := f.db.Table("biz_stock_ledger").
		Select("COALESCE(SUM(amount_cent),0) AS amount, COALESCE(SUM(qty_milli),0) AS qty").
		Where("tenant_id = ? AND doc_type = ? AND origin_doc_type = ?", dbtest.TenantID, "cost_adjust", "invoice").
		Row().Scan(&ledgerSum, &ledgerQty); err != nil {
		t.Fatalf("查调价流水失败: %v", err)
	}
	if ledgerSum != 2000 || ledgerQty != 0 {
		t.Fatalf("调价流水应金额 2000、数量 0，实际 %d/%d", ledgerSum, ledgerQty)
	}

	// 反审核：成本回到暂估价，单据重新标记暂估。
	f.act(t, inv.ID, docflow.ActionUnapprove)
	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 0 || !estimated {
		t.Fatalf("反审核后应 invoiced=0 estimated=true，实际 %d/%v", invoiced, estimated)
	}
	for _, goods := range []int64{900, 901} {
		var avg int64
		if err := f.db.Table("biz_stock").Select("avg_unit_cost_micro").
			Where("tenant_id = ? AND goods_id = ? AND warehouse_id = 501 AND batch_id = 0",
				dbtest.TenantID, goods).Scan(&avg).Error; err != nil {
			t.Fatalf("查单价失败: %v", err)
		}
		if avg != 500000 {
			t.Fatalf("反审核后商品 %d 单价应回到 500000，实际 %d", goods, avg)
		}
	}
}
