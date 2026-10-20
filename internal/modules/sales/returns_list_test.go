package sales

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// 退货单全局列表的三条口径：只按数据范围裁剪、按状态/关键字过滤、客户名与原单号要补出来。

func newReturnsFixture(t *testing.T) (*Service, *datascope.Scope, context.Context, idgen.ID) {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	sc := &datascope.Scope{All: true, UserID: 1}

	pid, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	if err := db.WithContext(ctx).Table("biz_partner").Create(map[string]any{
		"id": int64(pid), "tenant_id": dbtest.TenantID, "code": "CUS-LIST", "name": "列表客户",
		"roles": "customer", "term_days": 30, "status": "1", "created_at": now, "updated_at": now,
	}).Error; err != nil {
		t.Fatalf("插入往来单位失败: %v", err)
	}

	mk := func(code, status string, owner int64) {
		id, err := idgen.Next()
		if err != nil {
			t.Fatalf("取主键失败: %v", err)
		}
		row := map[string]any{
			"id": int64(id), "tenant_id": dbtest.TenantID, "code": code, "doc_date": "2026-04-02",
			"status": status, "owner_id": owner, "dept_id": 0, "period": "2026-04",
			"origin_doc_type": "sales_order", "origin_doc_id": 0,
			"total_qty_milli": 1000, "total_amount_cent": 5000,
			"customer_id": int64(pid), "warehouse_id": 0, "reason": "", "remark": "",
			"created_at": now, "updated_at": now, "deleted_at": nil,
		}
		if err := db.WithContext(ctx).Table("biz_sales_return").Create(row).Error; err != nil {
			t.Fatalf("插入退货单失败: %v", err)
		}
	}
	mk("SR-LIST-1", "approved", 1)
	mk("SR-LIST-2", "draft", 1)
	mk("SR-LIST-3", "approved", 999)

	return NewService(db), sc, ctx, pid
}

func TestListReturnsFiltersAndEnriches(t *testing.T) {
	svc, sc, ctx, _ := newReturnsFixture(t)

	rows, total, err := svc.ListReturns(ctx, ReturnListQuery{Page: 1, PageSize: 20}, sc)
	if err != nil {
		t.Fatalf("列退货单失败: %v", err)
	}
	if total != 3 || len(rows) != 3 {
		t.Fatalf("全范围应看到 3 张（含草稿，列表要能查待审核的单），实际 total=%d rows=%d", total, len(rows))
	}
	for _, r := range rows {
		if r.CustomerName != "列表客户" {
			t.Errorf("客户名没补出来: %+v", r)
		}
	}

	rows, total, err = svc.ListReturns(ctx, ReturnListQuery{Keyword: "SR-LIST-1", Page: 1, PageSize: 20}, sc)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("关键字过滤应命中 1 张，实际 total=%d err=%v", total, err)
	}

	rows, total, err = svc.ListReturns(ctx, ReturnListQuery{Status: "approved", Page: 1, PageSize: 20}, sc)
	if err != nil || total != 2 {
		t.Fatalf("按状态过滤应命中 2 张，实际 total=%d err=%v", total, err)
	}

	// 日期区间是 [from, to]（按天闭区间）：明天起的区间应为空，覆盖到当天的应为 3 张
	tomorrow := time.Date(2026, 4, 3, 0, 0, 0, 0, time.UTC)
	if _, total, err = svc.ListReturns(ctx, ReturnListQuery{From: &tomorrow, Page: 1, PageSize: 20}, sc); err != nil || total != 0 {
		t.Fatalf("明日开始的区间应为空，实际 total=%d err=%v", total, err)
	}
	today := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)
	if _, total, err = svc.ListReturns(ctx, ReturnListQuery{To: &today, Page: 1, PageSize: 20}, sc); err != nil || total != 3 {
		t.Fatalf("截止到单据当天的区间应命中 3 张，实际 total=%d err=%v", total, err)
	}
}

func TestListReturnsRespectsLimitedScope(t *testing.T) {
	svc, _, ctx, _ := newReturnsFixture(t)
	other := &datascope.Scope{UserID: 999}
	_, total, err := svc.ListReturns(ctx, ReturnListQuery{Page: 1, PageSize: 20}, other)
	if err != nil {
		t.Fatalf("受限范围列退货单失败: %v", err)
	}
	if total != 1 {
		t.Errorf("受限操作者只能看到自己的 1 张已审核退货，实际 %d", total)
	}
}
