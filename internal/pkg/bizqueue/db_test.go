package bizqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"nextorder--git/core/job"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
)

// cellString 把 gorm 扫进 map 的原始列值归一成可比对的字符串
// （MySQL 驱动对字符串列返回 []byte，对整型返回 int64/uint64，PG 又不一样）。
func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	case string:
		return x
	default:
		return fmt.Sprintf("%v", x)
	}
}

// 这一组测 db 档：它跑在真库上（框架的 core/job 是数据库队列，mock 证不了抢占与状态迁移）。
// 没给 DSN 时 dbtest.Open 会跳过——跳过不等于通过。

// startJobManager 建一个**不 Start** 的任务管理器：
// Submit 能用、RunOnce 由测试手动驱动，这样「入队」和「执行」能分开断言，也不会和后台轮询抢任务。
func startJobManager(t *testing.T, gdb *gorm.DB, maxPerUser int) *job.Manager {
	t.Helper()
	if err := gdb.AutoMigrate(&job.Job{}); err != nil {
		t.Fatalf("建 sys_job 临时表失败: %v", err)
	}
	m := job.New(job.Options{
		Store:      job.NewGormStore(gdb),
		Node:       "bizqueue-test",
		Log:        zap.NewNop(),
		Workers:    1,
		MaxPerUser: maxPerUser,
		PollEvery:  time.Hour, // 不 Start，纯保险
	})
	job.SetDefault(m)
	t.Cleanup(func() {
		job.SetDefault(nil)
		m.Stop()
	})
	return m
}

// jobRow 读一条 sys_job，只用于断言。
func jobRow(t *testing.T, gdb *gorm.DB, typ string) map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := gdb.Table("sys_job").Where("type = ?", typ).Order("id asc").Find(&rows).Error; err != nil {
		t.Fatalf("读 sys_job 失败: %v", err)
	}
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func countJobRows(t *testing.T, gdb *gorm.DB, typ string) int64 {
	t.Helper()
	var n int64
	if err := gdb.Table("sys_job").Where("type = ?", typ).Count(&n).Error; err != nil {
		t.Fatalf("数 sys_job 失败: %v", err)
	}
	return n
}

// db 档的正常路径：进 sys_job（外部凭据是行号），ProcessOnce 才执行，租户由 core/job 还原。
func TestDBDriverSubmitsToSysJobAndProcessesOnce(t *testing.T) {
	resetAfter(t)
	gdb := dbtest.Open(t)
	startJobManager(t, gdb, 10)

	const typ = "db.printdoc.submit"
	calls := &atomic.Int64{}
	seenTenant := &atomic.Int64{}
	seenPayload := &atomic.Value{}
	RegisterHandler(typ, func(ctx context.Context, raw json.RawMessage) error {
		calls.Add(1)
		if id, ok := tenant.From(ctx); ok {
			seenTenant.Store(int64(id))
		}
		seenPayload.Store(string(raw))
		return nil
	})
	t.Cleanup(func() { unregisterHandler(typ) })

	d, err := Setup(Config{Driver: string(DriverDB)}, zap.NewNop())
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if d != DriverDB {
		t.Fatalf("档位应为 db，得到 %q", d)
	}

	ctx := testCtx(int64(dbtest.TenantID))
	if err := Dispatch(ctx, typ, map[string]any{"docId": "D-9", "copies": 3}, Options{Queue: QueueCritical}); err != nil {
		t.Fatalf("db 档派发失败: %v", err)
	}
	if calls.Load() != 0 {
		t.Errorf("db 档派发只该入队，不该就地执行（实际执行 %d 次）", calls.Load())
	}
	row := jobRow(t, gdb, typ)
	if row == nil {
		t.Fatal("sys_job 里没有这一条：入队没真的发生")
	}
	if got := cellString(row["status"]); got != job.StatusQueued {
		t.Errorf("新任务状态应为 queued，得到 %v", got)
	}
	if got := cellString(row["tenant_id"]); got != cellString(int64(dbtest.TenantID)) {
		t.Errorf("tenant_id 应为 %d，得到 %s", dbtest.TenantID, got)
	}
	if params := cellString(row["params"]); !strings.Contains(params, "D-9") {
		t.Errorf("params 没带上载荷: %s", params)
	}
	t.Logf("入队凭据 sys_job id=%s status=%s", cellString(row["id"]), cellString(row["status"]))
	if s := CurrentStatus().Stats; s.Enqueued != 1 || s.Fallbacks != 0 {
		t.Errorf("计数应为 enqueued=1 fallbacks=0，实际 %+v", s)
	}
	// 桥接处理器确实交给了 core/job：没有这一步，Submit 第一步就被 ErrUnknownType 挡掉。
	if !slices.Contains(job.Types(), typ) {
		t.Errorf("db 档入队前应已把 %q 桥接进 core/job 的注册表，实际注册表是 %v", typ, job.Types())
	}

	if !ProcessOnce(ctx) {
		t.Fatal("ProcessOnce 没能抢占这条任务")
	}
	if calls.Load() != 1 {
		t.Fatalf("RunOnce 后处理器应执行 1 次，实际 %d", calls.Load())
	}
	if seenTenant.Load() != int64(dbtest.TenantID) {
		t.Errorf("db 档执行时租户没还原：期望 %d 得到 %d", dbtest.TenantID, seenTenant.Load())
	}
	if p, _ := seenPayload.Load().(string); !strings.Contains(p, "D-9") {
		t.Errorf("执行时载荷不对: %s", p)
	}
	if got := cellString(jobRow(t, gdb, typ)["status"]); got != job.StatusSuccess {
		t.Errorf("执行完应为 success，得到 %v", got)
	}
}

