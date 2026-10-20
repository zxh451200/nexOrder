// Package dbcheck 在真库上校验 migrations/business/ 的手写 DDL。
//
// 为什么需要它：sqlmock 只做正则匹配、从不执行 SQL，证明不了唯一索引、
// 幂等键 NULL 语义和 MySQL/PostgreSQL 的类型差异。这些 DDL 一旦在某环境执行过
// 就被 checksum 锁死（只能加新编号，不能改一个字节），所以必须在落库前跑通两个引擎。
//
// 用法（不给 DSN 就跳过，跳过不等于通过）：
//
//	NEXORDER_MYSQL_DSN='root:123456@tcp(127.0.0.1:3306)/mysql' go test ./internal/dbcheck/ -run MySQL -v
//	NEXORDER_PG_DSN='host=127.0.0.1 user=postgres password=123456 dbname=postgres port=5432 sslmode=disable' go test ./internal/dbcheck/ -run Postgres -v
package dbcheck

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	envMySQL = "NEXORDER_MYSQL_DSN"
	envPG    = "NEXORDER_PG_DSN"
)

// businessRoot 返回仓库内的 migrations/business 目录。
func businessRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	return filepath.Join(wd, "..", "..", "migrations", "business")
}

// statements 去掉 "--" 注释行并按分号切句。本目录下的迁移只有 DDL，
// 没有存储过程与字符串里的分号，所以简单切分是安全的。
func statements(sqlText string) []string {
	var kept []string
	for _, line := range strings.Split(sqlText, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	var out []string
	for _, s := range strings.Split(strings.Join(kept, "\n"), ";") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var identRe = regexp.MustCompile(`^[a-z0-9_]+$`)

// applyEngine 在指定引擎上建临时库、按文件名顺序执行全部业务迁移，返回可继续查询的连接。
func applyEngine(t *testing.T, engine string, open func(string) gorm.Dialector) *sql.DB {
	t.Helper()
	dir := filepath.Join(businessRoot(t), engine)
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("未发现 %s 迁移文件（目录 %s）", engine, dir)
	}
	sort.Strings(files)

	dsn := dsnFor(t, engine)
	gdb, err := gorm.Open(open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接 %s 失败: %v（DSN 来自 %s）", engine, dsnLabel(engine), err)
	}
	db, err := gdb.DB()
	if err != nil {
		t.Fatalf("取 *sql.DB 失败: %v", err)
	}
	// 临时对象名要建库/建模式，必须单连接才能保证 USE / search_path 不被换连接丢掉。
	db.SetMaxOpenConns(1)

	tmp := fmt.Sprintf("nexorder_ddlcheck_%d", os.Getpid())
	if !identRe.MatchString(tmp) {
		t.Fatalf("临时库名不合法: %s", tmp)
	}
	if err := createScratch(t, engine, db, tmp); err != nil {
		t.Fatalf("创建临时对象失败: %v", err)
	}
	t.Cleanup(func() { dropScratch(engine, db, tmp) })

	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读 %s 失败: %v", f, err)
		}
		for i, st := range statements(string(raw)) {
			if _, err := db.Exec(st); err != nil {
				t.Fatalf("%s 第 %d 条语句失败: %v\n%s", filepath.Base(f), i+1, err, st)
			}
		}
		t.Logf("applied %s", filepath.Base(f))
	}
	return db
}

func dsnLabel(engine string) string {
	if engine == "mysql" {
		return envMySQL
	}
	return envPG
}

func dsnFor(t *testing.T, engine string) string {
	t.Helper()
	key := dsnLabel(engine)
	dsn := strings.TrimSpace(os.Getenv(key))
	if dsn == "" {
		t.Skipf("未设置 %s，%s 的 DDL 本轮未在真库执行过（跳过不等于通过）", key, engine)
	}
	return dsn
}

func createScratch(t *testing.T, engine string, db *sql.DB, name string) error {
	if engine == "mysql" {
		_, err := db.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4")
		if err != nil {
			return err
		}
		_, err = db.Exec("USE " + name)
		return err
	}
	if _, err := db.Exec("CREATE SCHEMA " + name); err != nil {
		return err
	}
	_, err := db.Exec("SET search_path TO " + name)
	return err
}

func dropScratch(engine string, db *sql.DB, name string) {
	if engine == "mysql" {
		_, _ = db.Exec("DROP DATABASE IF EXISTS " + name)
		return
	}
	_, _ = db.Exec("DROP SCHEMA IF EXISTS " + name + " CASCADE")
}

func TestMySQLBusinessDDL(t *testing.T) {
	db := applyEngine(t, "mysql", mysql.Open)
	runControls(t, db, "mysql")
}

func TestPostgresBusinessDDL(t *testing.T) {
	db := applyEngine(t, "postgres", postgres.Open)
	runControls(t, db, "postgres")
}

