package partner

import (
	"bytes"
	"context"
	"testing"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/excel"
	"nextorder--git/pkg/idgen"
)

// 导入的两段分开测：ParseImport 只做格式校验（不碰库），Service.Import 逐行落库。

func buildXLSX(t *testing.T, rows [][]any) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	sh, err := w.NewSheet("往来单位", excel.SheetOptions{Header: importHeader})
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
		t.Fatalf("模板第一个 sheet 只有表头，不应解析出任何行；实际 rows=%d errs=%v", len(rows), errs)
	}
}

func TestParseImportValidatesPerRow(t *testing.T) {
	data := buildXLSX(t, [][]any{
		{"NEW-1", "新客户", "Customer", "张三", "13800000000", "", "", 30, 1},
		{"", "没编码", "customer", "", "", "", "", "", ""},            // 缺编码
		{"NEW-1", "重复编码", "supplier", "", "", "", "", "", ""},      // 同文件重复
		{"BAD-ROLE", "角色错", "boss", "", "", "", "", "", ""},        // 非法角色
		{"BAD-TERM", "账期错", "customer", "", "", "", "", "abc", ""}, // 非法账期
		{"BAD-STATUS", "状态错", "customer", "", "", "", "", "", 9},   // 非法状态
		{"", "", "", "", "", "", "", "", ""},                       // 整行空 → 跳过
	})
	rows, errs, err := ParseImport(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(rows) != 1 || rows[0].code != "NEW-1" {
		t.Fatalf("只有第一条是合法的，实际 rows=%+v", rows)
	}
	if rows[0].roles != "customer" {
		t.Errorf("角色应被规整成小写，实际 %q", rows[0].roles)
	}
	if len(errs) != 5 {
		t.Fatalf("应报 5 条行级错误（缺编码/重复/角色/账期/状态），实际 %d: %+v", len(errs), errs)
	}
	// 行号必须是 Excel 的真实行号（表头占 1 行）
	if errs[0].Row != 3 || errs[1].Row != 4 {
		t.Errorf("行号应为 Excel 行号（3、4），实际 %+v", errs[:2])
	}
}

func TestImportUpsertsAndKeepsUnfilledCells(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))

	// 预置一条已存在的伙伴（电话已填），导入里只给名称 → 电话必须保留
	if err := db.WithContext(ctx).Create(&Partner{
		Code: "OLD-1", Name: "旧名称", Roles: "customer", Phone: "0571-0000", Status: "1",
	}).Error; err != nil {
		t.Fatalf("预置伙伴失败: %v", err)
	}

	data := buildXLSX(t, [][]any{
		{"NEW-1", "新客户", "customer", "张三", "13800000000", "", "", 30, 1},
		{"OLD-1", "新名称", "", "", "", "", "", "", ""},
		{"NEW-1", "文件内重复", "customer", "", "", "", "", "", ""},
	})
	rows, errs, err := ParseImport(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	res := svc.Import(ctx, rows, errs)
	if res.Created != 1 || res.Updated != 1 {
		t.Fatalf("应新建 1、更新 1，实际 %+v（rows=%d）", res, len(rows))
	}
	if len(res.Errors) != 1 {
		t.Fatalf("应报 1 条重复编码错误，实际 %+v", res.Errors)
	}

	var created Partner
	if err := db.WithContext(ctx).Where("code = ?", "NEW-1").First(&created).Error; err != nil {
		t.Fatalf("新建的记录不存在: %v", err)
	}
	if created.Roles != "customer" || created.TermDays != 30 || created.Status != "1" {
		t.Errorf("新建记录字段不对: %+v", created)
	}

	var old Partner
	if err := db.WithContext(ctx).Where("code = ?", "OLD-1").First(&old).Error; err != nil {
		t.Fatalf("原记录不见了: %v", err)
	}
	if old.Name != "新名称" {
		t.Errorf("名称应被更新，实际 %q", old.Name)
	}
	if old.Phone != "0571-0000" || old.Roles != "customer" {
		t.Errorf("空单元格不应覆盖原值，实际 phone=%q roles=%q", old.Phone, old.Roles)
	}

	// 再导入一次同文件：新建变更新，不会出现重复记录
	res2 := svc.Import(ctx, rows, errs)
	if res2.Created != 0 || res2.Updated != 2 {
		t.Errorf("重复导入应只更新，实际 %+v", res2)
	}
}
