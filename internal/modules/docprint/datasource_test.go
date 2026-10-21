package docprint

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// TestSalesLinesIncludeSku 打印数据源必须能带出规格：
// 明细表的 sku_code/sku_spec 靠 LEFT JOIN biz_goods_sku，少这条 JOIN 模板里就印不出规格。
func TestSalesLinesIncludeSku(t *testing.T) {
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()
	next := func() idgen.ID {
		id, err := idgen.Next()
		if err != nil {
			t.Fatalf("取主键失败: %v", err)
		}
		return id
	}
	partner, wh, goods, sku, docID, itemID := next(), next(), next(), next(), next(), next()

	if err := db.Exec("CREATE TABLE IF NOT EXISTS sys_user (id BIGINT PRIMARY KEY, nickname VARCHAR(64) NOT NULL DEFAULT '')").Error; err != nil {
		t.Fatalf("建 sys_user 脚手架失败: %v", err)
	}
	for _, st := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO biz_partner (id, tenant_id, code, name, roles, contact, phone, tax_no, credit_code, term_days, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(partner), dbtest.TenantID, "C-PR", "打印客户", "customer", "", "", "", "", 30, "1", now, now}},
		{`INSERT INTO biz_warehouse (id, tenant_id, code, name, manager_id, address, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{int64(wh), dbtest.TenantID, "W-PR", "打印仓", 0, "", "1", now, now}},
		{`INSERT INTO biz_goods (id, tenant_id, code, name, spec, bar_code, unit, category_id, cost_method, shelf_life_days, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(goods), dbtest.TenantID, "G-PR", "打印商品", "", "", "pcs", 0, "moving_avg", 0, "1", now, now}},
		{`INSERT INTO biz_goods_sku (id, tenant_id, goods_id, code, spec, bar_code, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{int64(sku), dbtest.TenantID, int64(goods), "RED", "红色", "", "1", now, now}},
		{`INSERT INTO biz_sales (id, tenant_id, code, doc_date, status, owner_id, dept_id, period, total_qty_milli, total_amount_cent, customer_id, warehouse_id, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(docID), dbtest.TenantID, "SO-PR-1", "2026-10-21", "draft", 0, 0, "2026-10", 1000, 10000, int64(partner), int64(wh), now, now}},
		{`INSERT INTO biz_sales_item (id, tenant_id, doc_id, line_no, goods_id, sku_id, uom, qty_milli, unit_price_micro, amount_cent, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(itemID), dbtest.TenantID, int64(docID), 1, int64(goods), int64(sku), "pcs", 1000, 1000000, 10000, now, now}},
	} {
		if err := db.Exec(st.sql, st.args...).Error; err != nil {
			t.Fatalf("夹具写入失败: %v", err)
		}
	}

	doc, err := NewDataSource(db).Load(ctx, "sales_order", int64(docID))
	if err != nil {
		t.Fatalf("加载打印数据失败: %v", err)
	}
	if len(doc.Lines) != 1 {
		t.Fatalf("应有一行明细，实际 %d", len(doc.Lines))
	}
	if got := doc.Lines[0]["sku_code"].Text(); got != "RED" {
		t.Errorf("规格编码应为 RED，实际 %q", got)
	}
	if got := doc.Lines[0]["sku_spec"].Text(); got != "红色" {
		t.Errorf("规格应为 红色，实际 %q", got)
	}
}

// TestBlindStocktakePrintHidesBook 盲盘未审核时，打印数据源也不能带出账面/差异。
func TestBlindStocktakePrintHidesBook(t *testing.T) {
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()
	next := func() idgen.ID {
		id, err := idgen.Next()
		if err != nil {
			t.Fatalf("取主键失败: %v", err)
		}
		return id
	}
	wh, goods, docID, itemID := next(), next(), next(), next()
	if err := db.Exec("CREATE TABLE IF NOT EXISTS sys_user (id BIGINT PRIMARY KEY, nickname VARCHAR(64) NOT NULL DEFAULT '')").Error; err != nil {
		t.Fatalf("建 sys_user 脚手架失败: %v", err)
	}
	for _, st := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO biz_warehouse (id, tenant_id, code, name, manager_id, address, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{int64(wh), dbtest.TenantID, "W-BL", "盲盘仓", 0, "", "1", now, now}},
		{`INSERT INTO biz_goods (id, tenant_id, code, name, spec, bar_code, unit, category_id, cost_method, shelf_life_days, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(goods), dbtest.TenantID, "G-BL", "盲盘商品", "", "", "pcs", 0, "moving_avg", 0, "1", now, now}},
		{`INSERT INTO biz_stocktake (id, tenant_id, code, doc_date, status, owner_id, dept_id, period, warehouse_id, blind, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(docID), dbtest.TenantID, "ST-BL-1", "2026-10-21", "draft", 0, 0, "2026-10", int64(wh), true, now, now}},
		{`INSERT INTO biz_stocktake_item (id, tenant_id, doc_id, line_no, goods_id, book_milli, actual_milli, diff_milli, unit_cost_micro, diff_amount_cent, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(itemID), dbtest.TenantID, int64(docID), 1, int64(goods), 1000, 1500, 500, 100000, 5000, now, now}},
	} {
		if err := db.Exec(st.sql, st.args...).Error; err != nil {
			t.Fatalf("夹具写入失败: %v", err)
		}
	}
	ds := NewDataSource(db)
	doc, err := ds.Load(ctx, "stocktake", int64(docID))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if !doc.Lines[0]["book_qty"].Empty || !doc.Lines[0]["diff_qty"].Empty {
		t.Fatalf("盲盘未审核不应带出账面/差异: %+v", doc.Lines[0])
	}
	if doc.Lines[0]["actual_qty"].Int != 1500 {
		t.Fatalf("实盘数量应保留，实际 %+v", doc.Lines[0]["actual_qty"])
	}
	if err := db.Exec("UPDATE biz_stocktake SET status = 'approved' WHERE id = ?", int64(docID)).Error; err != nil {
		t.Fatal(err)
	}
	doc2, err := ds.Load(ctx, "stocktake", int64(docID))
	if err != nil {
		t.Fatalf("审核后加载失败: %v", err)
	}
	if doc2.Lines[0]["book_qty"].Int != 1000 || doc2.Lines[0]["diff_qty"].Int != 500 {
		t.Fatalf("审核后应能看到账面与差异: %+v", doc2.Lines[0])
	}
}
