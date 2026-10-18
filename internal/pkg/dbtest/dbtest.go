// Package dbtest 给业务包的真库测试用：起一个临时库、把 migrations/business 全部跑一遍、
// 测试结束自动清场。
//
// 为什么要有这个包：库存 CAS、并发取号、结账拦截、核销不超额这些断言，
// sqlmock 一条都证不了（它只正则匹配 SQL 文本，从不执行）。而每条断言都要先能连上一个真库，
// 让每个模块各自复制一遍建库/清场代码，迟早出现四份不一样的实现，所以收在这里一份。
//
// 用法（不给 DSN 就跳过；跳过不等于通过，测试里会把这件事打出来）：
//
//	NEXORDER_TEST_ENGINE=mysql NEXORDER_MYSQL_DSN='root:123456@tcp(127.0.0.1:3306)/mysql' \
//	  go test ./internal/pkg/bizdoc/ -run Concurrent -v
package dbtest

import (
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
	"gorm.io/gorm/logger"

	"nextorder--git/pkg/idgen"
)

// 临时租户号段：测试数据一律落在这里，避免撞开发库里的真实租户。
// 需要造租户上下文时用它，而不是 1。
const TenantID = 990001

var identRe = regexp.MustCompile(`^[a-z0-9_]+$`)

// Engine 返回测试要跑的引擎，默认 mysql，可用 NEXORDER_TEST_ENGINE=postgres 切换。
func Engine() string {
	if e := strings.TrimSpace(os.Getenv("NEXORDER_TEST_ENGINE")); e != "" {
		return e
	}
	return "mysql"
}

// Open 连接服务器级 DSN，建一个只属于本测试的临时库，执行 migrations/business/<engine>/ 下
// 全部 .sql（按文件名顺序，即迁移编号顺序），并把清场注册到 t.Cleanup。
// 没有配置 DSN 时跳过测试。
func Open(t *testing.T) *gorm.DB {
	t.Helper()
	engine := Engine()
	env := "NEXORDER_MYSQL_DSN"
	if engine == "postgres" {
		env = "NEXORDER_PG_DSN"
	}
	dsn := strings.TrimSpace(os.Getenv(env))
	if dsn == "" {
		t.Skipf("未设置 %s，本测试未在真库执行（跳过不等于通过）", env)
	}
	// MySQL 驱动不开 parseTime 时把 DATETIME 当 []byte 返回，*time.Time 字段会 Scan 失败。
	// 应用自己的 DSN 是 core/database 拼的、默认带 parseTime；这里补齐，别让测试
	// 因为载体缺参数而报出一个实现里不存在的错。
	if engine == "mysql" && !strings.Contains(dsn, "parseTime") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "parseTime=True&loc=UTC&charset=utf8mb4"
	}

	name := fmt.Sprintf("nexorder_test_%d", os.Getpid())
	if !identRe.MatchString(name) {
		t.Fatalf("临时库名不合法: %s", name)
	}

	// 应用启动时由 core 按 cfg.Database.NodeID 初始化发号器；测试路径不经过 core，
	// 不 Init 的话任何嵌了 TenantModel/PlatformModel 的 Create 都会撞 ErrNotInitialized。
	if err := idgen.Init(1); err != nil {
		t.Fatalf("初始化发号器失败: %v", err)
	}

	dialector := mysql.Open(dsn)
	if engine == "postgres" {
		dialector = postgres.Open(dsn)
	}
	gdb, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("连接 %s 失败: %v", engine, err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("取 *sql.DB 失败: %v", err)
	}
	// 建库/建模式后要 USE 或 SET search_path，必须单连接，否则下一条语句可能被别的连接执行。
	sqlDB.SetMaxOpenConns(1)

	switch engine {
	case "postgres":
		mustExec(t, gdb, "CREATE SCHEMA "+name)
		mustExec(t, gdb, "SET search_path TO "+name)
		t.Cleanup(func() { _ = gdb.Exec("DROP SCHEMA IF EXISTS " + name + " CASCADE").Error })
	default:
		mustExec(t, gdb, "CREATE DATABASE "+name+" CHARACTER SET utf8mb4")
		mustExec(t, gdb, "USE "+name)
		t.Cleanup(func() { _ = gdb.Exec("DROP DATABASE IF EXISTS " + name).Error })
	}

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
// 写死层数会让所有两层深的包报「没有迁移文件」，看起来像缺文件，实际是路径算错。
// 这里改成向上找到 go.mod 为止，任何深度的包都算得对。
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