// runControls 是三个负向控制：断言必须证明闸真的会红。
// 只验「建表成功」不够——唯一索引若写错列、幂等键若用空串而不是 NULL，建表照样通过。
func runControls(t *testing.T, db *sql.DB, engine string) {
	t.Helper()
	now := "CURRENT_TIMESTAMP"

	// 1) biz_stock 唯一键必须含 batch_id：同库同仓同货同批次要撞，换批次要放行。
	mustExec(t, db, "INSERT INTO biz_stock (id, tenant_id, goods_id, warehouse_id, batch_id, qty_milli, avg_unit_cost_micro, created_at, updated_at) VALUES (1, 1, 10, 100, 0, 5000, 0, "+now+", "+now+")")
	mustFail(t, db, "同 (tenant,warehouse,goods,batch) 未被唯一索引拒绝",
		"INSERT INTO biz_stock (id, tenant_id, goods_id, warehouse_id, batch_id, qty_milli, avg_unit_cost_micro, created_at, updated_at) VALUES (2, 1, 10, 100, 0, 1000, 0, "+now+", "+now+")")
	mustExec(t, db, "INSERT INTO biz_stock (id, tenant_id, goods_id, warehouse_id, batch_id, qty_milli, avg_unit_cost_micro, created_at, updated_at) VALUES (3, 1, 10, 100, 7, 1000, 0, "+now+", "+now+")")

	// 2) 幂等键用 NULL：无幂等键的多行流水必须能并存；带同一个键的两行必须撞。
	insLedger := func(id int64, idem string) string {
		base := "INSERT INTO biz_stock_ledger (id, tenant_id, doc_type, doc_id, goods_id, warehouse_id, batch_id, qty_milli, created_at, updated_at"
		if idem == "" {
			return base + ") VALUES (" + itoa(id) + ", 1, 'other_in', 1, 10, 100, 0, 100, " + now + ", " + now + ")"
		}
		return base + ", idem_key) VALUES (" + itoa(id) + ", 1, 'other_in', 1, 10, 100, 0, 100, " + now + ", " + now + ", '" + idem + "')"
	}
	mustExec(t, db, insLedger(11, ""))
	mustExec(t, db, insLedger(12, ""))
	mustExec(t, db, insLedger(13, "K-1"))
	mustFail(t, db, "重复的非空 idem_key 未被唯一索引拒绝", insLedger(14, "K-1"))

	// 3) 结账期间按租户唯一：重复期间必须撞，换租户必须放行。
	insPeriod := func(id int64, tenant int, period string) string {
		return "INSERT INTO biz_period (id, tenant_id, period, status, closed_by, created_at, updated_at) VALUES (" +
			itoa(id) + ", " + itoa(int64(tenant)) + ", '" + period + "', 'open', 0, " + now + ", " + now + ")"
	}
	mustExec(t, db, insPeriod(21, 1, "2026-10"))
	mustFail(t, db, "同租户重复期间未被唯一索引拒绝", insPeriod(22, 1, "2026-10"))
	mustExec(t, db, insPeriod(23, 2, "2026-10"))

	// 4) 流水允许负数量（红字冲销的前提）。
	mustExec(t, db, "INSERT INTO biz_stock_ledger (id, tenant_id, doc_type, doc_id, goods_id, warehouse_id, batch_id, qty_milli, created_at, updated_at) VALUES (31, 1, 'sales_out', 5, 10, 100, 0, -100, "+now+", "+now+")")

	var neg int64
	if err := db.QueryRow("SELECT COUNT(*) FROM biz_stock_ledger WHERE qty_milli < 0").Scan(&neg); err != nil {
		t.Fatalf("%s 统计负数量流水失败: %v", engine, err)
	}
	if neg != 1 {
		t.Fatalf("%s 负数量流水应有 1 行，实际 %d", engine, neg)
	}
}

func mustExec(t *testing.T, db *sql.DB, stmt string) {
	t.Helper()
	if _, err := db.Exec(stmt); err != nil {
		t.Fatalf("预期成功却失败: %v\n%s", err, stmt)
	}
}

func mustFail(t *testing.T, db *sql.DB, msg, stmt string) {
	t.Helper()
	if _, err := db.Exec(stmt); err == nil {
		t.Fatalf("负向控制失效：%s\n%s", msg, stmt)
	} else {
		t.Logf("已按预期拒绝: %v", err)
	}
}

func itoa(v int64) string { return fmt.Sprintf("%d", v) }

