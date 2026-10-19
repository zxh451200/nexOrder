package report

import (
	"context"
	"strings"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/reportset"
	"nextorder--git/pkg/idgen"

	"gorm.io/gorm"
)

// 真库测试。这里的断言 sqlmock 一条都证不了：它只匹配 SQL 文本，从不执行。
// 不给 DSN 会 skip，而 skip 不等于通过。

const meUser = int64(9900010001)
const otherUser = int64(9900010002)

func fixture(t *testing.T) (*Service, *gorm.DB, context.Context) {
	t.Helper()
	db := dbtest.Open(t)
	return NewService(db), db, tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
}

// seedDocs 插两张销售单：不同经办人、不同客户，金额刻意不等，便于判断合计有没有被裁剪。
func seedDocs(t *testing.T, db *gorm.DB) {
	t.Helper()
	rows := []struct {
		id, owner, cust int64
		amount          int64
		code            string
	}{
		{7001, meUser, 5001, 11100, "SO-MINE"},
		{7002, otherUser, 5002, 22200, "SO-THEIRS"},
	}
	for _, r := range rows {
		if err := db.Exec("INSERT INTO biz_sales (id, tenant_id, code, doc_date, status, owner_id, customer_id, total_amount_cent, created_at, updated_at) "+
			"VALUES (?,?,?,?,'approved',?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
			r.id, dbtest.TenantID, r.code, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), r.owner, r.cust, r.amount).Error; err != nil {
			t.Fatalf("预置销售单失败: %v", err)
		}
		// 明细行也要有：多数度量是 SUM(biz_sales_item.amount_cent)，没有明细时它会返回 NULL，
		// 那样"金额被裁剪"这条断言其实什么都没测到（实测就踩到了：受限组 amount_cent=<nil>）。
		if err := db.Exec("INSERT INTO biz_sales_item (id, tenant_id, doc_id, line_no, goods_id, qty_milli, amount_cent, created_at, updated_at) "+
			"VALUES (?,?,?,1,9001,1000,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
			r.id*10+1, dbtest.TenantID, r.id, r.amount).Error; err != nil {
			t.Fatalf("预置销售明细失败: %v", err)
		}
	}
}

// amountOf 取一行之内的金额度量值（度量别名以 amount 开头），避开把注册表别名抄进测试。
func amountOf(t *testing.T, row Row) int64 {
	t.Helper()
	for k, v := range row {
		if !strings.Contains(k, "amount") {
			continue
		}
		switch n := v.(type) {
		case int64:
			return n
		case nil:
			t.Fatalf("金额度量 %s 是 NULL——度量列名或数据不符合预期，断言会失去意义", k)
		default:
			t.Fatalf("金额度量 %s 类型意外 %T", k, v)
		}
	}
	t.Fatal("结果里没有金额度量")
	return 0
}

// pickNames 从注册表现取维度/度量名。
// 不在测试里抄一份注册表：抄出来的那份会和真表分叉，届时"通过"只证明了我的抄写和代码一致。
func pickNames(t *testing.T) (string, string) {
	t.Helper()
	ds, ok := reportset.Lookup("sales_summary")
	if !ok {
		t.Fatal("sales_summary 数据集没注册")
	}
	if len(ds.Dims) == 0 || len(ds.Metrics) == 0 {
		t.Fatal("sales_summary 没有维度或度量")
	}
	dim := ds.Dims[0].Name
	for _, d := range ds.Dims {
		if strings.Contains(d.Name, "customer") {
			dim = d.Name
			break
		}
	}
	return dim, ds.Metrics[0].Name
}

func defOf(dim, metric string) *Report {
	return &Report{Code: "r1", Name: "销售汇总测试", Dataset: "sales_summary",
		GroupBy: `["` + dim + `"]`, Metrics: `["` + metric + `"]`, Filters: `[]`,
		Chart: "table", Enabled: true, Shared: true, OwnerID: idgen.ID(meUser)}
}

func TestScopeLimitsAggregationBeforeSum(t *testing.T) {
	svc, db, ctx := fixture(t)
	seedDocs(t, db)
	dim, metric := pickNames(t)

	all := &datascope.Scope{All: true, UserID: idgen.ID(meUser)}
	res, err := svc.Run(ctx, defOf(dim, metric), all, 100)
	if err != nil {
		t.Fatalf("全量范围运行失败: %v", err)
	}
	if len(res.Rows) < 2 {
		t.Fatalf("全量范围应看到两个客户的分组，实际 %d 行：%+v", len(res.Rows), res.Rows)
	}

	limited := &datascope.Scope{UserID: idgen.ID(meUser)}
	res2, err := svc.Run(ctx, defOf(dim, metric), limited, 100)
	if err != nil {
		t.Fatalf("受限范围运行失败: %v", err)
	}
	if len(res2.Rows) != 1 {
		t.Fatalf("受限范围只应看到自己经手的那一张，实际 %d 行：%+v", len(res2.Rows), res2.Rows)
	}
	// 裁剪必须在聚合之前：受限那组的金额只能是我那张的 111.00 元 = 11100 分。
	if got := amountOf(t, res2.Rows[0]); got != 11100 {
		t.Errorf("受限范围的合计应只含自己那张（11100 分），实际 %d 分——合计被别人的单据污染了", got)
	}
	var sum int64
	for _, row := range res.Rows {
		sum += amountOf(t, row)
	}
	if sum != 33300 {
		t.Errorf("全量范围合计应为 33300 分，实际 %d（两行都插进去才对）", sum)
	}
	t.Logf("全量 %d 组共 %d 分 / 受限 %d 组 %d 分", len(res.Rows), sum, len(res2.Rows), amountOf(t, res2.Rows[0]))
}

