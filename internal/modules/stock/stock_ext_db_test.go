package stock

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 本文件覆盖本轮新增的三条核心链路：成本调价、组装/拆装、库位与分量盘点。
// 全部打真库（sqlmock 不执行 SQL，证不了 CAS 与成本层），没有 DSN 时 dbtest.Open 会 skip。

func mkLocation(t *testing.T, db *gorm.DB, wh idgen.ID, code string) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取库位主键失败: %v", err)
	}
	now := time.Now().UTC()
	if err := db.Table("biz_warehouse_location").Create(map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "warehouse_id": int64(wh),
		"code": code, "name": "库位 " + code, "zone": "A", "sort": 1, "status": "1",
		"created_at": now, "updated_at": now,
	}).Error; err != nil {
		t.Fatalf("建库位失败: %v", err)
	}
	return idgen.ID(id)
}

func stockValueCent(t *testing.T, db *gorm.DB, goods, wh, batch idgen.ID) int64 {
	t.Helper()
	var v int64
	if err := db.Table("biz_stock_ledger").Select("COALESCE(SUM(amount_cent),0)").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ?",
			dbtest.TenantID, int64(wh), int64(goods), int64(batch)).Scan(&v).Error; err != nil {
		t.Fatalf("查流水金额失败: %v", err)
	}
	return v
}

func TestCostAdjustRevaluesAndRestores(t *testing.T) {
	for _, method := range []string{costMovingAvg, costFIFO} {
		t.Run(method, func(t *testing.T) {
			db := dbtest.Open(t)
			svc := NewService(db)
			goods := mkGoods(t, db, "G-CA-"+method, "调价件"+method, method, 0)
			wh := mkWarehouse(t, db, "W-CA-"+method)

			// 10 元 × 100 = 1000 元
			auditIn(t, svc, wh, goods, 100_000, 100_000, docOpening)
			if got := stockQty(t, db, goods, wh, 0); got != 100_000 {
				t.Fatalf("期初后数量应为 100000，实际 %d", got)
			}
			if got := stockValueCent(t, db, goods, wh, 0); got != 100_000 {
				t.Fatalf("期初后价值应为 100000 分，实际 %d", got)
			}

			doc, err := svc.SaveCostAdjust(testCtx(), 0, CostAdjustForm{
				DocDate:     MakeDate(time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)),
				WarehouseID: wh, Reason: "重估",
				Items: []CostAdjustItemForm{{GoodsID: goods, NewCostMicro: 120_000}},
			}, allScope())
			if err != nil {
				t.Fatalf("保存调价单失败: %v", err)
			}
			if doc.TotalAdjustCent != 20_000 {
				t.Fatalf("调价金额应为 20000 分，实际 %d", doc.TotalAdjustCent)
			}
			if _, err := svc.DoCostAdjustAction(testCtx(), doc.ID, docflow.ActionSubmit, AuditOptions{Scope: allScope()}); err != nil {
				t.Fatalf("提交调价单失败: %v", err)
			}
			if _, err := svc.DoCostAdjustAction(testCtx(), doc.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()}); err != nil {
				t.Fatalf("审核调价单失败: %v", err)
			}

			var avg int64
			if err := db.Table("biz_stock").Select("avg_unit_cost_micro").
				Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = 0",
					dbtest.TenantID, int64(wh), int64(goods)).Scan(&avg).Error; err != nil {
				t.Fatalf("查台账单价失败: %v", err)
			}
			if avg != 120_000 {
				t.Fatalf("调价后台账单价应为 120000，实际 %d", avg)
			}
			if got := stockValueCent(t, db, goods, wh, 0); got != 120_000 {
				t.Fatalf("调价后流水价值应为 120000 分，实际 %d", got)
			}
			if method == costFIFO {
				var layerCost int64
				if err := db.Table("biz_stock_cost_layer").Select("COALESCE(MAX(unit_cost_micro),0)").
					Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND qty_left_milli > 0",
						dbtest.TenantID, int64(wh), int64(goods)).Scan(&layerCost).Error; err != nil {
					t.Fatalf("查成本层失败: %v", err)
				}
				if layerCost != 120_000 {
					t.Fatalf("FIFO 成本层单价应同步到 120000，实际 %d", layerCost)
				}
			}
			requireBalanced(t, svc)

			// 反审核：单价回到 10 元，数量不变，Σ流水仍然与台账一致。
			if _, err := svc.DoCostAdjustAction(testCtx(), doc.ID, docflow.ActionUnapprove, AuditOptions{Scope: allScope()}); err != nil {
				t.Fatalf("反审核调价单失败: %v", err)
			}
			if err := db.Table("biz_stock").Select("avg_unit_cost_micro").
				Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = 0",
					dbtest.TenantID, int64(wh), int64(goods)).Scan(&avg).Error; err != nil {
				t.Fatalf("反审核后查单价失败: %v", err)
			}
			if avg != 100_000 {
				t.Fatalf("反审核后单价应回到 100000，实际 %d", avg)
			}
			if got := stockQty(t, db, goods, wh, 0); got != 100_000 {
				t.Fatalf("调价不应改变数量，实际 %d", got)
			}
			if got := stockValueCent(t, db, goods, wh, 0); got != 100_000 {
				t.Fatalf("反审核后价值应回到 100000 分，实际 %d", got)
			}
			requireBalanced(t, svc)
		})
	}
}

