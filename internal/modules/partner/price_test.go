package partner

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

func priceFixture(t *testing.T) (*Service, context.Context, idgen.ID, idgen.ID) {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	svc := NewService(db)

	p, err := svc.Save(ctx, 0, Form{Code: "P-PRICE-1", Name: "协议客户", Roles: "customer", Status: "1"})
	if err != nil {
		t.Fatalf("建往来单位失败: %v", err)
	}
	gid, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO biz_goods (id, tenant_id, code, name, unit, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, int64(gid), dbtest.TenantID, "G-PRICE-1", "协议商品", "pcs", "1", now, now).Error; err != nil {
		t.Fatalf("插入商品失败: %v", err)
	}
	return svc, ctx, p.ID, idgen.ID(gid)
}

// TestPartnerPriceLifecycle 协议价：同一 (伙伴,商品) 只留一行，改价更新、软删后不可见。
func TestPartnerPriceLifecycle(t *testing.T) {
	svc, ctx, partnerID, goodsID := priceFixture(t)

	v, err := svc.SavePrice(ctx, PriceForm{PartnerID: partnerID, GoodsID: goodsID, PriceMicro: 880_000, Remark: "年框"})
	if err != nil {
		t.Fatalf("保存协议价失败: %v", err)
	}
	if v.PriceMicro != 880_000 || v.GoodsName != "协议商品" || v.GoodsCode != "G-PRICE-1" {
		t.Fatalf("协议价返回不完整: %+v", v)
	}

	again, err := svc.SavePrice(ctx, PriceForm{PartnerID: partnerID, GoodsID: goodsID, PriceMicro: 990_000})
	if err != nil {
		t.Fatalf("改价失败: %v", err)
	}
	if again.ID != v.ID {
		t.Fatalf("同一伙伴商品应更新原行，实际新 id %d != %d", again.ID, v.ID)
	}
	list, err := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID})
	if err != nil || len(list) != 1 || list[0].PriceMicro != 990_000 {
		t.Fatalf("改价后应只有一行且为新价, got %+v err=%v", list, err)
	}

	exact, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	if len(exact) != 1 {
		t.Fatalf("精确查询应命中 1 条，实际 %d", len(exact))
	}
	if hit, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, Keyword: "协议商"}); len(hit) != 1 {
		t.Fatalf("按商品名关键字应命中，实际 %d", len(hit))
	}
	if miss, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, Keyword: "不存在"}); len(miss) != 0 {
		t.Fatalf("不匹配的关键字不应命中，实际 %d", len(miss))
	}

	if _, err := svc.SavePrice(ctx, PriceForm{PartnerID: partnerID, GoodsID: goodsID, PriceMicro: -1}); err == nil {
		t.Fatal("负协议价应被拒")
	}
	if _, err := svc.SavePrice(ctx, PriceForm{PartnerID: partnerID, GoodsID: idgen.ID(999999), PriceMicro: 1}); err == nil {
		t.Fatal("不存在的商品应被拒")
	}

	if err := svc.DeletePrice(ctx, v.ID); err != nil {
		t.Fatalf("删除协议价失败: %v", err)
	}
	if list, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID}); len(list) != 0 {
		t.Fatalf("删除后列表应为空，实际 %d", len(list))
	}
	if err := svc.DeletePrice(ctx, v.ID); err == nil {
		t.Fatal("重复删除应报不存在")
	}
}
