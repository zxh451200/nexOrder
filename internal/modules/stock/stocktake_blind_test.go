package stock

import (
	"testing"
	"time"

	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
)

// 盲盘（blind）用例：账面与差异在草稿/已提交阶段必须对接口调用方不可见，
// 审核生效后才按真实值返回；非盲盘与盲盘开关的修改都不受影响。
//
// 跑法（与 stock_db_test.go 相同，不给 DSN 就 skip）：
//
//	NEXORDER_MYSQL_DSN='root:123456@tcp(127.0.0.1:3306)/mysql' go test ./internal/modules/stock/ -run 'Blind'
//	NEXORDER_TEST_ENGINE=postgres NEXORDER_PG_DSN='host=127.0.0.1 user=postgres password=123456 dbname=postgres port=5432 sslmode=disable' go test ./internal/modules/stock/ -run 'Blind'

// requireBlindMasked 断言一张盲盘单在当前状态下没有泄露账面与差异。
func requireBlindMasked(t *testing.T, v *StocktakeView, wantActual int64) {
	t.Helper()
	if !v.Blind {
		t.Fatalf("盘点单 %s 的 blind 应为 true", v.Code)
	}
	if !v.BlindHidden {
		t.Fatalf("盘点单 %s 状态 %s 时应标记 blindHidden", v.Code, v.Status)
	}
	if v.DiffLines != 0 || v.DiffAmountCent != 0 {
		t.Fatalf("盲盘未审核时汇总差异必须清零，实际 diffLines=%d diffAmountCent=%d", v.DiffLines, v.DiffAmountCent)
	}
	if len(v.Items) != 1 {
		t.Fatalf("盘点明细应为 1 行，实际 %d", len(v.Items))
	}
	it := v.Items[0]
	if !it.Hidden {
		t.Fatalf("盲盘未审核时明细应标记 hidden")
	}
	if it.BookMilli != 0 || it.DiffMilli != 0 || it.DiffAmountCent != 0 {
		t.Fatalf("盲盘未审核时账面/差异必须为 0，实际 book=%d diff=%d diffAmount=%d",
			it.BookMilli, it.DiffMilli, it.DiffAmountCent)
	}
	if it.ActualMilli != wantActual {
		t.Fatalf("实盘数量应为 %d，实际 %d", wantActual, it.ActualMilli)
	}
}