func TestAssemblyPostsAndReverses(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	wh := mkWarehouse(t, db, "W-ASM")
	loc := mkLocation(t, db, wh, "A-01")
	component := mkGoods(t, db, "G-COMP", "组件", costMovingAvg, 0)
	product := mkGoods(t, db, "G-PROD", "成品", costMovingAvg, 0)

	// 组件 10 个 × 5 元；成品没有库存。
	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)),
		DocType: docOpening, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: component, QtyMilli: 10_000, CostMicro: 50_000, UnitPriceMicro: 50_000, LocationID: loc}},
	})
	submitOK(t, svc, v.ID)
	approveOK(t, svc, v.ID)

	bom, err := svc.SaveBOM(testCtx(), 0, BOMForm{
		Code: "BOM-PROD", GoodsID: product, Name: "成品配方", OutputQtyMilli: 1000, Enabled: true,
		Items: []BOMItemForm{{GoodsID: component, QtyMilli: 2000}},
	})
	if err != nil {
		t.Fatalf("保存物料清单失败: %v", err)
	}

	asm, err := svc.SaveAssembly(testCtx(), 0, AssemblyForm{
		DocDate: MakeDate(time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)),
		DocType: docAssembly, WarehouseID: wh, LocationID: loc, BOMID: bom.ID, QtyMilli: 3000,
	}, allScope())
	if err != nil {
		t.Fatalf("保存组装单失败: %v", err)
	}
	if _, err := svc.DoAssemblyAction(testCtx(), asm.ID, docflow.ActionSubmit, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("提交组装单失败: %v", err)
	}
	if _, err := svc.DoAssemblyAction(testCtx(), asm.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("审核组装单失败: %v", err)
	}

	// 2 个组件做 1 个成品：组装 3 个成品应消耗 6 个组件。
	if got := stockQty(t, db, component, wh, 0); got != 4_000 {
		t.Fatalf("组件剩余应为 4000，实际 %d", got)
	}
	if got := stockQty(t, db, product, wh, 0); got != 3_000 {
		t.Fatalf("成品应为 3000，实际 %d", got)
	}
	var avg int64
	if err := db.Table("biz_stock").Select("avg_unit_cost_micro").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = 0",
			dbtest.TenantID, int64(wh), int64(product)).Scan(&avg).Error; err != nil {
		t.Fatalf("查成品单价失败: %v", err)
	}
	// 6 个组件 × 5 元 = 30 元，摊到 3 个成品 = 10 元/个。
	if avg != 100_000 {
		t.Fatalf("成品成本应为 100000 micro，实际 %d", avg)
	}
	var locLedger int64
	if err := db.Table("biz_stock_ledger").Where("tenant_id = ? AND doc_id = ? AND location_id = ?",
		dbtest.TenantID, int64(asm.ID), int64(loc)).Count(&locLedger).Error; err != nil {
		t.Fatalf("查组装流水库位失败: %v", err)
	}
	if locLedger == 0 {
		t.Fatal("组装流水没有落库位")
	}
	requireBalanced(t, svc)

	// 红冲后数量全部还原。
	if _, err := svc.DoAssemblyAction(testCtx(), asm.ID, docflow.ActionReverse, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("红冲组装单失败: %v", err)
	}
	if got := stockQty(t, db, component, wh, 0); got != 10_000 {
		t.Fatalf("红冲后组件应回到 10000，实际 %d", got)
	}
	if got := stockQty(t, db, product, wh, 0); got != 0 {
		t.Fatalf("红冲后成品应为 0，实际 %d", got)
	}
	requireBalanced(t, svc)
}

func TestLocationBalanceAndPartialStocktake(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	wh := mkWarehouse(t, db, "W-LOC")
	loc := mkLocation(t, db, wh, "B-02")
	goodsA := mkGoods(t, db, "G-LOC-A", "库位件 A", costMovingAvg, 0)
	goodsB := mkGoods(t, db, "G-LOC-B", "库位件 B", costMovingAvg, 0)
	catID, _ := idgen.Next()
	if err := db.Table("biz_category").Create(map[string]any{
		"id": int64(catID), "tenant_id": dbtest.TenantID, "name": "分类 A", "status": "1", "sort": 1,
		"created_at": time.Now().UTC(), "updated_at": time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("建分类失败: %v", err)
	}
	if err := db.Table("biz_goods").Where("id = ?", int64(goodsA)).Update("category_id", int64(catID)).Error; err != nil {
		t.Fatalf("回写商品分类失败: %v", err)
	}

	for _, g := range []idgen.ID{goodsA, goodsB} {
		v := saveDocOK(t, svc, DocForm{
			DocDate: MakeDate(time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)),
			DocType: docOpening, WarehouseID: wh,
			Items: []DocItemForm{{GoodsID: g, QtyMilli: 5_000, CostMicro: 100_000, UnitPriceMicro: 100_000, LocationID: loc}},
		})
		submitOK(t, svc, v.ID)
		approveOK(t, svc, v.ID)
	}

	list, total, err := svc.ListLocationBalances(testCtx(), LocationBalanceQuery{Warehouse: wh, Page: 1, PageSize: 10, OnlyQty: true})
	if err != nil {
		t.Fatalf("查库位结存失败: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("应有 2 条库位结存，实际 total=%d len=%d", total, len(list))
	}
	for _, r := range list {
		if r.LocationID != loc || r.QtyMilli != 5_000 {
			t.Fatalf("库位结存不对: %+v", r)
		}
	}

	cands, err := svc.stocktakeCandidates(testCtx(), wh, "category", idgen.ID(catID), "", false, 100)
	if err != nil {
		t.Fatalf("查盘点候选失败: %v", err)
	}
	if len(cands) != 1 || cands[0].GoodsID != goodsA {
		t.Fatalf("按分类盘点应只出现 A，实际 %+v", cands)
	}
}
