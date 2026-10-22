package reportset

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"nextorder--git/core/response"
)

// 本文件是白名单的负向控制测试（不连库）：
// 它要证明「拒绝」真的会发生，而不是「没返回数据」。
// 判定标准统一是：必须拿到 400 的 *response.Error，并且错误文本里点名是哪个标识符被拒。

func mustRejected(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望拒绝 %q，实际返回 nil（白名单没牙）", want)
	}
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("期望业务错误，实际 %T: %v", err, err)
	}
	if re.Status != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %d（%v）", re.Status, err)
	}
	if !strings.Contains(re.Msg, want) {
		t.Fatalf("错误文本没点出被拒的标识符 %q：%q", want, re.Msg)
	}
}

// everyDataset 让每个用例都跑遍全部注册数据集，防止新加的数据集漏测。
func everyDataset(t *testing.T, fn func(*testing.T, *Dataset)) {
	t.Helper()
	for _, c := range Catalogs() {
		ds, ok := Lookup(c.Name)
		if !ok {
			t.Fatalf("目录里有 %s 但注册表查不到", c.Name)
		}
		t.Run(c.Name, func(t *testing.T) { fn(t, ds) })
	}
}

// B 用统一的前置裁剪条件（只有租户）编译一次：用例只关心白名单行为。
func B(ds *Dataset, eng Engine, q Query) (*Built, error) {
	return Build(ds, eng, q, []string{ds.Main + ".tenant_id = ?"}, []any{int64(1)})
}

// dimNames 取前 n 个维度的注册名。
func dimNames(ds *Dataset, n int) []string {
	out := make([]string, 0, n)
	for _, d := range ds.Dims[:n] {
		out = append(out, d.Name)
	}
	return out
}

func TestRegistryShape(t *testing.T) {
	catalogs := Catalogs()
	if len(catalogs) < 7 {
		t.Fatalf("数据集数量 %d，少于任务要求的 7 个", len(catalogs))
	}
	want := []string{"assembly_summary", "bill_aging", "cost_adjust_summary", "invoice_summary",
		"purchase_return_summary", "purchase_summary", "sales_return_summary",
		"sales_summary", "stock_balance", "stock_ledger_flow"}
	got := make([]string, len(catalogs))
	for i, c := range catalogs {
		got[i] = c.Name
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("数据集清单与预期不符：%v", got)
	}
	for _, c := range catalogs {
		if len(c.Dims) == 0 {
			t.Errorf("%s 没有维度", c.Name)
		}
		if len(c.Metrics) == 0 {
			t.Errorf("%s 没有度量", c.Name)
		}
		if len(c.Filters) == 0 {
			t.Errorf("%s 没有过滤列", c.Name)
		}
	}
}

// TestUnknownIdentifiersRejected 是主要的负向控制：
// 每个数据集的每个注册名都改成「差一个字母」的写法，必须全部被拒。
func TestUnknownIdentifiersRejected(t *testing.T) {
	everyDataset(t, func(t *testing.T, ds *Dataset) {
		for _, d := range ds.Dims {
			bad := mutate(d.Name)
			_, err := B(ds, EngineMySQL, Query{GroupBy: []string{bad}, Metrics: namesOf(ds.Metrics)})
			mustRejected(t, err, bad)
		}
		for _, m := range ds.Metrics {
			bad := mutate(m.Name)
			_, err := B(ds, EngineMySQL, Query{GroupBy: dimNames(ds, 1), Metrics: []string{bad}})
			mustRejected(t, err, bad)
		}
		for _, f := range ds.Filters {
			bad := mutate(f.Name)
			_, err := B(ds, EngineMySQL, Query{
				GroupBy: dimNames(ds, 1), Metrics: namesOf(ds.Metrics),
				Conds: []Cond{{Field: bad, Op: "eq", Values: []string{"1"}}},
			})
			mustRejected(t, err, bad)
		}
	})
}

