package sales

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// 最近成交价只认已生效单据、按业务日期取最新、且只对同一客户。
func TestPriceHintPicksLatestEffective(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()

	custA, custB, goods, other := idgen.ID(mustID(t)), idgen.ID(mustID(t)), idgen.ID(mustID(t)), idgen.ID(mustID(t))

	doc := func(code, date, status string, customer idgen.ID) idgen.ID {
		did := idgen.ID(mustID(t))
		if err := db.WithContext(ctx).Table("biz_sales").Create(map[string]any{
			"id": int64(did), "tenant_id": dbtest.TenantID, "code": code, "doc_date": date,
			"status": status, "customer_id": int64(customer), "created_at": now, "updated_at": now,
		}).Error; err != nil {
			t.Fatalf("插入销售单失败: %v", err)
		}
		return did
	}
	line := func(docID idgen.ID, goodsID idgen.ID, price int64) {
		if err := db.WithContext(ctx).Table("biz_sales_item").Create(map[string]any{
			"id": int64(mustID(t)), "tenant_id": dbtest.TenantID, "doc_id": int64(docID),
			"goods_id": int64(goodsID), "qty_milli": 1000, "unit_price_micro": price,
			"created_at": now, "updated_at": now,
		}).Error; err != nil {
			t.Fatalf("插入明细失败: %v", err)
		}
	}

	line(doc("SO-OLD", "2026-03-01", "approved", custA), goods, 100000)
	line(doc("SO-NEW", "2026-04-01", "approved", custA), goods, 200000)
	line(doc("SO-DRAFT", "2026-05-01", "draft", custA), goods, 300000)
	line(doc("SO-B", "2026-06-01", "approved", custB), goods, 999000)

	got, err := svc.PriceHint(ctx, custA, goods)
	if err != nil {
		t.Fatalf("查价失败: %v", err)
	}
	if got == nil || got.PriceMicro != 200000 || got.DocDate != "2026-04-01" {
		t.Fatalf("应取 4 月已生效单据的 200000，实际 %+v", got)
	}

	if got, err = svc.PriceHint(ctx, custA, other); err != nil || got != nil {
		t.Fatalf("没买过的商品应返回空，实际 %+v err=%v", got, err)
	}
	if _, err := svc.PriceHint(ctx, 0, goods); err == nil {
		t.Error("缺少客户应报错")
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