// 上下文没有租户时 sys_job 无法归属：不报错、不丢任务，就地同步执行。
func TestDBDriverWithoutTenantRunsSynchronously(t *testing.T) {
	resetAfter(t)
	gdb := dbtest.Open(t)
	startJobManager(t, gdb, 10)

	const typ = "db.printdoc.notenant"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: string(DriverDB)}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := Dispatch(context.Background(), typ, map[string]any{"a": 1}, Options{}); err != nil {
		t.Fatalf("没有租户时不该把错误扔回业务链路: %v", err)
	}
	if h.calls.Load() != 1 {
		t.Errorf("任务必须就地执行一次，实际 %d", h.calls.Load())
	}
	if n := countJobRows(t, gdb, typ); n != 0 {
		t.Errorf("没有租户不该往 sys_job 写行，实际 %d 条", n)
	}
	if s := CurrentStatus().Stats; s.Fallbacks != 1 || s.Enqueued != 0 {
		t.Errorf("降级要计入状态（fallbacks=1 enqueued=0），实际 %+v", s)
	}
}

// 每用户在途上限（job.max_per_user）是给「一个人狂点导出」设的闸门，
// 不该把别的业务副作用一起堵死：超限的那次改为同步执行。
func TestDBDriverPerUserLimitFallsBackToSync(t *testing.T) {
	resetAfter(t)
	gdb := dbtest.Open(t)
	startJobManager(t, gdb, 1) // 一人只能有一条在途

	const typ = "db.report.limited"
	calls := &atomic.Int64{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error { calls.Add(1); return nil })
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: string(DriverDB)}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	// 异步上下文里没有登录态时 actorID 记 0，两条派发同属这个 0 号属主，
	// 第二条就会被 MaxPerUser=1 挡下。（真应用里这里是登录用户，逻辑一样。）
	ctx := testCtx(int64(dbtest.TenantID))
	if err := Dispatch(ctx, typ, map[string]any{"n": 1}, Options{}); err != nil {
		t.Fatalf("第一条派发失败: %v", err)
	}
	if err := Dispatch(ctx, typ, map[string]any{"n": 2}, Options{}); err != nil {
		t.Fatalf("第二条被上限挡住时也不该报错: %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("第二条应就地同步执行一次，实际累计 %d", calls.Load())
	}
	if n := countJobRows(t, gdb, typ); n != 1 {
		t.Errorf("第一条应留在 sys_job 里排队，实际 %d 条", n)
	}
	if s := CurrentStatus().Stats; s.Enqueued != 1 || s.Fallbacks != 1 {
		t.Errorf("计数应为 enqueued=1 fallbacks=1，实际 %+v", s)
	}
}

