package goods

import (
	"bytes"
	"context"
	"testing"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/excel"
	"nextorder--git/pkg/idgen"
)

func buildXLSX(t *testing.T, rows [][]any) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	sh, err := w.NewSheet("商品", excel.SheetOptions{Header: importHeader})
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

func TestImportTemplateParsesToZeroRows(t *testing.T) {
	data, err := TemplateXLSX()
	if err != nil {
		t.Fatalf("生成模板失败: %v", err)
	}
	rows, errs, err := ParseImport(data)
	if err != nil {
		t.Fatalf("模板本身应能解析: %v", err)
	}
	if len(rows) != 0 || len(errs) != 0 {
		t.Fatalf("模板第一个 sheet 只有表头，不应解析出行；rows=%d errs=%v", len(rows), errs)
	}
}

func TestParseImportValidatesPerRow(t *testing.T) {
	data := buildXLSX(t, [][]any{
		{"G-1", "合格商品", "", "", "pcs", "", "fifo", 30, "1.5", 1, ""},
		{"", "缺编码", "", "", "", "", "", "", "", "", ""},
		{"G-BAD-COST", "计价错", "", "", "", "", "lifo", "", "", "", ""},
		{"G-BAD-STOCK", "库存错", "", "", "", "", "", "", "1.2345", "", ""},
		{"G-BAD-LIFE", "保质期错", "", "", "", "", "", "abc", "", "", ""},
		{"G-BAD-STATUS", "状态错", "", "", "", "", "", "", "", 9, ""},
		{"G-1", "重复编码", "", "", "", "", "", "", "", "", ""},
		{"", "", "", "", "", "", "", "", "", "", ""},
	})
	rows, errs, err := ParseImport(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(rows) != 1 || rows[0].code != "G-1" {
		t.Fatalf("只有第一条合法，实际 %+v", rows)
	}
	if rows[0].safetyStockMilli != 1500 {
		t.Errorf("安全库存 1.5 应转成 1500（1e-3），实际 %d", rows[0].safetyStockMilli)
	}
	if len(errs) != 6 {
		t.Fatalf("应有 6 条行级错误（缺编码/计价/库存/保质期/状态/重复），实际 %d: %+v", len(errs), errs)
	}
	if errs[0].Row != 3 {
		t.Errorf("第一处错误应落在 Excel 第 3 行，实际 %d", errs[0].Row)
	}
}

func TestImportUpsertsAndResolvesCategory(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()

	catID, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	if err := db.WithContext(ctx).Table("biz_category").Create(map[string]any{
		"id": int64(catID), "tenant_id": dbtest.TenantID, "name": "分类A", "kind": "goods",
		"parent_id": 0, "status": "1", "sort": 0, "created_at": now, "updated_at": now,
	}).Error; err != nil {
		t.Fatalf("插入分类失败: %v", err)
	}
	oldID, _ := idgen.Next()
	if err := db.WithContext(ctx).Table("biz_goods").Create(map[string]any{
		"id": int64(oldID), "tenant_id": dbtest.TenantID, "code": "OLD-G", "name": "旧商品",
		"unit": "pcs", "cost_method": "fifo", "status": "1", "safety_stock_milli": 0,
		"created_at": now, "updated_at": now,
	}).Error; err != nil {
		t.Fatalf("预置商品失败: %v", err)
	}

	data := buildXLSX(t, [][]any{
		{"NEW-G", "新商品", "500ml", "6900000000001", "box", "分类A", "moving_avg", 365, "5.5", 1, ""},
		{"OLD-G", "新名称", "", "", "", "", "", "", "", "", ""},
		{"BAD-CAT", "分类不存在", "", "", "", "不存在的分类", "", "", "", "", ""},
	})
	rows, errs, err := ParseImport(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	res := svc.Import(ctx, rows, errs)
	if res.Created != 1 || res.Updated != 1 {
		t.Fatalf("应新建 1、更新 1，实际 %+v", res)
	}
	if len(res.Errors) != 1 {
		t.Fatalf("应报 1 条分类不存在的错误，实际 %+v", res.Errors)
	}

	var created Goods
	if err := db.WithContext(ctx).Where("code = ?", "NEW-G").First(&created).Error; err != nil {
		t.Fatalf("新商品不存在: %v", err)
	}
	if created.CategoryID != idgen.ID(catID) || created.SafetyStockMilli != 5500 || created.CostMethod != "moving_avg" {
		t.Errorf("新商品字段不对: %+v", created)
	}

	var old Goods
	if err := db.WithContext(ctx).Where("code = ?", "OLD-G").First(&old).Error; err != nil {
		t.Fatalf("原商品不见了: %v", err)
	}
	if old.Name != "新名称" || old.Unit != "pcs" || old.CostMethod != "fifo" {
		t.Errorf("空单元格不应覆盖原值，实际 %+v", old)
	}

	// 再次导入：新建变更新
	res2 := svc.Import(ctx, rows, errs)
	if res2.Created != 0 || res2.Updated != 2 {
		t.Errorf("重复导入应只更新，实际 %+v", res2)
	}
}
