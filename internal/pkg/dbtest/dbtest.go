// Package dbtest 给业务包的真库测试用：起一个临时库、把 migrations/business 全部跑一遍、
// 测试结束自动清场。
//
// 为什么要有这个包：库存 CAS、并发取号、结账拦截、核销不超额这些断言，
// sqlmock 一条都证不了（它只正则匹配 SQL 文本，从不执行）。而每条断言都要先能连上一个真库，
// 让每个模块各自复制一遍建库/清场代码，迟早出现四份不一样的实现，所以收在这里一份。
//
// 用法（不给 DSN 就跳过；跳过不等于通过，测试里要把这件事说出来）：
//
//	NEXORDER_TEST_ENGINE=mysql    NEXORDER_MYSQL_DSN='root:123456@tcp(127.0.0.1:3306)/mysql' go test ./internal/pkg/bizdoc/
//	NEXORDER_TEST_ENGINE=postgres NEXORDER_PG_DSN='host=127.0.0.1 user=postgres password=123456 dbname=postgres port=5432 sslmode=disable' go test ./internal/pkg/bizdoc/
package dbtest

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"nextorder--git/pkg/idgen"
)

// 临时租户号段：测试数据一律落在这里，避免撞开发库里的真实租户。
const TenantID = 990001

// PoolSize 是测试连接的池大小。并发断言（不超卖、CAS 抢占、并发取号）要求多条连接真并发，
// 早先这里锁成 1 条连接，于是所有「并发」测试其实是串行的，摘掉守卫都不会变红。
const PoolSize = 16

var identRe = regexp.MustCompile(`^[a-z0-9_]+$`)

// seq 给同一进程内的每次 Open 一个唯一后缀。
// 只用 PID 命名会出事：一个测试二进制里第二个调用 Open 的用例会撞上
// 上一个用例还没删掉的同名库（Error 1007），报出来的完全是脚手架自己的错。
var seq atomic.Uint64

func scratchName() string {
	return fmt.Sprintf("nexorder_t_%d_%d", os.Getpid(), seq.Add(1))
}

// Engine 返回测试要跑的引擎，默认 mysql，可用 NEXORDER_TEST_ENGINE=postgres 切换。
func Engine() string {
	if e := strings.TrimSpace(os.Getenv("NEXORDER_TEST_ENGINE")); e != "" {
		return e
	}
	return "mysql"
}

// Open 建一个只属于本测试进程的临时库/模式，跑完 migrations/business/<engine>/ 全部 .sql，
// 返回一个**可以多连接并发**的 *gorm.DB，清场注册到 t.Cleanup。
//
// 关键点是「把临时库写进 DSN 后重连」，而不是连上原库再 USE / SET search_path：
// 后者只在单连接下成立（每条连接有自己的会话），一旦放开连接池，第二条连接就在默认库里建表。
func Open(t *testing.T) *gorm.DB {
	t.Helper()
	engine := Engine()
	env := dsnKey(engine)
	adminDSN := normalizeDSN(engine, strings.TrimSpace(os.Getenv(env)))
	if adminDSN == "" {
		t.Skipf("未设置 %s，本测试未在真库执行（跳过不等于通过）", env)
	}

	name := scratchName()
	if !identRe.MatchString(name) {
		t.Fatalf("临时库名不合法: %s", name)
	}

	// 应用启动时由 core 按 cfg.Database.NodeID 初始化发号器；测试路径不经过 core，
	// 不 Init 的话任何嵌了 TenantModel/PlatformModel 的 Create 都会撞 ErrNotInitialized。
	if err := idgen.Init(1); err != nil {
		t.Fatalf("初始化发号器失败: %v", err)
	}

	// 1) 管理连接：只用来建/删临时对象，单连接足够。
	admin := dial(t, engine, adminDSN)
	asql, err := admin.DB()
	if err != nil {
		t.Fatalf("取管理连接失败: %v", err)
	}
	asql.SetMaxOpenConns(1)

	switch engine {
	case "postgres":
		mustExec(t, admin, "CREATE SCHEMA "+name)
	default:
		mustExec(t, admin, "CREATE DATABASE "+name+" CHARACTER SET utf8mb4")
	}

	// 2) 正式连接：DSN 指向临时对象，池子放开，这样并发测试才是真并发。
	scoped := scopeDSN(engine, adminDSN, name)
	gdb := dial(t, engine, scoped)
	spool, err := gdb.DB()
	if err != nil {
		t.Fatalf("取业务连接失败: %v", err)
	}
	spool.SetMaxOpenConns(PoolSize)

	t.Cleanup(func() {
		_ = spool.Close()
		for _, stmt := range dropStmts(engine, name) {
			// 清理失败必须出声：临时库残留会让同一个二进制里的下一个用例
			// 撞 "database exists"，看起来像被测代码的错，实际是脚手架在漏水。
			if err := admin.Exec(stmt).Error; err != nil {
				t.Errorf("清理 %s 失败，临时对象残留（需手工删除 %s）: %v", stmt, name, err)
			}
		}
		_ = asql.Close()
	})

	for _, f := range migrationFiles(t, engine) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读迁移 %s 失败: %v", f, err)
		}
		for i, st := range statements(string(raw)) {
			if err := gdb.Exec(st).Error; err != nil {
				t.Fatalf("迁移 %s 第 %d 条语句失败: %v\n%s", filepath.Base(f), i+1, err, st)
			}
		}
	}
	return gdb
}

func dsnKey(engine string) string {
	if engine == "postgres" {
		return "NEXORDER_PG_DSN"
	}
	return "NEXORDER_MYSQL_DSN"
}

