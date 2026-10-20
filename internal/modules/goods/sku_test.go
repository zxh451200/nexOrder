package goods

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

func skuFixture(t *testing.T) (*Service, context.Context, idgen.ID) {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	svc := NewService(db)
	gid, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO biz_goods (id, tenant_id, code, name, unit, cost_method, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, int64(gid), dbtest.TenantID, "G-SKU-1", "多规格商品", "pcs", "moving_avg", "1", now, now).Error; err != nil {
		t.Fatalf("插入商品失败: %v", err)
	}
	return svc, ctx, idgen.ID(gid)
}

// TestGoodsSKULifecycle 规格：同商品编码唯一、可改启停、软删后不可见。
func TestGoodsSKULifecycle(t *testing.T) {
	svc, ctx, gid := skuFixture(t)

	red, err := svc.SaveSKU(ctx, 0, SKUForm{GoodsID: gid, Code: "RED", Spec: "红色", BarCode: "690000000001"})
	if err != nil {
		t.Fatalf("新增规格失败: %v", err)
	}
	if red.Status != "1" {
		t.Fatalf("默认状态应为 1，实际 %s", red.Status)
	}
	if _, err := svc.SaveSKU(ctx, 0, SKUForm{GoodsID: gid, Code: "RED"}); err == nil {
		t.Fatal("同商品重复编码应被拒")
	}
	if _, err := svc.SaveSKU(ctx, 0, SKUForm{GoodsID: idgen.ID(999999), Code: "X"}); err == nil {
		t.Fatal("不存在的商品应被拒")
	}
	blue, err := svc.SaveSKU(ctx, 0, SKUForm{GoodsID: gid, Code: "BLUE", Spec: "蓝色"})
	if err != nil {
		t.Fatalf("新增第二个规格失败: %v", err)
	}

	list, err := svc.ListSKUs(ctx, gid, "", false)
	if err != nil || len(list) != 2 {
		t.Fatalf("应有 2 个规格, got %d err=%v", len(list), err)
	}
	if hit, _ := svc.ListSKUs(ctx, gid, "红", false); len(hit) != 1 || hit[0].ID != red.ID {
		t.Fatalf("按规格名过滤应命中红色，实际 %+v", hit)
	}

	if _, err := svc.SaveSKU(ctx, red.ID, SKUForm{GoodsID: gid, Code: "RED", Spec: "深红", Status: "0"}); err != nil {
		t.Fatalf("修改规格失败: %v", err)
	}
	if on, _ := svc.ListSKUs(ctx, gid, "", true); len(on) != 1 || on[0].ID != blue.ID {
		t.Fatalf("停用后启用列表应只剩蓝色，实际 %+v", on)
	}

	if err := svc.DeleteSKU(ctx, blue.ID); err != nil {
		t.Fatalf("删除规格失败: %v", err)
	}
	if all, _ := svc.ListSKUs(ctx, gid, "", false); len(all) != 1 {
		t.Fatalf("删除后应剩 1 个，实际 %d", len(all))
	}
}