// TestInjectionPayloadsRejected 直接灌常见注入串：它们既不是注册名，也不许出现在生成的 SQL 里。
func TestInjectionPayloadsRejected(t *testing.T) {
	payloads := []string{
		"customer_id; DROP TABLE biz_sales",
		"customer_id) OR 1=1 --",
		"(SELECT password FROM sys_user LIMIT 1)",
		"1=1",
		"amount_cent AS leaked",
		"",
		"   ",
		"CUSTOMER_ID", // 大小写不同也不算命中：白名单是精确匹配
		"customer",
	}
	ds, _ := Lookup("sales_summary")
	for _, p := range payloads {
		_, err := B(ds, EngineMySQL, Query{GroupBy: []string{p}, Metrics: []string{"amount_cent"}})
		if p == "customer" { // 这个是注册名，必须放行
			if err != nil {
				t.Fatalf("注册名 %q 被误拒：%v", p, err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("注入串被当成标识符放行了：%q", p)
		}
		var re *response.Error
		if !errors.As(err, &re) || re.Status != http.StatusBadRequest {
			t.Fatalf("期望 400，实际 %v", err)
		}
	}
}

func TestSQLOutputHasNoRequestText(t *testing.T) {
	ds, _ := Lookup("sales_summary")
	evil := "customer_id) OR (SELECT password FROM sys_user"
	_, err := B(ds, EngineMySQL, Query{GroupBy: []string{evil}, Metrics: []string{"amount_cent"}})
	if err == nil {
		t.Fatal("期望拒绝")
	}
	// 合法请求下，SQL 里也只该有注册表的字面量。
	b, err := B(ds, EngineMySQL, Query{
		GroupBy: []string{"customer", "doc_month"}, Metrics: []string{"amount_cent", "doc_count"},
		Conds: []Cond{{Field: "doc_date", Op: "between", Values: []string{"2026-01-01", "2026-03-31"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{"SELECT", "FROM biz_sales", "GROUP BY", "LIMIT"} {
		if !strings.Contains(b.SQL, frag) {
			t.Errorf("生成的 SQL 缺少 %q：%s", frag, b.SQL)
		}
	}
	if strings.Contains(b.SQL, "$") || strings.Count(b.SQL, "?") != len(b.Args) {
		t.Errorf("占位符与参数个数不匹配：%s / %d 个参数", b.SQL, len(b.Args))
	}
}

// TestDialectExpressions 盯住方言差异：分桶与整数除必须两份，且不许写死一种。
func TestDialectExpressions(t *testing.T) {
	cases := []struct {
		eng    Engine
		wantIn []string
		notIn  []string
	}{
		{EngineMySQL, []string{"DATE_FORMAT(biz_sales.doc_date, '%Y-%m')"}, []string{"to_char"}},
		{EnginePostgres, []string{"to_char(biz_sales.doc_date, 'YYYY-MM')"}, []string{"DATE_FORMAT"}},
	}
	for _, c := range cases {
		ds, _ := Lookup("sales_summary")
		b, err := B(ds, c.eng, Query{GroupBy: []string{"doc_month"}, Metrics: []string{"amount_cent"}})
		if err != nil {
			t.Fatalf("%s: %v", c.eng, err)
		}
		for _, w := range c.wantIn {
			if !strings.Contains(b.SQL, w) {
				t.Errorf("%s 期望包含 %q，实际：%s", c.eng, w, b.SQL)
			}
		}
		for _, n := range c.notIn {
			if strings.Contains(b.SQL, n) {
				t.Errorf("%s 不应包含另一种方言的 %q：%s", c.eng, n, b.SQL)
			}
		}
	}
}

// TestStockValueIntegerOnly 盯住库存金额的整数除：MySQL 必须用 DIV（/ 会返回 decimal）。
func TestStockValueIntegerOnly(t *testing.T) {
	ds, _ := Lookup("stock_balance")
	for _, c := range []struct {
		eng  Engine
		want string
		deny string
	}{
		{EngineMySQL, "DIV 100000", "/ 100000"},
		{EnginePostgres, "/ 100000", "DIV"},
	} {
		b, err := B(ds, c.eng, Query{GroupBy: []string{"warehouse"}, Metrics: []string{"value_cent"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.SQL, c.want) {
			t.Errorf("%s 期望 %q，实际：%s", c.eng, c.want, b.SQL)
		}
		if strings.Contains(b.SQL, c.deny) {
			t.Errorf("%s 不该出现 %q：%s", c.eng, c.deny, b.SQL)
		}
	}
}

// TestAgingBucketParity 盯住账龄分档在两引擎里的形状：
// MySQL 用 DATEDIFF(CURDATE(), …)，PostgreSQL 用 date 相减；两边档位文本必须一致。
func TestAgingBucketParity(t *testing.T) {
	ds, _ := Lookup("bill_aging")
	for _, eng := range []Engine{EngineMySQL, EnginePostgres} {
		b, err := B(ds, eng, Query{GroupBy: []string{"aging_bucket"}, Metrics: []string{"open_cent"}})
		if err != nil {
			t.Fatalf("%s: %v", eng, err)
		}
		for _, bucket := range []string{"'not_due'", "'1_30'", "'31_60'", "'61_90'", "'over_90'"} {
			if !strings.Contains(b.SQL, bucket) {
				t.Errorf("%s 的分档缺少 %s：%s", eng, bucket, b.SQL)
			}
		}
	}
}

func TestOperatorWhitelist(t *testing.T) {
	ds, _ := Lookup("sales_summary")
	if _, err := B(ds, EngineMySQL, Query{
		GroupBy: []string{"customer"}, Metrics: []string{"amount_cent"},
		Conds: []Cond{{Field: "customer", Op: "like", Values: []string{"%a%"}}},
	}); err == nil {
		t.Fatal("未注册的操作符必须被拒")
	} else {
		mustRejected(t, err, "like")
	}
	// 值个数不匹配、值的类型不对也要拒。
	for _, c := range []Cond{
		{Field: "doc_date", Op: "between", Values: []string{"2026-01-01"}},
		{Field: "doc_date", Op: "eq", Values: []string{"2026-1-1"}},
		{Field: "doc_date", Op: "eq", Values: []string{"not-a-date"}},
		{Field: "customer", Op: "eq", Values: []string{"abc"}},
		{Field: "customer", Op: "in", Values: nil},
	} {
		if _, err := B(ds, EngineMySQL, Query{GroupBy: []string{"customer"}, Metrics: []string{"amount_cent"}, Conds: []Cond{c}}); err == nil {
			t.Fatalf("脏条件被放行：%+v", c)
		}
	}
	b, err := B(ds, EngineMySQL, Query{
		GroupBy: []string{"customer"}, Metrics: []string{"amount_cent"},
		Conds: []Cond{{Field: "customer", Op: "in", Values: []string{"1", "2", "3"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.SQL, "?") != len(b.Args) {
		t.Fatalf("占位符与参数对不上：%s", b.SQL)
	}
}

// TestLimitClamped 上限必须收进 SQL，而不是照抄请求。
func TestLimitClamped(t *testing.T) {
	ds, _ := Lookup("sales_summary")
	for _, q := range []Query{{Metrics: []string{"amount_cent"}, Limit: 999999}, {Metrics: []string{"amount_cent"}, Limit: -5}} {
		b, err := B(ds, EngineMySQL, q)
		if err != nil {
			t.Fatal(err)
		}
		if b.Limit != MaxLimit || !strings.Contains(b.SQL, "LIMIT 5000") {
			t.Fatalf("上限没有收敛：%d / %s", b.Limit, b.SQL)
		}
	}
}

// TestCatalogHidesColumns 目录不许把真实列名或表达式漏给前端。
func TestCatalogHidesColumns(t *testing.T) {
	for _, c := range Catalogs() {
		text := c.Name + c.Title
		for _, d := range c.Dims {
			text += d.Name + d.Label + d.Lookup + d.Dict
		}
		for _, m := range c.Metrics {
			text += m.Name + m.Label + m.Unit
		}
		for _, f := range c.Filters {
			text += f.Name + f.Label
		}
		for _, leak := range []string{"biz_sales.", "DATE_FORMAT", "SUM(", "to_char", "customer_id"} {
			if strings.Contains(text, leak) {
				t.Errorf("目录泄漏了 %q：%s", leak, text)
			}
		}
	}
}

// TestEngineOf 认方言：mariadb 走 mysql 驱动，必须回 mysql 表达式。
func TestEngineOf(t *testing.T) {
	for name, want := range map[string]Engine{
		"mysql": EngineMySQL, "MySQL": EngineMySQL, "mariadb": EngineMySQL,
		"postgres": EnginePostgres, "postgresql": EnginePostgres, "": EngineMySQL,
	} {
		if got := EngineOf(name); got != want {
			t.Errorf("EngineOf(%q) = %s，期望 %s", name, got, want)
		}
	}
}

// mutate 造「只差一个字母」的名字：这是负向控制最容易糊弄过去的一种输入
// （如果实现做的是前缀匹配或模糊清洗，这类输入会静默通过）。
func mutate(s string) string {
	if s == "" {
		return "x"
	}
	if s[len(s)-1] == 'z' {
		return s[:len(s)-1] + "y"
	}
	return s + string(s[len(s)-1]+1)
}

func namesOf(ms []Metric) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Name
	}
	return out
}

func TestMutateIsActuallyDifferent(t *testing.T) {
	// 自检：mutate 必须真的改出不同的名字，否则上面所有负向控制都是空的。
	if mutate("customer") == "customer" {
		t.Fatal("mutate 无效")
	}
}
