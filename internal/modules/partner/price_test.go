package partner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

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

func priceDay(t *testing.T, s string) *PriceDate {
	t.Helper()
	d, err := ParsePriceDate(s)
	if err != nil || d == nil {
		t.Fatalf("解析日期 %q 失败: %v", s, err)
	}
	return d
}

func priceQty(v int64) *int64 { return &v }

func mustSavePrice(t *testing.T, svc *Service, ctx context.Context, f PriceForm) *PriceView {
	t.Helper()
	v, err := svc.SavePrice(ctx, f)
	if err != nil {
		t.Fatalf("保存协议价失败（%+v）: %v", f, err)
	}
	return v
}

// TestPartnerPriceTiers 覆盖多阶梯保存、列表排序、旧查询行为、qtyMilli 过滤、
// 重复阶梯更新原行与按 id 修改。
func TestPartnerPriceTiers(t *testing.T) {
	svc, ctx, partnerID, goodsID := priceFixture(t)

	base := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 0, PriceMicro: 100_000, Remark: "基础价",
	})
	tier10 := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 10_000, PriceMicro: 95_000,
		ValidFrom: "2025-01-01", ValidTo: "2025-12-31",
	})
	tier100 := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 100_000, PriceMicro: 90_000,
		ValidFrom: "2025-06-01",
	})
	if base.MinQtyMilli != 0 || base.PriceMicro != 100_000 {
		t.Fatalf("基础价返回不对: %+v", base)
	}
	if tier10.MinQtyMilli != 10_000 || tier10.PriceMicro != 95_000 ||
		tier10.ValidFrom != "2025-01-01" || tier10.ValidTo != "2025-12-31" {
		t.Fatalf("10 档返回不对: %+v", tier10)
	}
	if tier100.MinQtyMilli != 100_000 || tier100.PriceMicro != 90_000 ||
		tier100.ValidFrom != "2025-06-01" || tier100.ValidTo != "" {
		t.Fatalf("100 档返回不对: %+v", tier100)
	}

	// 旧行为：不带 qty/onDate 时返回全部阶梯，按 min_qty 降序。
	all, err := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("应有 3 条阶梯，实际 %d", len(all))
	}
	if all[0].ID != tier100.ID || all[1].ID != tier10.ID || all[2].ID != base.ID {
		t.Fatalf("阶梯应按 min_qty 降序，实际顺序: %+v", all)
	}
	if all[0].GoodsName != "协议商品" || all[0].GoodsCode != "G-PRICE-1" {
		t.Fatalf("列表应带商品名称/编码: %+v", all[0])
	}
	for _, r := range all {
		t.Logf("阶梯列表: id=%d minQty=%d price=%d valid=%s~%s", r.ID, r.MinQtyMilli, r.PriceMicro, r.ValidFrom, r.ValidTo)
	}

	// qtyMilli：只返回 min_qty <= 数量的阶梯，仍按降序，第一条即最优价。
	cases := []struct {
		qty  int64
		want int
		best idgen.ID
	}{
		{0, 1, base.ID},
		{9_999, 1, base.ID},
		{10_000, 2, tier10.ID},
		{99_999, 2, tier10.ID},
		{100_000, 3, tier100.ID},
		{999_000, 3, tier100.ID},
	}
	for _, c := range cases {
		got, err := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID, QtyMilli: priceQty(c.qty)})
		if err != nil {
			t.Fatalf("qty=%d 查询失败: %v", c.qty, err)
		}
		if len(got) != c.want {
			t.Fatalf("qty=%d 应命中 %d 条，实际 %d: %+v", c.qty, c.want, len(got), got)
		}
		if got[0].ID != c.best {
			t.Fatalf("qty=%d 最优价应是 %d，实际 %d", c.qty, c.best, got[0].ID)
		}
		t.Logf("qty=%d -> %d 条，最优 minQty=%d price=%d", c.qty, len(got), got[0].MinQtyMilli, got[0].PriceMicro)
	}

	// 关键字仍按商品名称/编码过滤。
	if hit, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, Keyword: "协议商"}); len(hit) != 3 {
		t.Fatalf("按商品名关键字应命中 3 条，实际 %d", len(hit))
	}
	if miss, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, Keyword: "不存在"}); len(miss) != 0 {
		t.Fatalf("不匹配的关键字不应命中，实际 %d", len(miss))
	}

	// 完全相同的阶梯（伙伴+商品+min_qty+有效期起止）再次保存：更新原行，不新增。
	dup := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 10_000, PriceMicro: 94_000,
		ValidFrom: "2025-01-01", ValidTo: "2025-12-31", Remark: "调价",
	})
	if dup.ID != tier10.ID {
		t.Fatalf("重复阶梯应更新原行 %d，实际新 id %d", tier10.ID, dup.ID)
	}
	again, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	if len(again) != 3 {
		t.Fatalf("重复阶梯不应新增，实际 %d 条", len(again))
	}
	if again[0].ID != tier100.ID || again[1].ID != tier10.ID || again[1].PriceMicro != 94_000 {
		t.Fatalf("重复阶梯更新后列表不对: %+v", again)
	}
	t.Logf("重复阶梯更新原行: id=%d price=%d，条数仍为 %d", dup.ID, dup.PriceMicro, len(again))

	// 有效期为空的阶梯也按「NULL = NULL」判重，不会因为 SQL 里 NULL 不等于 NULL 而插出第二行。
	dupBase := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 0, PriceMicro: 99_000,
	})
	if dupBase.ID != base.ID {
		t.Fatalf("无有效期的重复阶梯应更新原行 %d，实际新 id %d", base.ID, dupBase.ID)
	}
	afterBaseDup, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	if len(afterBaseDup) != 3 {
		t.Fatalf("无有效期的重复阶梯不应新增，实际 %d 条", len(afterBaseDup))
	}
	t.Logf("空有效期阶梯判重: id=%d price=%d，条数仍为 %d", dupBase.ID, dupBase.PriceMicro, len(afterBaseDup))

	// 按 id 修改：改数量/价格，仍命中同一行。
	upd := mustSavePrice(t, svc, ctx, PriceForm{
		ID: base.ID, PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 0, PriceMicro: 101_000, Remark: "改价",
	})
	if upd.ID != base.ID || upd.PriceMicro != 101_000 || upd.Remark != "改价" {
		t.Fatalf("按 id 修改应更新原行，实际: %+v", upd)
	}
	after, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	if len(after) != 3 || after[2].ID != base.ID || after[2].PriceMicro != 101_000 {
		t.Fatalf("按 id 修改后列表不对: %+v", after)
	}
	t.Logf("按 id 修改: id=%d price=%d", upd.ID, upd.PriceMicro)

	// 按 id 清空有效期：空日期应落 NULL（而不是保留旧值）。
	cleared := mustSavePrice(t, svc, ctx, PriceForm{
		ID: tier10.ID, PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 10_000, PriceMicro: 94_000,
	})
	if cleared.ValidFrom != "" || cleared.ValidTo != "" {
		t.Fatalf("清空有效期失败，返回: %+v", cleared)
	}
	clearedList, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	for _, r := range clearedList {
		if r.ID == tier10.ID && (r.ValidFrom != "" || r.ValidTo != "") {
			t.Fatalf("清空有效期后库里仍有旧日期: %+v", r)
		}
	}
	t.Logf("按 id 清空有效期: id=%d valid=%s~%s", cleared.ID, cleared.ValidFrom, cleared.ValidTo)

	// 软删后不可见，重复删除报不存在。
	if err := svc.DeletePrice(ctx, tier100.ID); err != nil {
		t.Fatalf("删除阶梯失败: %v", err)
	}
	left, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID})
	if len(left) != 2 {
		t.Fatalf("删除后应剩 2 条，实际 %d", len(left))
	}
	if err := svc.DeletePrice(ctx, tier100.ID); err == nil {
		t.Fatal("重复删除应报不存在")
	}
}