// 业务模块自己 job.Register 过的类型，db 档必须尊重它原来的处理器，不能劫持。
func TestDBDriverKeepsExistingJobHandler(t *testing.T) {
	resetAfter(t)
	gdb := dbtest.Open(t)
	startJobManager(t, gdb, 10)

	const typ = "db.export.keep"
	jobCalls := &atomic.Int64{}
	bizCalls := &atomic.Int64{}
	job.Register(typ, func(context.Context, *job.Job, job.Report) (job.ResultFile, error) {
		jobCalls.Add(1)
		return job.ResultFile{}, nil
	})
	RegisterHandler(typ, func(context.Context, json.RawMessage) error {
		bizCalls.Add(1)
		return nil
	})
	t.Cleanup(func() {
		unregisterHandler(typ)
		job.Register(typ, func(context.Context, *job.Job, job.Report) (job.ResultFile, error) {
			return job.ResultFile{}, nil
		}) // 覆盖成空壳，别把类型留给后面的测试真跑到
	})

	if _, err := Setup(Config{Driver: string(DriverDB)}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := Dispatch(testCtx(int64(dbtest.TenantID)), typ, map[string]any{"a": 1}, Options{}); err != nil {
		t.Fatalf("派发失败: %v", err)
	}
	if !ProcessOnce(context.Background()) {
		t.Fatal("ProcessOnce 没抢到任务")
	}
	if jobCalls.Load() != 1 {
		t.Errorf("已存在 core/job 处理器时必须用它，实际它跑了 %d 次", jobCalls.Load())
	}
	if bizCalls.Load() != 0 {
		t.Errorf("bizqueue 的处理器不该抢走 core/job 已有类型，实际跑了 %d 次", bizCalls.Load())
	}
}

// 载荷键名踩了 core/job 的敏感词表：db 档受理不了，但任务不能丢，也不能把错误扔回链路。
func TestDBDriverSensitiveParamsFallBackToSync(t *testing.T) {
	resetAfter(t)
	gdb := dbtest.Open(t)
	startJobManager(t, gdb, 10)

	const typ = "db.printdoc.sensitive"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: string(DriverDB)}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	ctx := testCtx(int64(dbtest.TenantID))
	if err := Dispatch(ctx, typ, map[string]any{"accessToken": "abc"}, Options{}); err != nil {
		t.Fatalf("敏感词载荷在 db 档不该把错误扔回业务链路: %v", err)
	}
	if h.calls.Load() != 1 {
		t.Errorf("受理不了就得就地执行，实际 %d 次", h.calls.Load())
	}
	if n := countJobRows(t, gdb, typ); n != 0 {
		t.Errorf("被拒的载荷不该落库，实际 %d 条", n)
	}
}

// db 档失败的任务停在 sys_job 等人工重试（这一档没有自动重试，MaxRetry 不起作用）。
func TestDBDriverFailureStopsForManualRetry(t *testing.T) {
	resetAfter(t)
	gdb := dbtest.Open(t)
	startJobManager(t, gdb, 10)

	const typ = "db.printdoc.failed"
	calls := &atomic.Int64{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error {
		calls.Add(1)
		return errors.New("上游没就绪")
	})
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: string(DriverDB)}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	ctx := testCtx(int64(dbtest.TenantID))
	if err := Dispatch(ctx, typ, nil, Options{MaxRetry: 5}); err != nil {
		t.Fatalf("派发失败: %v", err)
	}
	if !ProcessOnce(ctx) {
		t.Fatal("ProcessOnce 没抢到任务")
	}
	if calls.Load() != 1 {
		t.Errorf("db 档没有自动重试，第一次失败后就该停下，实际执行 %d 次", calls.Load())
	}
	ProcessOnce(ctx)
	if calls.Load() != 1 {
		t.Errorf("failed 的任务不会被自动重新抢占，实际执行 %d 次", calls.Load())
	}
	if got := cellString(jobRow(t, gdb, typ)["status"]); got != job.StatusFailed {
		t.Errorf("失败任务应停在 failed，得到 %v", got)
	}
	if s := CurrentStatus().Stats; s.Failed != 1 {
		t.Errorf("失败计数应为 1，实际 %+v", s)
	}
}
