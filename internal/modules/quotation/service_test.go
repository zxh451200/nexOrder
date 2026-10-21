package quotation

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

func fixture(t *testing.T) (*Service, context.Context, Actor, *datascope.Scope, idgen.ID, idgen.ID, idgen.ID) {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()
	if err := db.Exec("CREATE TABLE IF NOT EXISTS sys_user (id BIGINT PRIMARY KEY, tenant_id BIGINT NOT NULL DEFAULT 0, dept_id BIGINT NOT NULL DEFAULT 0, nickname VARCHAR(64) NOT NULL DEFAULT '')").Error; err != nil {
		t.Fatalf("建 sys_user 脚手架失败: %v", err)
	}
	next := func() idgen.ID {
		id, err := idgen.Next()
		if err != nil {
			t.Fatalf("取主键失败: %v", err)
		}
		return id
	}
	partner, wh, goods, owner := next(), next(), next(), next()
	if err := db.Exec("INSERT INTO sys_user (id, tenant_id, nickname) VALUES (?,?,?)", int64(owner), dbtest.TenantID, "报价员").Error; err != nil {
		t.Fatal(err)
	}
	for _, st := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO biz_partner (id, tenant_id, code, name, roles, contact, phone, tax_no, credit_code, term_days, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(partner), dbtest.TenantID, "C-QT", "报价客户", "customer", "", "", "", "", 30, "1", now, now}},
		{`INSERT INTO biz_warehouse (id, tenant_id, code, name, manager_id, address, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{int64(wh), dbtest.TenantID, "W-QT", "报价仓", 0, "", "1", now, now}},
		{`INSERT INTO biz_goods (id, tenant_id, code, name, spec, bar_code, unit, category_id, cost_method, shelf_life_days, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, []any{int64(goods), dbtest.TenantID, "G-QT", "报价商品", "", "", "pcs", 0, "moving_avg", 0, "1", now, now}},
	} {
		if err := db.Exec(st.sql, st.args...).Error; err != nil {
			t.Fatalf("夹具写入失败: %v", err)
		}
	}
	ac := Actor{UserID: owner, TenantID: dbtest.TenantID}
	return NewService(db), ctx, ac, &datascope.Scope{All: true, UserID: owner}, partner, wh, goods
}

func TestQuotationLifecycle(t *testing.T) {
	svc, ctx, ac, sc, partner, wh, goods := fixture(t)
	date := "2026-10-21"
	valid := "2026-11-21"
	f := Form{
		DocDate: &date, ValidUntil: &valid, CustomerID: partner, WarehouseID: wh,
		DiscountCent: 100,
		Items: []ItemForm{
			{GoodsID: goods, UOM: "pcs", QtyMilli: 2000, UnitPriceMicro: 1500000, DiscountCent: 0, TaxRateMicro: 130000},
			{GoodsID: goods, UOM: "pcs", QtyMilli: 1000, UnitPriceMicro: 1000000, DiscountCent: 0, TaxRateMicro: 130000},
		},
	}
	v, err := svc.Save(ctx, 0, f, ac, sc)
	if err != nil {
		t.Fatalf("保存报价单失败: %v", err)
	}
	if v.Status != docflow.StatusDraft || v.Code[:2] != "QT" {
		t.Fatalf("新建应为 QT 开头的草稿，实际 %+v", v)
	}
	if len(v.Items) != 2 || v.Items[0].GoodsName != "报价商品" {
		t.Fatalf("明细未回带商品名: %+v", v.Items)
	}
	// 行1: 2*150=300 元=30000分, 税 3900；行2: 1*100=10000分, 税 1300；整单折让 1 元
	if want := int64(30000 + 3900 + 10000 + 1300 - 100); v.TotalAmountCent != want {
		t.Fatalf("整单合计应为 %d，实际 %d", want, v.TotalAmountCent)
	}
	if v.TotalQtyMilli != 3000 || v.TaxCent != 5200 {
		t.Fatalf("数量/税额不对: %+v", v)
	}
	if list, total, err := svc.List(ctx, ListQuery{Keyword: "QT", Page: 1, PageSize: 10}, sc); err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("列表应命中 1 条: %d %v", total, err)
	}

	if _, err := svc.Act(ctx, v.ID, docflow.ActionApprove, sc); err == nil {
		t.Fatal("草稿不能直接审核")
	}
	if v2, err := svc.Act(ctx, v.ID, docflow.ActionSubmit, sc); err != nil || v2.Status != docflow.StatusSubmitted {
		t.Fatalf("提交失败: %+v %v", v2, err)
	}
	if v3, err := svc.Act(ctx, v.ID, docflow.ActionApprove, sc); err != nil || v3.Status != docflow.StatusApproved {
		t.Fatalf("审核失败: %+v %v", v3, err)
	}
	if _, err := svc.Save(ctx, v.ID, f, ac, sc); err == nil {
		t.Fatal("已审核的报价单不应允许修改")
	}
	if v4, err := svc.Act(ctx, v.ID, docflow.ActionUnapprove, sc); err != nil || v4.Status != docflow.StatusDraft {
		t.Fatalf("反审核失败: %+v %v", v4, err)
	}

	bad := f
	bad.ValidUntil = &date
	bad.DocDate = &valid
	if _, err := svc.Save(ctx, 0, bad, ac, sc); err == nil {
		t.Fatal("有效期早于单据日期应被拒")
	}
	bad = f
	bad.Items = nil
	if _, err := svc.Save(ctx, 0, bad, ac, sc); err == nil {
		t.Fatal("空明细应被拒")
	}

	if err := svc.Delete(ctx, v.ID, sc); err != nil {
		t.Fatalf("删除草稿失败: %v", err)
	}
	if _, err := svc.Get(ctx, v.ID, sc); err == nil {
		t.Fatal("删除后应查不到")
	}
}