// TestPartnerPriceOnDate 覆盖有效期边界（起止当天都算有效）与 qtyMilli+onDate 组合过滤。
func TestPartnerPriceOnDate(t *testing.T) {
	svc, ctx, partnerID, goodsID := priceFixture(t)

	base := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 0, PriceMicro: 100_000,
	})
	spring := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 10_000, PriceMicro: 95_000,
		ValidFrom: "2025-03-01", ValidTo: "2025-03-31",
	})
	summer := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 10_000, PriceMicro: 93_000,
		ValidFrom: "2025-06-01", ValidTo: "2025-08-31",
	})
	oneDay := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 50_000, PriceMicro: 90_000,
		ValidFrom: "2025-05-20", ValidTo: "2025-05-20",
	})

	check := func(why string, q PriceQuery, wantIDs ...idgen.ID) {
		t.Helper()
		q.PartnerID, q.GoodsID = partnerID, goodsID
		got, err := svc.ListPrices(ctx, q)
		if err != nil {
			t.Fatalf("%s 查询失败: %v", why, err)
		}
		if len(got) != len(wantIDs) {
			t.Fatalf("%s 应命中 %d 条，实际 %d: %+v", why, len(wantIDs), len(got), got)
		}
		for i, want := range wantIDs {
			if got[i].ID != want {
				t.Fatalf("%s 第 %d 条应是 %d，实际 %d（%+v）", why, i+1, want, got[i].ID, got)
			}
		}
		t.Logf("%s -> %d 条: %+v", why, len(got), idsOf(got))
	}

	// 起止当天都算有效，前一天/后一天不算。
	check("2025-02-28（spring 开始前一天）", PriceQuery{OnDate: priceDay(t, "2025-02-28")}, base.ID)
	check("2025-03-01（spring 开始当天）", PriceQuery{OnDate: priceDay(t, "2025-03-01")}, spring.ID, base.ID)
	check("2025-03-31（spring 结束当天）", PriceQuery{OnDate: priceDay(t, "2025-03-31")}, spring.ID, base.ID)
	check("2025-04-01（spring 结束后一天）", PriceQuery{OnDate: priceDay(t, "2025-04-01")}, base.ID)
	check("2025-05-20（仅一天有效的阶梯）", PriceQuery{OnDate: priceDay(t, "2025-05-20")}, oneDay.ID, base.ID)
	check("2025-05-19（oneDay 前一天）", PriceQuery{OnDate: priceDay(t, "2025-05-19")}, base.ID)
	check("2025-05-21（oneDay 后一天）", PriceQuery{OnDate: priceDay(t, "2025-05-21")}, base.ID)

	// 同 min_qty 的两档靠有效期区分：任何一天最多只有一档命中（按 id 降序时新的在前）。
	check("2025-06-01（summer 开始当天）", PriceQuery{OnDate: priceDay(t, "2025-06-01")}, summer.ID, base.ID)
	check("2025-08-31（summer 结束当天）", PriceQuery{OnDate: priceDay(t, "2025-08-31")}, summer.ID, base.ID)
	check("2025-09-01（summer 结束后一天）", PriceQuery{OnDate: priceDay(t, "2025-09-01")}, base.ID)

	// qtyMilli + onDate 组合：只保留达到数量且当天有效的阶梯。
	check("qty=10000 onDate=2025-03-15", PriceQuery{QtyMilli: priceQty(10_000), OnDate: priceDay(t, "2025-03-15")}, spring.ID, base.ID)
	check("qty=10000 onDate=2025-09-01", PriceQuery{QtyMilli: priceQty(10_000), OnDate: priceDay(t, "2025-09-01")}, base.ID)
	check("qty=50000 onDate=2025-05-20", PriceQuery{QtyMilli: priceQty(50_000), OnDate: priceDay(t, "2025-05-20")}, oneDay.ID, base.ID)
	check("qty=50000 onDate=2025-05-21", PriceQuery{QtyMilli: priceQty(50_000), OnDate: priceDay(t, "2025-05-21")}, base.ID)

	// 不限日期的阶梯在任意日期都有效；不传 qty/onDate 时仍返回全部（min_qty 降序，同档按 id 降序）。
	check("不传 qty/onDate", PriceQuery{}, oneDay.ID, summer.ID, spring.ID, base.ID)
}

