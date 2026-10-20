package purchase

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// 最近采购价：只认已生效、按日期取最新、且只对同一供应商。
func TestPriceHintPicksLatestEffective(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()

	supA, supB, goods := idgen.ID(mustID(t)), idgen.ID(mustID(t)), idgen.ID(mustID(t))
	doc := func(code, date, status string, supplier idgen.ID) idgen.ID {
		did := idgen.ID(mustID(t))
		if err := db.WithContext(ctx).Table("biz_purchase").Create(map[string]any{
			"id": int64(did), "tenant_id": dbtest.TenantID, "code": code, "doc_date": date,
			"status": status, "supplier_id": int64(supplier), "created_at": now, "updated_at": now,
		}).Error; err != nil {
			t.Fatalf("插入采购单失败: %v", err)
		}
		return did
	}
	line := func(docID idgen.ID, price int64) {
		if err := db.WithContext(ctx).Table("biz_purchase_item").Create(map[string]any{
			"id": int64(mustID(t)), "tenant_id": dbtest.TenantID, "doc_id": int64(docID),
			"goods_id": int64(goods), "qty_milli": 1000, "unit_price_micro": price,
			"created_at": now, "updated_at": now,
		}).Error; err != nil {
			t.Fatalf("插入明细失败: %v", err)
		}
	}

	line(doc("PO-OLD", "2026-03-01", "approved", supA), 50000)
	line(doc("PO-NEW", "2026-04-01", "approved", supA), 60000)
	line(doc("PO-DRAFT", "2026-05-01", "draft", supA), 70000)
	line(doc("PO-B", "2026-06-01", "approved", supB), 90000)

	got, err := svc.PriceHint(ctx, supA, goods)
	if err != nil {
		t.Fatalf("查价失败: %v", err)
	}
	if got == nil || got.PriceMicro != 60000 || got.DocDate != "2026-04-01" {
		t.Fatalf("应取 4 月已生效单据的 60000，实际 %+v", got)
	}
}

func mustID(t *testing.T) int64 {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	return int64(id)
}
