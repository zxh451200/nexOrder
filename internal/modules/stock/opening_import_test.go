package stock

import (
	"bytes"
	"context"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/excel"
	"nextorder--git/pkg/idgen"
)

// 期初导入必须走「期初建账」单据：数量、流水、成本层由 postDoc 一并落库。
// 这里验证 happy path 与「同一 (仓库, 商品) 不能导第二遍」。

func openingFixture(t *testing.T) (*Service, *datascope.Scope, context.Context, string, string) {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	sc := &datascope.Scope{All: true, UserID: 1}
	now := time.Now().UTC()

	whCode, goodsCode := "WH-OPEN", "G-OPEN"
	whID, _ := idgen.Next()
	if err := db.WithContext(ctx).Table("biz_warehouse").Create(map[string]any{
		"id": int64(whID), "tenant_id": dbtest.TenantID, "code": whCode, "name": "期初仓",
		"status": "1", "created_at": now, "updated_at": now,
	}).Error; err != nil {
		t.Fatalf("插入仓库失败: %v", err)
	}
	gID, _ := idgen.Next()
	if err := db.WithContext(ctx).Table("biz_goods").Create(map[string]any{
		"id": int64(gID), "tenant_id": dbtest.TenantID, "code": goodsCode, "name": "期初商品",
		"unit": "pcs", "cost_method": "fifo", "status": "1", "safety_stock_milli": 0,
		"created_at": now, "updated_at": now,
	}).Error; err != nil {
		t.Fatalf("插入商品失败: %v", err)
	}
	return NewService(db), sc, ctx, whCode, goodsCode
}

func TestOpeningParseValidates(t *testing.T) {
	data := buildXLSXRows(t, openingHeader, [][]any{
		{"WH-1", "G-1", "10.5", "12.5", "", ""},
		{"", "G-1", "1", "1", "", ""},
		{"WH-1", "", "1", "1", "", ""},
		{"WH-1", "G-1", "0", "1", "", ""},
		{"WH-1", "G-1", "1", "-1", "", ""},
		{"WH-1", "G-1", "1", "1.23456", "", ""},
	})
	rows, errs, err := ParseOpeningImport(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(rows) != 1 || rows[0].qtyMilli != 10500 || rows[0].costMicro != 125000 {
		t.Fatalf("解析结果不对: %+v", rows)
	}
	if len(errs) != 5 {
		t.Fatalf("应有 5 条行级错误，实际 %d: %+v", len(errs), errs)
	}
}

func TestImportOpeningCreatesApprovedDocAndStock(t *testing.T) {
	svc, sc, ctx, whCode, goodsCode := openingFixture(t)
	rows := []openingRow{
		{row: 2, warehouseCode: whCode, goodsCode: goodsCode, qtyMilli: 10000, costMicro: 500000},
		{row: 3, warehouseCode: whCode, goodsCode: goodsCode, qtyMilli: 5000, costMicro: 600000},
	}
	res, err := svc.ImportOpening(ctx, rows, sc)
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if len(res.Errors) != 0 || len(res.Docs) != 1 {
		t.Fatalf("应生成 1 张单据且无错误，实际 %+v", res)
	}
	if !res.Docs[0].Approved || res.Docs[0].Lines != 2 {
		t.Errorf("单据应已审核且含 2 行，实际 %+v", res.Docs[0])
	}
	// 库存与流水：两行合计 15.000
	whID, goodsID := firstID(t, svc, "biz_warehouse", "code", whCode), firstID(t, svc, "biz_goods", "code", goodsCode)
	var qty, ledger int64
	if err := svc.db.WithContext(ctx).Table("biz_stock").Select("COALESCE(SUM(qty_milli),0)").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ?", dbtest.TenantID, whID, goodsID).Scan(&qty).Error; err != nil {
		t.Fatalf("查库存失败: %v", err)
	}
	if qty != 15000 {
		t.Errorf("期初后库存应为 15000，实际 %d", qty)
	}
	if err := svc.db.WithContext(ctx).Table("biz_stock_ledger").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ?", dbtest.TenantID, whID, goodsID).Count(&ledger).Error; err != nil {
		t.Fatalf("查流水失败: %v", err)
	}
	if ledger != 2 {
		t.Errorf("应有 2 条流水，实际 %d", ledger)
	}

	// 再导一次：同一 (仓库, 商品) 已有流水，必须逐行拒绝
	res2, err := svc.ImportOpening(ctx, rows, sc)
	if err != nil {
		t.Fatalf("二次导入失败: %v", err)
	}
	if len(res2.Docs) != 0 || len(res2.Errors) != 2 {
		t.Fatalf("重复导入应逐行报错且不建单，实际 %+v", res2)
	}
	var qty2 int64
	if err := svc.db.WithContext(ctx).Table("biz_stock").Select("COALESCE(SUM(qty_milli),0)").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ?", dbtest.TenantID, whID, goodsID).Scan(&qty2).Error; err != nil {
		t.Fatalf("查库存失败: %v", err)
	}
	if qty2 != 15000 {
		t.Errorf("重复导入不应改变库存，实际 %d", qty2)
	}

	// 未知编码进错误名单
	res3, err := svc.ImportOpening(ctx, []openingRow{
		{row: 2, warehouseCode: "NOPE", goodsCode: goodsCode, qtyMilli: 1, costMicro: 1},
	}, sc)
	if err != nil || len(res3.Errors) != 1 {
		t.Fatalf("未知仓库应报 1 条错误，实际 %+v err=%v", res3, err)
	}
}

func firstID(t *testing.T, svc *Service, table, col, val string) int64 {
	t.Helper()
	var id int64
	if err := svc.db.Table(table).Select("id").Where(col+" = ?", val).Scan(&id).Error; err != nil || id == 0 {
		t.Fatalf("查 %s.%s=%s 失败: %v", table, col, val, err)
	}
	return id
}

func buildXLSXRows(t *testing.T, header []string, rows [][]any) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	sh, err := w.NewSheet("导入", excel.SheetOptions{Header: header})
	if err != nil {
		t.Fatalf("建 sheet 失败: %v", err)
	}
	for _, r := range rows {
		if err := sh.WriteRow(r...); err != nil {
			t.Fatalf("写行失败: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("关闭 writer 失败: %v", err)
	}
	return buf.Bytes()
}