// TestPartnerPriceValidation 覆盖 min_qty、有效期区间与其它非法入参。
func TestPartnerPriceValidation(t *testing.T) {
	svc, ctx, partnerID, goodsID := priceFixture(t)

	bad := []struct {
		why string
		f   PriceForm
	}{
		{"负最小数量", PriceForm{PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: -1, PriceMicro: 1}},
		{"负协议价", PriceForm{PartnerID: partnerID, GoodsID: goodsID, PriceMicro: -1}},
		{"开始晚于结束", PriceForm{PartnerID: partnerID, GoodsID: goodsID, PriceMicro: 1, ValidFrom: "2025-02-02", ValidTo: "2025-02-01"}},
		{"日期格式非法", PriceForm{PartnerID: partnerID, GoodsID: goodsID, PriceMicro: 1, ValidFrom: "2025-13-01"}},
		{"缺伙伴", PriceForm{GoodsID: goodsID, PriceMicro: 1}},
		{"缺商品", PriceForm{PartnerID: partnerID, PriceMicro: 1}},
		{"商品不存在", PriceForm{PartnerID: partnerID, GoodsID: idgen.ID(999_999), PriceMicro: 1}},
		{"按 id 修改不存在的行", PriceForm{ID: idgen.ID(999_999), PartnerID: partnerID, GoodsID: goodsID, PriceMicro: 1}},
	}
	for _, c := range bad {
		if _, err := svc.SavePrice(ctx, c.f); err == nil {
			t.Fatalf("%s 应被拒绝", c.why)
		} else {
			t.Logf("%s 被拒: %v", c.why, err)
		}
	}

	// 同一天起止是合法区间。
	v := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 0, PriceMicro: 88_000,
		ValidFrom: "2025-02-01", ValidTo: "2025-02-01",
	})
	if v.ValidFrom != "2025-02-01" || v.ValidTo != "2025-02-01" {
		t.Fatalf("同一天起止应被接受: %+v", v)
	}
	if got, _ := svc.ListPrices(ctx, PriceQuery{PartnerID: partnerID, GoodsID: goodsID, OnDate: priceDay(t, "2025-02-01")}); len(got) != 1 {
		t.Fatalf("同一天起止应在当天命中，实际 %d", len(got))
	}
}

