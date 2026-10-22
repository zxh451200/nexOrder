package reportset

import (
	"testing"

	"nextorder--git/internal/pkg/dbtest"
)

// 新增数据集必须在真库上编译并执行一次：白名单测试只证「拒绝」，证不了列名写错。
// 两个引擎都跑（dbtest.Engine 决定），空表也应返回 0 行而不是 SQL 错误。
func TestNewDatasetsBuildAndExecute(t *testing.T) {
	db := dbtest.Open(t)
	engine := EngineMySQL
	if dbtest.Engine() == "postgres" {
		engine = EnginePostgres
	}
	for _, name := range []string{"invoice_summary", "assembly_summary", "cost_adjust_summary"} {
		ds, ok := Lookup(name)
		if !ok {
			t.Fatalf("数据集 %s 未注册", name)
		}
		q := Query{
			GroupBy: []string{ds.Dims[0].Name},
			Metrics: []string{ds.Metrics[0].Name},
			Limit:   10,
		}
		built, err := Build(ds, engine, q, []string{ds.Main + ".tenant_id = ?"}, []any{int64(dbtest.TenantID)})
		if err != nil {
			t.Fatalf("%s 编译失败: %v", name, err)
		}
		rows, err := db.Raw(built.SQL, built.Args...).Rows()
		if err != nil {
			t.Fatalf("%s 执行失败: %v\nSQL: %s", name, err, built.SQL)
		}
		_ = rows.Close()
	}
}
