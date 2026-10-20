package partner

import (
	"context"
	"testing"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// TestPartnerAddrLifecycle 多地址：默认地址唯一、可改可删，缺标签/详址被拒。
func TestPartnerAddrLifecycle(t *testing.T) {
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	svc := NewService(db)
	p, err := svc.Save(ctx, 0, Form{Code: "P-ADDR-1", Name: "地址客户", Roles: "customer", Status: "1"})
	if err != nil {
		t.Fatalf("建往来单位失败: %v", err)
	}

	a1, err := svc.SaveAddr(ctx, 0, AddrForm{PartnerID: p.ID, Label: "收货地址", Detail: "文一西路 1 号", IsDefault: true})
	if err != nil {
		t.Fatalf("新增地址失败: %v", err)
	}
	a2, err := svc.SaveAddr(ctx, 0, AddrForm{PartnerID: p.ID, Label: "开票地址", Contact: "李四", Detail: "文二西路 2 号", IsDefault: true})
	if err != nil {
		t.Fatalf("新增第二个地址失败: %v", err)
	}
	list, err := svc.ListAddrs(ctx, p.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("应有 2 条地址, got %d err=%v", len(list), err)
	}
	if !list[0].IsDefault || list[0].ID != a2.ID {
		t.Fatalf("默认地址应排最前且只剩一条，实际 %+v", list)
	}
	if list[1].IsDefault {
		t.Fatalf("旧默认地址应被清掉，实际 %+v", list[1])
	}

	a1.Label = ""
	if _, err := svc.SaveAddr(ctx, a1.ID, AddrForm{PartnerID: p.ID, Label: "", Detail: "x"}); err == nil {
		t.Fatal("缺标签应被拒")
	}
	upd, err := svc.SaveAddr(ctx, a1.ID, AddrForm{PartnerID: p.ID, Label: "仓库地址", Detail: "文三路 3 号"})
	if err != nil || upd.Label != "仓库地址" {
		t.Fatalf("修改地址失败: %+v err=%v", upd, err)
	}
	if _, err := svc.SaveAddr(ctx, 0, AddrForm{PartnerID: idgen.ID(999999), Label: "x", Detail: "y"}); err == nil {
		t.Fatal("不存在的往来单位应被拒")
	}

	if err := svc.DeleteAddr(ctx, a2.ID); err != nil {
		t.Fatalf("删除地址失败: %v", err)
	}
	if list, _ := svc.ListAddrs(ctx, p.ID); len(list) != 1 {
		t.Fatalf("删除后应剩 1 条，实际 %d", len(list))
	}
	if err := svc.DeleteAddr(ctx, a2.ID); err == nil {
		t.Fatal("重复删除应报不存在")
	}
}