func idsOf(rows []PriceView) []idgen.ID {
	out := make([]idgen.ID, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

// TestListPricesHTTPQuery 验证 HTTP 查询参数 qtyMilli / onDate 真的被解析并生效，
// 同时不传这两个参数时保持旧行为（返回全部阶梯）。
func TestListPricesHTTPQuery(t *testing.T) {
	svc, ctx, partnerID, goodsID := priceFixture(t)

	base := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 0, PriceMicro: 100_000,
	})
	spring := mustSavePrice(t, svc, ctx, PriceForm{
		PartnerID: partnerID, GoodsID: goodsID, MinQtyMilli: 10_000, PriceMicro: 95_000,
		ValidFrom: "2025-03-01", ValidTo: "2025-03-31",
	})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	// 绕过登录中间件，直接把测试租户放进请求上下文。
	r.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	r.GET("/partner-prices", NewHandler(svc).ListPrices)

	get := func(query string) (int, []PriceView) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/partner-prices?partnerId="+partnerID.String()+"&goodsId="+goodsID.String()+query, nil)
		r.ServeHTTP(w, req)
		var body struct {
			Code int         `json:"code"`
			Data []PriceView `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("解析响应失败: %v（%s）", err, w.Body.String())
		}
		return body.Code, body.Data
	}

	// 旧行为：不带 qtyMilli / onDate 返回全部阶梯。
	code, all := get("")
	if code != 0 || len(all) != 2 || all[0].ID != spring.ID || all[1].ID != base.ID {
		t.Fatalf("不带过滤应返回全部阶梯，code=%d data=%+v", code, all)
	}

	// qtyMilli + onDate：只保留数量达到且当天有效的阶梯，第一条为最优价。
	code, filtered := get("&qtyMilli=10000&onDate=2025-03-15")
	if code != 0 || len(filtered) != 2 || filtered[0].ID != spring.ID || filtered[0].PriceMicro != 95_000 {
		t.Fatalf("qtyMilli+onDate 过滤结果不对，code=%d data=%+v", code, filtered)
	}
	t.Logf("HTTP qtyMilli=10000 onDate=2025-03-15 -> %d 条，最优 price=%d", len(filtered), filtered[0].PriceMicro)

	// 超出有效期后只剩无有效期的阶梯。
	code, expired := get("&qtyMilli=10000&onDate=2025-04-01")
	if code != 0 || len(expired) != 1 || expired[0].ID != base.ID {
		t.Fatalf("过期后应只剩基础价，code=%d data=%+v", code, expired)
	}

	// 非法参数直接 400，而不是静默忽略。
	if code, _ := get("&qtyMilli=abc"); code == 0 {
		t.Fatal("非法 qtyMilli 应返回错误")
	}
	if code, _ := get("&onDate=2025-13-40"); code == 0 {
		t.Fatal("非法 onDate 应返回错误")
	}
}
