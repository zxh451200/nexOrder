package dbtest

import (
	"strconv"
	"sync"
	"testing"
)

// TestPoolReallyIsConcurrent 是给上面那套脚手架自己用的元闸。
//
// 为什么需要它：曾经的 Open 把连接池锁成 1 条连接（为了让 USE 临时库不丢会话），
// 结果是所有「N 个 goroutine 抢同一行」的断言其实都在一条连接上排队——摘掉并发守卫也不会变红，
// 而每一层的测试都照样绿。谁把 MaxOpenConns 调回 1，谁就会安静地把整个仓库的并发测试作废。
//
// 这道测试只问一件事：从两个 goroutine 里拿到的后端连接，是不是真的两条。
func TestPoolReallyIsConcurrent(t *testing.T) {
	db := Open(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("取 *sql.DB 失败: %v", err)
	}
	engine := Engine()

	const n = 6
	var mu sync.Mutex
	conns := map[string]bool{}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var id string
			// MySQL 有 connection_id()；PostgreSQL 用 pg_backend_pid()。
			// 两者都是「这条连接自己是谁」，跨连接必然不同。
			q := "SELECT CONNECTION_ID()"
			if engine == "postgres" {
				q = "SELECT pg_backend_pid()"
			}
			if err := sqlDB.QueryRow(q).Scan(&id); err != nil {
				t.Errorf("%s 取连接标识失败: %v", engine, err)
				return
			}
			mu.Lock()
			conns[id] = true
			mu.Unlock()
		}()
	}
	wg.Wait()

	if len(conns) < 2 {
		t.Fatalf("%s 只见到 %d 条后端连接（%v）——连接池被压回串行，本仓库所有并发断言都是假绿", engine, len(conns), conns)
	}
	if got := sqlDB.Stats().MaxOpenConnections; got < 2 {
		t.Fatalf("%s MaxOpenConnections=%d，池子被限成串行", engine, got)
	}
	t.Logf("%s 并发可用：%d 个 goroutine 落到 %d 条不同连接上", engine, n, len(conns))
}

// TestTwoOpensDoNotCollide 是给脚手架自己用的第二道元闸。
//
// 曾经临时库按 PID 命名，同一个二进制里第二个调用 Open 的用例就撞上
// "Can't create database ... database exists"（Error 1007），而且清理只 Logf 不报错，
// 于是失败被记成被测代码的错、扩散到整包。这里连开两次并把各自的数据隔离断言出来，
// 让"命名撞车"和"清理漏水"两种退化都会当场变红。
func TestTwoOpensDoNotCollide(t *testing.T) {
	first := Open(t)
	if err := first.Exec("INSERT INTO biz_period (id, tenant_id, period, status, closed_by, created_at, updated_at) VALUES (9001, " + itoa(TenantID) + ", '2030-01', 'open', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error; err != nil {
		t.Fatalf("第一次 Open 后写入失败: %v", err)
	}
	second := Open(t) // 撞名就会在这里直接失败
	var n int64
	if err := second.Table("biz_period").Where("period = ?", "2030-01").Count(&n).Error; err != nil {
		t.Fatalf("第二次 Open 后查询失败: %v", err)
	}
	if n != 0 {
		t.Errorf("第二次 Open 看到了第一次的数据（%d 行）——两个临时库没隔离，测试之间会互相污染", n)
	}
	if err := second.Exec("INSERT INTO biz_period (id, tenant_id, period, status, closed_by, created_at, updated_at) VALUES (9002, " + itoa(TenantID) + ", '2030-01', 'closed', 7, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error; err != nil {
		t.Fatalf("第二次 Open 写入失败: %v", err)
	}
	if err := first.Table("biz_period").Where("status = ?", "closed").Count(&n).Error; err != nil {
		t.Fatalf("回查第一个库失败: %v", err)
	}
	if n != 0 {
		t.Errorf("第一个库看到第二个库写入的行（%d）——它们其实是同一个库", n)
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// 表现成被测代码的错，而实际是载体的错。这类「报错报错了地方」最耗时间。
func TestScopeDSNKeepsParams(t *testing.T) {
	cases := []struct{ in, name, want string }{
		{"root:pw@tcp(127.0.0.1:3306)/mysql?parseTime=True", "tmpdb", "root:pw@tcp(127.0.0.1:3306)/tmpdb?parseTime=True"},
		{"root:pw@tcp(127.0.0.1:3306)/", "tmpdb", "root:pw@tcp(127.0.0.1:3306)/tmpdb"},
		{"root:pw@unix(/tmp/mysql.sock)/mydb?charset=utf8mb4", "tmpdb", "root:pw@unix(/tmp/mysql.sock)/tmpdb?charset=utf8mb4"},
	}
	for _, c := range cases {
		got := scopeDSN("mysql", c.in, c.name)
		if got != c.want {
			t.Errorf("scopeDSN(%q) = %q，期望 %q", c.in, got, c.want)
		}
		if c.want != "" && c.in != "" && got == c.in && c.in != c.want {
			t.Errorf("scopeDSN 没改动 %q", c.in)
		}
	}

	// PostgreSQL：键值形式加 search_path，URL 形式同样要加上。
	if got := scopeDSN("postgres", "host=127.0.0.1 user=pg dbname=postgres port=5432", "tmpsch"); got != "host=127.0.0.1 user=pg dbname=postgres port=5432 search_path=tmpsch" {
		t.Errorf("PG 键值 DSN 改写不对: %q", got)
	}
	if got := scopeDSN("postgres", "postgres://pg@127.0.0.1:5432/postgres", "tmpsch"); got != "postgres://pg@127.0.0.1:5432/postgres?search_path=tmpsch" {
		t.Errorf("PG URL DSN 改写不对: %q", got)
	}
}