// TestCorruptDefinitionRejected 钉住一条判断：报表定义损坏时必须报错，不能按空处理。
//
// 按空处理在安全上没错（脏值不拼 SQL），但会返回一张**口径不同**的报表：
// group_by 解析失败当成"没有分组"，用户看到的是总计而不是明细分组，却没有任何提示。
// 出数路径宁可失败，也不能悄悄给一个错答案。
func TestCorruptDefinitionRejected(t *testing.T) {
	svc, db, ctx := fixture(t)
	seedDocs(t, db)
	dim, metric := pickNames(t)

	corrupt := []struct {
		what       string
		group, met string
	}{
		{"group_by 带裸引号", `["customer") FROM biz_sales -- "]`, `["` + metric + `"]`},
		{"group_by 不是数组", `"customer"`, `["` + metric + `"]`},
		{"metrics 被截断", `["` + dim + `"]`, `["amount`},
		{"filters 是坏对象", `["` + dim + `"]`, `["` + metric + `"]`},
	}
	for i, c := range corrupt {
		m := &Report{Code: "rc" + string(rune('0'+i)), Name: "坏定义", Dataset: "sales_summary",
			GroupBy: c.group, Metrics: c.met, Chart: "table", Enabled: true, Shared: true,
			OwnerID: idgen.ID(meUser)}
		if c.what == "filters 是坏对象" {
			m.Filters = `{"不是数组"`
		}
		if _, err := svc.Run(ctx, m, &datascope.Scope{All: true, UserID: idgen.ID(meUser)}, 20); err == nil {
			t.Errorf("%s 竟然放行并出数——损坏的定义必须报错", c.what)
		}
		if err := svc.Check(m); err == nil {
			t.Errorf("%s 通过了 Check——保存/导出前的口径与 Run 不一致", c.what)
		}
	}
}

// TestUnregisteredNamesRejected 是注入边界在 service 层的复证（reportset 自己有一组更细的）。
// 必须断言"真的被拒"，而不是"没返回数据"。
func TestUnregisteredNamesRejected(t *testing.T) {
	svc, db, ctx := fixture(t)
	seedDocs(t, db)
	_, metric := pickNames(t)

	bad := []string{
		"not_a_real_column",
		`customer") FROM biz_sales -- `,
		"1; DROP TABLE biz_sales",
		"customer_id, (SELECT password FROM sys_user LIMIT 1)",
	}
	for _, b := range bad {
		if _, err := svc.Run(ctx, defOf(b, metric), &datascope.Scope{All: true, UserID: idgen.ID(meUser)}, 50); err == nil {
			t.Errorf("未注册的维度 %q 被放行——白名单没牙", b)
		}
	}
	for _, b := range bad {
		m := defOf("customer_id_or_whatever", b)
		m.GroupBy = `[]`
		if _, err := svc.Run(ctx, m, &datascope.Scope{All: true, UserID: idgen.ID(meUser)}, 50); err == nil {
			t.Errorf("未注册的度量 %q 被放行", b)
		}
	}

	// 注入尝试之后表还在：被拒必须是"根本没走到数据库"，而不是执行后返回空。
	var n int64
	if err := db.Table("biz_sales").Where("tenant_id = ?", dbtest.TenantID).Count(&n).Error; err != nil {
		t.Fatalf("复核 biz_sales 失败: %v", err)
	}
	if n != 2 {
		t.Fatalf("biz_sales 应仍有 2 行，实际 %d（说明有语句被执行过）", n)
	}
}

func TestUnknownDatasetRejected(t *testing.T) {
	svc, _, ctx := fixture(t)
	m := defOf("customer", "amount")
	m.Dataset = "no_such_dataset"
	if _, err := svc.Run(ctx, m, &datascope.Scope{All: true, UserID: idgen.ID(meUser)}, 10); err == nil {
		t.Fatal("未注册的数据集必须被拒")
	}
	m.Dataset = "sales_summary"
	m.Enabled = false
	if _, err := svc.Run(ctx, m, &datascope.Scope{All: true, UserID: idgen.ID(meUser)}, 10); err == nil {
		t.Fatal("已停用的报表定义必须被拒")
	}
}
