package dbcheck

import (
	"testing"

	"nextorder--git/internal/pkg/dbtest"
)

// TestBusinessConstraints 断言 P2 定稿表上约束的**行为**，而不只是「建表没报错」。
// 建表顺利不代表约束对：唯一索引写错列、该唯一的写成普通索引、
// 或者反过来给软删除表加了唯一索引（软删掉的旧行会永久占住那个号）——三种都能建表成功。
//
// 本文件是 business_ddl_test.go 里 P1 那组负向控制的续集，覆盖 009-016。
// 引擎由 NEXORDER_TEST_ENGINE 选择，两个引擎要各跑一次（同一进程里跑两个引擎会共用
// 同一个临时库名，所以不在这里做子测试并行）。
func TestBusinessConstraints(t *testing.T) {
	gdb := dbtest.Open(t)
	engine := dbtest.Engine()
	db, err := gdb.DB()
	if err != nil {
		t.Fatalf("取 *sql.DB 失败: %v", err)
	}

	ok := func(stmt string) {
		t.Helper()
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s 预期成功却失败: %v\n%s", engine, err, stmt)
		}
	}
	mustReject := func(msg, stmt string) {
		t.Helper()
		if _, err := db.Exec(stmt); err == nil {
			t.Fatalf("%s 约束没生效：%s\n%s", engine, msg, stmt)
		} else {
			t.Logf("已按预期拒绝（%s）: %v", msg, err)
		}
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("%s 查询失败: %v\n%s", engine, err, q)
		}
		return n
	}

	ts := "CURRENT_TIMESTAMP"

	// 1) 明细行 (doc_id, line_no) 必须唯一：单据内行号重复会导致金额被重复计算。
	//    明细不随单据软删，所以这里应当由数据库兜住。
	ok("INSERT INTO biz_sales_item (id, tenant_id, doc_id, line_no, goods_id, qty_milli, created_at, updated_at) VALUES (1, 1, 100, 1, 10, 5000, " + ts + ", " + ts + ")")
	mustReject("同一单据内重复行号被放行",
		"INSERT INTO biz_sales_item (id, tenant_id, doc_id, line_no, goods_id, qty_milli, created_at, updated_at) VALUES (2, 1, 100, 1, 11, 5000, "+ts+", "+ts+")")
	// 唯一键必须是 (doc_id,line_no) 这个组合：换行号、换单据都要放行
	ok("INSERT INTO biz_sales_item (id, tenant_id, doc_id, line_no, goods_id, qty_milli, created_at, updated_at) VALUES (3, 1, 100, 2, 11, 5000, " + ts + ", " + ts + ")")
	ok("INSERT INTO biz_sales_item (id, tenant_id, doc_id, line_no, goods_id, qty_milli, created_at, updated_at) VALUES (4, 1, 101, 1, 10, 5000, " + ts + ", " + ts + ")")

	// 2) 号段唯一：同一 (租户,类型,日) 只允许一行。否则多实例各自 +1，会发出两个相同单号。
	ok("INSERT INTO biz_doc_seq (id, tenant_id, doc_type, day, seq, created_at, updated_at) VALUES (1, 1, 'sales_order', '20261110', 3, " + ts + ", " + ts + ")")
	mustReject("号段重复被放行（多实例会撞号）",
		"INSERT INTO biz_doc_seq (id, tenant_id, doc_type, day, seq, created_at, updated_at) VALUES (2, 1, 'sales_order', '20261110', 0, "+ts+", "+ts+")")
	ok("INSERT INTO biz_doc_seq (id, tenant_id, doc_type, day, seq, created_at, updated_at) VALUES (3, 1, 'sales_out', '20261110', 0, " + ts + ", " + ts + ")")
	ok("INSERT INTO biz_doc_seq (id, tenant_id, doc_type, day, seq, created_at, updated_at) VALUES (4, 2, 'sales_order', '20261110', 0, " + ts + ", " + ts + ")")

	// 3) 审批节点 (flow_id, node_no) 唯一：同一流程出现两个 1 号节点，会签的「是否全通过」计数直接失真。
	ok("INSERT INTO biz_flow (id, tenant_id, code, name, doc_type, enabled, created_at, updated_at) VALUES (1, 1, 'F1', '销售审批', 'sales_order', TRUE, " + ts + ", " + ts + ")")
	ok("INSERT INTO biz_flow_node (id, tenant_id, flow_id, node_no, name, mode, approver_source, created_at, updated_at) VALUES (1, 1, 1, 1, '主管', 'or_sign', 'role', " + ts + ", " + ts + ")")
	mustReject("同一流程重复节点号被放行",
		"INSERT INTO biz_flow_node (id, tenant_id, flow_id, node_no, name, mode, approver_source, created_at, updated_at) VALUES (2, 1, 1, 1, '财务', 'or_sign', 'role', "+ts+", "+ts+")")
	ok("INSERT INTO biz_flow_node (id, tenant_id, flow_id, node_no, name, mode, approver_source, created_at, updated_at) VALUES (3, 1, 1, 2, '财务', 'countersign', 'role', " + ts + ", " + ts + ")")

	// 4) 反向控制：单据主表的 code 是**普通索引**，数据库必须允许重复。
	//    biz_sales 带 deleted_at，按框架惯例（sys_user 同为软删除 + 普通索引）不能在库里建唯一，
	//    否则作废掉的单号会被永久占住。重复由服务层拦 —— 这条断言的作用是把「别顺手加唯一索引」钉住。
	ok("INSERT INTO biz_sales (id, tenant_id, code, doc_date, status, created_at, updated_at) VALUES (1, 1, 'DUP-CODE', '2026-11-10', 'draft', " + ts + ", " + ts + ")")
	ok("INSERT INTO biz_sales (id, tenant_id, code, doc_date, status, created_at, updated_at) VALUES (2, 1, 'DUP-CODE', '2026-11-10', 'draft', " + ts + ", " + ts + ")")
	if n := count("SELECT COUNT(*) FROM biz_sales WHERE code = 'DUP-CODE'"); n != 2 {
		t.Fatalf("%s 软删除主数据表按设计应允许重复 code，实际只有 %d 行（说明被加了唯一索引）", engine, n)
	}

	// 5) 库存单据明细必须允许负数量：红冲与报损都依赖它。哪天有人加了 CHECK(qty>0)，这条会红。
	ok("INSERT INTO biz_stock_doc (id, tenant_id, code, doc_date, status, doc_type, warehouse_id, created_at, updated_at) VALUES (1, 1, 'OUT1', '2026-11-10', 'approved', 'sales_out', 5, " + ts + ", " + ts + ")")
	ok("INSERT INTO biz_stock_doc_item (id, tenant_id, doc_id, line_no, goods_id, qty_milli, created_at, updated_at) VALUES (1, 1, 1, 1, 10, -500, " + ts + ", " + ts + ")")
	if n := count("SELECT COUNT(*) FROM biz_stock_doc_item WHERE qty_milli < 0"); n != 1 {
		t.Fatalf("%s 负数量明细应有 1 行（红冲依赖它），实际 %d", engine, n)
	}

	// 6) 核销不超额的对照列必须可用：settled_cent 与 biz_settle 合计要对得上。
	ok("INSERT INTO biz_bill (id, tenant_id, code, doc_date, status, partner_id, direction, amount_cent, settled_cent, currency, created_at, updated_at) VALUES (1, 1, 'AR1', '2026-11-10', 'approved', 7, 'receivable', 100000, 30000, 'CNY', " + ts + ", " + ts + ")")
	ok("INSERT INTO biz_settle (id, tenant_id, settle_type, bill_a_id, amount_cent, settle_date, period, created_at, updated_at) VALUES (1, 1, 'recv_from_pay', 1, 30000, '2026-11-10', '2026-11', " + ts + ", " + ts + ")")
	var settled int
	if err := db.QueryRow("SELECT settled_cent FROM biz_bill WHERE id = 1").Scan(&settled); err != nil {
		t.Fatalf("%s 读 settled_cent 失败: %v", engine, err)
	}
	if settled != 30000 {
		t.Fatalf("%s settled_cent 期望 30000，实际 %d", engine, settled)
	}

	// 7) 期间唯一：同一租户一个期间只能一行，否则结账状态会有两个真相。
	ok("INSERT INTO biz_period (id, tenant_id, period, status, closed_by, created_at, updated_at) VALUES (1, 1, '2026-11', 'closed', 9, " + ts + ", " + ts + ")")
	mustReject("同租户重复期间被放行",
		"INSERT INTO biz_period (id, tenant_id, period, status, closed_by, created_at, updated_at) VALUES (2, 1, '2026-11', 'open', 0, "+ts+", "+ts+")")

	t.Logf("%s：明细/号段/节点/期间唯一生效，软删表按设计放行重复 code，负数量放行，核销对照列可用", engine)
}