// TestBlindStocktakeHidesBookUntilApproved 盲盘全生命周期：
// 保存（草稿）-> 详情/列表 -> 修改 -> 提交 -> 驳回 -> 重提，账面与差异始终为 0；
// 审核后同一张单必须返回真实账面与差异。
func TestBlindStocktakeHidesBookUntilApproved(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-BLIND", "盲盘件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-BLIND")
	auditIn(t, svc, wh, goods, 10_000, 1_000_000, docPurchaseIn)

	form := StocktakeForm{
		DocDate: MakeDate(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)), WarehouseID: wh, Blind: true,
		Items: []StocktakeItemForm{{GoodsID: goods, ActualMilli: 8_000}},
	}
	v, err := svc.SaveStocktake(testCtx(), 0, form, allScope())
	if err != nil {
		t.Fatalf("保存盲盘单失败: %v", err)
	}
	requireBlindMasked(t, v, 8_000)

	got, err := svc.GetStocktake(testCtx(), v.ID, allScope())
	if err != nil {
		t.Fatalf("查盲盘单详情失败: %v", err)
	}
	requireBlindMasked(t, got, 8_000)

	list, total, err := svc.ListStocktakes(testCtx(), StocktakeListQuery{Page: 1, PageSize: 10, Scope: allScope()})
	if err != nil {
		t.Fatalf("查盘点列表失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("盘点列表应只有 1 张单，实际 total=%d len=%d", total, len(list))
	}
	requireBlindMasked(t, &list[0], 8_000)

	// 草稿可以改实盘数量，盲盘标记保持。
	form.Items[0].ID = v.Items[0].ID
	form.Items[0].ActualMilli = 9_000
	upd, err := svc.SaveStocktake(testCtx(), v.ID, form, allScope())
	if err != nil {
		t.Fatalf("修改盲盘单失败: %v", err)
	}
	requireBlindMasked(t, upd, 9_000)

	sub, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionSubmit, AuditOptions{Scope: allScope()})
	if err != nil {
		t.Fatalf("提交盲盘单失败: %v", err)
	}
	if sub.Status != docflow.StatusSubmitted {
		t.Fatalf("提交后状态应为 submitted，实际 %s", sub.Status)
	}
	requireBlindMasked(t, sub, 9_000)
	if again, err := svc.GetStocktake(testCtx(), v.ID, allScope()); err != nil {
		t.Fatalf("提交后再查详情失败: %v", err)
	} else {
		requireBlindMasked(t, again, 9_000)
	}

	// 驳回后回到可编辑状态，账面/差异仍不能解密，否则改完照抄账面即可。
	rejected, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionReject, AuditOptions{Scope: allScope()})
	if err != nil {
		t.Fatalf("驳回盲盘单失败: %v", err)
	}
	if rejected.Status != docflow.StatusRejected {
		t.Fatalf("驳回后状态应为 rejected，实际 %s", rejected.Status)
	}
	requireBlindMasked(t, rejected, 9_000)
	if _, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionSubmit, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("驳回后重新提交失败: %v", err)
	}

	// 审核生效：账面 10.000、实盘 9.000，差异 -1.000（-100.00 元），必须真实返回。
	ap, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()})
	if err != nil {
		t.Fatalf("审核盲盘单失败: %v", err)
	}
	if ap.Status != docflow.StatusApproved {
		t.Fatalf("审核后状态应为 approved，实际 %s", ap.Status)
	}
	if ap.BlindHidden {
		t.Fatalf("审核后不应再标记 blindHidden")
	}
	if !ap.Blind {
		t.Fatalf("审核后 blind 标记应保留")
	}
	if len(ap.Items) != 1 {
		t.Fatalf("盘点明细应为 1 行，实际 %d", len(ap.Items))
	}
	it := ap.Items[0]
	if it.Hidden {
		t.Errorf("审核后明细不应标记 hidden")
	}
	if it.BookMilli != 10_000 || it.DiffMilli != -1_000 || it.DiffAmountCent != -10_000 {
		t.Errorf("审核后应返回真实账面/差异，实际 book=%d diff=%d diffAmount=%d",
			it.BookMilli, it.DiffMilli, it.DiffAmountCent)
	}
	if ap.DiffLines != 1 || ap.DiffAmountCent != -10_000 {
		t.Errorf("审核后汇总差异应为 1 行 / -10000 分，实际 %d / %d", ap.DiffLines, ap.DiffAmountCent)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 9_000 {
		t.Fatalf("审核后台账应为 9000，实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, wh, 0); got != 9_000 {
		t.Fatalf("审核后 Σ流水应为 9000，实际 %d", got)
	}
	requireBalanced(t, svc)
}

// TestStocktakeNonBlindShowsBookAndBlindToggle 非盲盘默认立即返回账面与差异；
// 草稿上把 blind 打开后立即遮蔽，且标记确实落库（更新时允许改）。
func TestStocktakeNonBlindShowsBookAndBlindToggle(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-NBLIND", "明盘件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-NBLIND")
	auditIn(t, svc, wh, goods, 10_000, 1_000_000, docPurchaseIn)

	form := StocktakeForm{
		DocDate: MakeDate(time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)), WarehouseID: wh,
		Items: []StocktakeItemForm{{GoodsID: goods, ActualMilli: 12_000}},
	}
	v, err := svc.SaveStocktake(testCtx(), 0, form, allScope())
	if err != nil {
		t.Fatalf("保存非盲盘单失败: %v", err)
	}
	if v.Blind || v.BlindHidden {
		t.Fatalf("非盲盘不应标记 blind/blindHidden，实际 %v/%v", v.Blind, v.BlindHidden)
	}
	it := v.Items[0]
	if it.Hidden {
		t.Errorf("非盲盘明细不应标记 hidden")
	}
	if it.BookMilli != 10_000 || it.DiffMilli != 2_000 || it.DiffAmountCent != 20_000 {
		t.Errorf("非盲盘应直接返回账面/差异，实际 book=%d diff=%d diffAmount=%d",
			it.BookMilli, it.DiffMilli, it.DiffAmountCent)
	}
	if v.DiffLines != 1 || v.DiffAmountCent != 20_000 {
		t.Errorf("非盲盘汇总差异应为 1 行 / 20000 分，实际 %d / %d", v.DiffLines, v.DiffAmountCent)
	}

	form.Blind = true
	form.Items[0].ID = it.ID
	upd, err := svc.SaveStocktake(testCtx(), v.ID, form, allScope())
	if err != nil {
		t.Fatalf("更新盘点单为盲盘失败: %v", err)
	}
	requireBlindMasked(t, upd, 12_000)

	var row Stocktake
	if err := db.Where("tenant_id = ? AND id = ?", dbtest.TenantID, int64(v.ID)).First(&row).Error; err != nil {
		t.Fatalf("查盘点单落库结果失败: %v", err)
	}
	if !row.Blind {
		t.Fatalf("blind 标记没有落库")
	}
}