// normalizeDSN 补齐驱动必需的参数。MySQL 不开 parseTime 会把 DATETIME 当 []byte 返回，
// *time.Time 字段 Scan 失败——那是载体的问题，不该被当成被测代码的错。
func normalizeDSN(engine, dsn string) string {
	if dsn == "" {
		return ""
	}
	if engine == "postgres" || strings.Contains(dsn, "parseTime") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "parseTime=True&loc=UTC&charset=utf8mb4"
}

// scopeDSN 把临时对象写进 DSN：MySQL 换 dbname，PostgreSQL 加 search_path。
func scopeDSN(engine, dsn, name string) string {
	if engine == "postgres" {
		if u, err := url.Parse(dsn); err == nil && (u.Scheme == "postgres" || u.Scheme == "postgresql") {
			q := u.Query()
			q.Set("search_path", name)
			u.RawQuery = q.Encode()
			return u.String()
		}
		if strings.Contains(dsn, "search_path=") {
			return regexp.MustCompile(`search_path=\S+`).ReplaceAllString(dsn, "search_path="+name)
		}
		return dsn + " search_path=" + name
	}
	// MySQL: user:pass@tcp(host:port)/db?params 或 user:pass@unix(/path)/db?params。
	// 必须「先摘掉 ?params，再从最后一个 / 切」：用第一个 / 会把 unix(/tmp/mysql.sock)
	// 里的斜杠当成库名分隔符，拼出一个谁也连不上的 DSN。
	at := strings.LastIndex(dsn, "@")
	if at < 0 {
		return dsn // 形状不认识就原样交给驱动，让它报错而不是我猜一个
	}
	head, rest := dsn[:at+1], dsn[at+1:]
	params := ""
	if q := strings.Index(rest, "?"); q >= 0 {
		params = rest[q:]
		rest = rest[:q]
	}
	slash := strings.LastIndex(rest, "/")
	if slash < 0 {
		return head + rest + "/" + name + params
	}
	return head + rest[:slash+1] + name + params
}

func dropStmts(engine, name string) []string {
	if engine == "postgres" {
		return []string{"DROP SCHEMA IF EXISTS " + name + " CASCADE"}
	}
	return []string{"DROP DATABASE IF EXISTS " + name}
}

func dial(t *testing.T, engine, dsn string) *gorm.DB {
	t.Helper()
	dialector := mysql.Open(dsn)
	if engine == "postgres" {
		dialector = postgres.Open(dsn)
	}
	gdb, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("连接 %s 失败: %v", engine, err)
	}
	return gdb
}

func mustExec(t *testing.T, gdb *gorm.DB, stmt string) {
	t.Helper()
	if err := gdb.Exec(stmt).Error; err != nil {
		t.Fatalf("执行 %s 失败: %v", stmt, err)
	}
}

// RepoRoot 返回仓库根目录。
//
// 不能用「相对自身固定几层」来算：go test 的工作目录是**被测包**的目录，
// internal/dbcheck 与 internal/modules/* 都是两层深，只有本包自己是三层。
// 写死层数会让两层深的包报「没有迁移文件」，看起来像缺文件，实际是路径算错。
func RepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "migrations", "business")); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("从 %s 向上没找到同时含 go.mod 与 migrations/business 的目录", filepath.Base(dir))
		}
		dir = parent
	}
}

func migrationFiles(t *testing.T, engine string) []string {
	t.Helper()
	dir := filepath.Join(RepoRoot(t), "migrations", "business", engine)
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("%s 下没有迁移文件: %s", engine, dir)
	}
	sort.Strings(files)
	return files
}

// EnsureSysUser 在临时库里建一张最小 sys_user 并登记给定用户。
//
// 为什么需要：sys_user 是框架表，migrations/business 里没有它，而单据的归属人解析与
// 负责人姓名反查都要读它（purchase/sales/stock/finance 四个模块都 SELECT dept_id 或 nickname）。
// 缺这张表时，跨模块链路测试会在第一句业务写入上报「table doesn't exist」，
// 那测的是脚手架，不是被测代码。
//
// 这里只建业务 SQL 真正碰到的五列，不复制框架的完整表结构：框架多出来的列本测试不读，
// 少了这五列链路就跑不通。列名与类型以两个引擎都能接受为准。
func EnsureSysUser(t *testing.T, db *gorm.DB, ids ...int64) {
	t.Helper()
	ddl := `CREATE TABLE IF NOT EXISTS sys_user (
		id BIGINT NOT NULL,
		tenant_id BIGINT NOT NULL DEFAULT 0,
		dept_id BIGINT NOT NULL DEFAULT 0,
		nickname VARCHAR(64) NOT NULL DEFAULT '',
		deleted_at TIMESTAMP NULL,
		PRIMARY KEY (id))`
	if err := db.Exec(ddl).Error; err != nil {
		t.Fatalf("建 sys_user 脚手架表失败: %v", err)
	}
	for _, id := range ids {
		if err := db.Exec("DELETE FROM sys_user WHERE id = ?", id).Error; err != nil {
			t.Fatalf("清理 sys_user 旧行失败: %v", err)
		}
		err := db.Exec("INSERT INTO sys_user (id, tenant_id, dept_id, nickname) VALUES (?, ?, 0, ?)",
			id, TenantID, "测试用户").Error
		if err != nil {
			t.Fatalf("登记 sys_user 测试用户失败: %v", err)
		}
	}
}

// statements 去掉 "--" 注释行并按分号切句。本仓库的业务迁移只有 DDL，
// 没有存储过程，也没有字符串字面量里的分号，所以这样切是安全的。
func statements(sql string) []string {
	var kept []string
	for _, line := range strings.Split(sql, "\n") {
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
