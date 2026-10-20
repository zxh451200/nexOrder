package finance

import (
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// 退货候选单是「退货 → 红字应收/应付」这条路的前端入口，三条口径必须成立：
// 只列已生效的、只在操作者数据范围内、按类型分开读（销售退货读 customer_id，采购退货读 supplier_id）。

func (f *fixture) mkReturn(t *testing.T, table, code, status, partnerCol string, partner idgen.ID, owner int64) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "code": code, "doc_date": "2026-03-05",
		"status": status, "owner_id": owner, "dept_id": 0, "period": "2026-03",
		"origin_doc_type": "sales_order", "origin_doc_id": 0,
		"total_qty_milli": 1000, "total_amount_cent": 8000,
		partnerCol: int64(partner), "warehouse_id": 0, "reason": "test", "remark": "",
		"created_at": now, "updated_at": now, "deleted_at": nil,
	}
	if err := f.db.WithContext(f.ctx).Table(table).Create(row).Error; err != nil {
		t.Fatalf("插入 %s 失败: %v", table, err)
	}
	return idgen.ID(id)
}

func TestListSourceDocsOnlyEffectiveWithinScope(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "P-RET", 30)

	okID := f.mkReturn(t, "biz_sales_return", "SR-OK", "approved", "customer_id", partner, testUser)
	f.mkReturn(t, "biz_sales_return", "SR-DRAFT", "draft", "customer_id", partner, testUser)
	f.mkReturn(t, "biz_sales_return", "SR-OTHER", "approved", "customer_id", partner, 999)
	f.mkReturn(t, "biz_purchase_return", "PR-OK", "approved", "supplier_id", partner, testUser)

	rows, total, err := f.svc.ListSourceDocs(f.ctx, "sales_return", "", 0, f.ac.Scope, 1, 20)
	if err != nil {
		t.Fatalf("列候选失败: %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("全范围应收货 2 张已审核销售退货，实际 total=%d rows=%d: %+v", total, len(rows), rows)
	}
	found := false
	for _, r := range rows {
		if r.ID == okID {
			found = true
			if r.PartnerName != "P-RET" || r.DocType != "sales_return" || r.TotalAmountCent != 8000 {
				t.Errorf("候选行字段不对: %+v", r)
			}
		}
		if r.Code == "SR-DRAFT" || r.Code == "PR-OK" {
			t.Errorf("草稿单据或另一种退货不应出现在销售退货候选里: %+v", r)
		}
	}
	if !found {
		t.Error("已审核的销售退货没出现在候选里")
	}

	// 关键字过滤
	rows, total, err = f.svc.ListSourceDocs(f.ctx, "sales_return", "SR-O", 0, f.ac.Scope, 1, 20)
	if err != nil || total != 2 {
		t.Fatalf("关键字过滤后应命中 SR-OK / SR-OTHER 两张，实际 total=%d err=%v", total, err)
	}
	if _, _, err = f.svc.ListSourceDocs(f.ctx, "stock_doc", "", 0, f.ac.Scope, 1, 20); err == nil {
		t.Error("不支持的单据类型应报错，而不是返回空列表")
	}
}

func TestListSourceDocsRespectsLimitedScope(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "P-SCOPE", 30)
	f.mkReturn(t, "biz_sales_return", "SR-MINE", "approved", "customer_id", partner, testUser)

	other := Actor{UserID: idgen.ID(424242), TenantID: dbtest.TenantID,
		Scope: &datascope.Scope{UserID: idgen.ID(424242)}}
	rows, total, err := f.svc.ListSourceDocs(f.ctx, "sales_return", "", 0, other.Scope, 1, 20)
	if err != nil {
		t.Fatalf("受限范围列候选失败: %v", err)
	}
	if total != 0 || len(rows) != 0 {
		t.Errorf("受限操作者不应看到别人的退货候选，实际 total=%d: %+v", total, rows)
	}
}