// TestMigrationPairing 是不依赖数据库、每次 go test 都会真跑的静态闸。
//
// 为什么要有它：上面两个真库测试在没有 DSN 时是「跳过」，而 `go test ./...` 把跳过报成 ok，
// 看起来绿、其实一枪没开。这个测试补上恒定生效的部分，并且专门拦我在这个项目里最容易犯的错：
// 手写迁移时只改了一个引擎那份、或者不小心把 DML 写进迁移、或者表名忘了加 biz_ 前缀。
func TestMigrationPairing(t *testing.T) {
	root := businessRoot(t)
	mysqlFiles := listSQL(t, filepath.Join(root, "mysql"))
	pgFiles := listSQL(t, filepath.Join(root, "postgres"))

	if len(mysqlFiles) == 0 {
		t.Fatalf("mysql 目录下一个迁移都没有：%s", filepath.Join(root, "mysql"))
	}
	// mariadb 出厂要求是「回退 mysql 目录」，前提是那个目录不存在。
	// 若哪天有人建了 migrations/business/mariadb，它就必须与 mysql 严格成对，否则等于悄悄少了一份。
	if _, err := os.Stat(filepath.Join(root, "mariadb")); err == nil {
		mariadb := listSQL(t, filepath.Join(root, "mariadb"))
		if len(mariadb) != len(mysqlFiles) {
			t.Fatalf("mariadb 目录存在但与 mysql 不成对：mysql %d 个，mariadb %d 个", len(mysqlFiles), len(mariadb))
		}
		for name := range mariadb {
			if _, ok := mysqlFiles[name]; !ok {
				t.Fatalf("mariadb 多出 %s，mysql 没有", name)
			}
		}
	}

	dmlRe := regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE)\b`)
	bizNameRe := regexp.MustCompile(`(?m)^CREATE TABLE ([a-z0-9_]+) \(`)

	for name, content := range mysqlFiles {
		pg, ok := pgFiles[name]
		if !ok {
			t.Fatalf("%s 只在 mysql 有，postgres 缺", name)
		}
		// 方言必须真的按引擎出，不能一份拷两遍：拷两遍等于只测了一个引擎。
		// 只约束「建表」类迁移：ALTER 加列（BIGINT DEFAULT 0 这类）本来两引擎语法一致，
		// 强行要求出现 DATETIME(3) 只会逼人往迁移里塞没用的字段。
		if strings.Contains(content, "CREATE TABLE") {
			if !strings.Contains(content, "DATETIME(3)") {
				t.Fatalf("%s 的 mysql 版本里没有 DATETIME(3)，看着不像按 mysql 方言出的", name)
			}
			if !strings.Contains(pg, "TIMESTAMP(3)") {
				t.Fatalf("%s 的 postgres 版本里没有 TIMESTAMP(3)，可能与 mysql 那份没分开", name)
			}
			if content == pg {
				t.Fatalf("%s 两份逐字节相同，等于零覆盖：方言差异没落到文件里", name)
			}
		} else {
			// 纯 ALTER 迁移：两边必须包含同样数量的语句，且都有同一列/索引名，避免只改了一边。
			if len(statements(content)) != len(statements(pg)) {
				t.Fatalf("%s 是 ALTER 类迁移，mysql %d 条语句、postgres %d 条，两边不成对",
					name, len(statements(content)), len(statements(pg)))
			}
		}
		// DML 规则只看真语句：注释里写「CAS（UPDATE ... WHERE seq=?）」是说明，不是语句。
		mysqlStmt := strings.Join(statements(content), "\n")
		pgStmt := strings.Join(statements(pg), "\n")
		if got := dmlRe.FindAllString(mysqlStmt, -1); len(got) > 0 {
			t.Fatalf("%s（mysql）语句里出现 DML：%v；迁移只增结构，初始数据走 Seeder", name, got)
		}
		if got := dmlRe.FindAllString(pgStmt, -1); len(got) > 0 {
			t.Fatalf("%s（postgres）语句里出现 DML：%v；迁移只增结构，初始数据走 Seeder", name, got)
		}
		var mysqlTables, pgTables []string
		for _, m := range bizNameRe.FindAllStringSubmatch(content, -1) {
			mysqlTables = append(mysqlTables, m[1])
		}
		for _, m := range bizNameRe.FindAllStringSubmatch(pg, -1) {
			pgTables = append(pgTables, m[1])
		}
		if strings.Join(mysqlTables, ",") != strings.Join(pgTables, ",") {
			t.Fatalf("%s 两边建的表不一致：mysql %v，postgres %v", name, mysqlTables, pgTables)
		}
		for _, tbl := range mysqlTables {
			if !strings.HasPrefix(tbl, "biz_") {
				t.Fatalf("%s 建了 %s：业务表必须带 biz_ 前缀，避免与框架 sys_/插件 plg_ 撞名", name, tbl)
			}
		}
	}
	for name := range pgFiles {
		if _, ok := mysqlFiles[name]; !ok {
			t.Fatalf("%s 只在 postgres 有，mysql 缺", name)
		}
	}
	t.Logf("业务迁移成对检查通过：%d 个文件，全部含方言差异、无 DML、表名带 biz_ 前缀", len(mysqlFiles))
}

func listSQL(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("读 %s 失败: %v", e.Name(), err)
		}
		out[e.Name()] = string(raw)
	}
	return out
}
