package bizqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// 这一组测试要真 Redis。默认打 127.0.0.1:6380（本机实测可用的 Redis 5.0.9），
// 换地址用 NEXORDER_ASYNQ_ADDR。
//
// 为什么不用 6379：本机 6379 上是 Redis 3.0.504 的 Windows 移植版，PING 与 Inspector.Queues()
// 都正常，但 asynq 的 Lua 脚本一律失败——用它跑测试会得到「连上了」的假绿。
// 6379 的情况由 TestUnusableRedisIsNotPickedDespitePing 专门守着。

const asynqTestDB = 13 // 测试专用 DB 序号，别和开发缓存（DB 0）或默认队列库（DB 5）混

// asynqTestAddr 给出测试用的 Redis 地址。
func asynqTestAddr() string {
	if v := strings.TrimSpace(os.Getenv("NEXORDER_ASYNQ_ADDR")); v != "" {
		return v
	}
	return "127.0.0.1:6380"
}

// usableRedis 探测测试用的 Redis；连不上或版本太老就跳过（跳过不等于通过，日志里会说清楚）。
func usableRedis(t *testing.T) asynq.RedisClientOpt {
	t.Helper()
	opt := asynq.RedisClientOpt{Addr: asynqTestAddr(), DB: asynqTestDB}
	cli := redis.NewClient(&redis.Options{Addr: opt.Addr, DB: opt.DB})
	defer func() { _ = cli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		t.Skipf("%s 上没有可用的 Redis（%v）：本测试没有执行，跳过不等于通过", opt.Addr, err)
	}
	res := cli.Info(ctx, "server")
	if res.Err() != nil {
		t.Skipf("%s 拿不到 INFO，无法确认版本：跳过 asynq 测试", opt.Addr)
	}
	ver := infoField(res.String(), "redis_version")
	if major, err := strconv.Atoi(strings.SplitN(ver, ".", 2)[0]); err != nil || major < minRedisMajor {
		t.Skipf("%s 是 Redis %s，asynq 用不了：跳过（这条环境事实由 6379 那条测试守着）", opt.Addr, ver)
	}
	return opt
}

// startAsynqEnv 把档位钉到 asynq 并指向测试 Redis，返回观察到的日志与 Inspector。
// 起停都登记到 t.Cleanup，测试之间不会互相留任务。
func startAsynqEnv(t *testing.T) (*asynq.Inspector, *observer.ObservedLogs) {
	t.Helper()
	opt := usableRedis(t)
	purgeAsynqQueues(t, opt)
	core, logs := observer.New(zapcore.DebugLevel)

	t.Setenv(EnvDriver, string(DriverAsynq))
	t.Setenv(EnvAddr, opt.Addr)
	t.Setenv(EnvDB, strconv.Itoa(opt.DB))
	t.Setenv(EnvPassword, "")

	d, err := Setup(Config{}, zap.New(core))
	if err != nil {
		t.Fatalf("Setup 不该因为 Redis 报错: %v", err)
	}
	if d != DriverAsynq {
		t.Fatalf("%s 上没有真入队成功的 Redis，档位=%q，原因=%s", opt.Addr, d, Reason())
	}
	t.Cleanup(func() {
		_ = Shutdown()
		purgeAsynqQueues(t, opt)
	})
	return asynq.NewInspector(opt), logs
}

// purgeAsynqQueues 清空三个业务队列与探测队列，让每个测试从干净状态开始。
func purgeAsynqQueues(t *testing.T, opt asynq.RedisClientOpt) {
	t.Helper()
	insp := asynq.NewInspector(opt)
	defer func() { _ = insp.Close() }()
	for _, q := range []string{QueueCritical, QueueNormal, QueueLow, QueueProbe} {
		if err := insp.DeleteQueue(q, true); err != nil && !errors.Is(err, asynq.ErrQueueNotFound) {
			t.Logf("清理队列 %s 失败（不影响断言，留个心）: %v", q, err)
		}
	}
}

// wait 轮询到条件成立为止，超时就把当前状态说出来。
func wait(t *testing.T, within time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待超时（%s）：%s", within, what)
}

// enqueuedTaskIDs 从日志里取「确实入队成功」的外部凭据：EnqueueContext 返回的 Redis 任务号。
// 只要档位说是 asynq，就必须拿得出这个号——拿不出来就是假绿。
func enqueuedTaskIDs(logs *observer.ObservedLogs) []string {
	var out []string
	for _, e := range logs.FilterMessage("bizqueue: 任务已入队").All() {
		if id, ok := e.ContextMap()["taskId"].(string); ok && id != "" {
			out = append(out, id)
		}
	}
	return out
}

// ---- 测试 ----

// b) 真入队 + worker 真收到并执行 + 租户还原。
func TestAsynqDispatchEnqueuesAndWorkerProcesses(t *testing.T) {
	insp, logs := startAsynqEnv(t)
	const typ = "asynq.print.done"
	type got struct {
		payload string
		tenant  int64
	}
	ch := make(chan got, 8)
	RegisterHandler(typ, func(ctx context.Context, raw json.RawMessage) error {
		id, _ := tenant.From(ctx)
		ch <- got{payload: string(raw), tenant: int64(id)}
		return nil
	})
	t.Cleanup(func() { unregisterHandler(typ) })

	if err := StartWorker(0); err != nil {
		t.Fatalf("StartWorker: %v", err)
	}

	start := time.Now()
	tid := int64(990001)
	if err := Dispatch(testCtx(tid), typ, map[string]any{"docId": "D-1", "copies": 2},
		Options{Queue: QueueCritical}); err != nil {
		t.Fatalf("Dispatch 失败: %v", err)
	}

	select {
	case g := <-ch:
		t.Logf("worker 收到: payload=%s tenant=%d（耗时 %v）", g.payload, g.tenant, time.Since(start))
		if !strings.Contains(g.payload, "D-1") {
			t.Errorf("载荷没原样带到处理器: %s", g.payload)
		}
		if g.tenant != tid {
			t.Errorf("asynq 档的租户还原失败，期望 %d 得到 %d", tid, g.tenant)
		}
	case <-time.After(15 * time.Second):
		t.Fatalf("worker 15s 内没有收到任务（档位=%s 原因=%s）", DriverNow(), Reason())
	}

	// 入队成功的外部凭据：EnqueueContext 返回的 Redis 任务号（不是 Inspector 的列表）。
	ids := enqueuedTaskIDs(logs)
	if len(ids) != 1 || ids[0] == "" {
		t.Fatalf("日志里没有 Redis 返回的任务号，无法证明真的入队成功；观测到的日志：%+v", logs.All())
	}
	t.Logf("入队凭据 asynq taskId=%s", ids[0])
	if s := CurrentStatus().Stats; s.Enqueued != 1 || s.Executed != 1 || s.Fallbacks != 0 {
		t.Errorf("计数不对: %+v", s)
	}
	// Redis 侧的独立记账：这条队列确实处理过任务。
	info, err := insp.GetQueueInfo(QueueCritical)
	if err != nil {
		t.Fatalf("GetQueueInfo: %v", err)
	}
	if info.ProcessedTotal < 1 {
		t.Errorf("Redis 记账显示 %s 处理了 %d 条，应该 >=1", QueueCritical, info.ProcessedTotal)
	}
	t.Logf("Redis 队列 %s: ProcessedTotal=%d FailedTotal=%d size=%d", QueueCritical, info.ProcessedTotal, info.FailedTotal, info.Size)
}

// b) Delay 生效：先进 scheduled，到点才被执行。
func TestAsynqDelaySchedulesThenRuns(t *testing.T) {
	insp, _ := startAsynqEnv(t)
	const typ = "asynq.report.delayed"
	calls := &atomic.Int64{}
	at := &atomic.Value{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error {
		calls.Add(1)
		at.Store(time.Now())
		return nil
	})
	t.Cleanup(func() { unregisterHandler(typ) })

	const delay = 2 * time.Second
	if err := Dispatch(testCtx(1), typ, map[string]any{"period": "2026-10"}, Options{Delay: delay, Queue: QueueNormal}); err != nil {
		t.Fatalf("延时派发失败: %v", err)
	}
	// worker 还没起，任务只能停在 scheduled：这一条断言就是 ProcessIn 真被 Redis 接受的证据。
	scheduled, err := insp.ListScheduledTasks(QueueNormal, asynq.PageSize(10))
	if err != nil {
		t.Fatalf("ListScheduledTasks: %v", err)
	}
	if len(scheduled) != 1 {
		t.Fatalf("scheduled 队列里应该有 1 条延时任务，实际 %d 条", len(scheduled))
	}
	until := time.Until(scheduled[0].NextProcessAt)
	if until < delay-2*time.Second || until > delay+2*time.Second {
		t.Errorf("NextProcessAt 距现在 %v，期望约 %v（说明 Delay 没换算对）", until, delay)
	}
	if calls.Load() != 0 {
		t.Errorf("任务还没到点就执行了 %d 次", calls.Load())
	}

	if err := StartWorker(0); err != nil {
		t.Fatalf("StartWorker: %v", err)
	}
	wait(t, 20*time.Second, fmt.Sprintf("延时任务到点后没执行（calls=%d）", calls.Load()), func() bool {
		return calls.Load() == 1
	})
	executedAt, _ := at.Load().(time.Time)
	if sp := executedAt.Sub(scheduled[0].NextProcessAt); sp < -3*time.Second || sp > 5*time.Second {
		t.Errorf("执行时刻 %v 与计划时刻 %v 差 %v，延时没生效", executedAt, scheduled[0].NextProcessAt, sp)
	}
	t.Logf("延时任务按计划执行：NextProcessAt=%v executedAt=%v", scheduled[0].NextProcessAt.Format(time.TimeOnly), executedAt.Format(time.TimeOnly))
}

// c) 队列名路由与 worker 权重配置：Inspector 直接读出来核对。
func TestAsynqQueueRoutingAndServerWeights(t *testing.T) {
	insp, _ := startAsynqEnv(t)
	const typ = "asynq.routing.mixed"
	calls := &atomic.Int64{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error { calls.Add(1); return nil })
	t.Cleanup(func() { unregisterHandler(typ) })

	// 先不起 worker：这样能看到任务分别落在哪个队列里（起了就被吃掉了）。
	for q, name := range map[string]string{QueueCritical: "critical", QueueNormal: "", QueueLow: "low"} {
		if err := Dispatch(testCtx(1), typ, map[string]any{"q": name}, Options{Queue: name}); err != nil {
			t.Fatalf("派发到 %s 失败: %v", q, err)
		}
	}
	for _, q := range []string{QueueCritical, QueueNormal, QueueLow} {
		info, err := insp.GetQueueInfo(q)
		if err != nil {
			t.Fatalf("GetQueueInfo(%s): %v", q, err)
		}
		if info.Pending != 1 {
			t.Errorf("%s 应该有 1 条待处理任务，实际 pending=%d（说明 Queue 选项没起作用）", q, info.Pending)
		}
	}

	if err := StartWorker(0); err != nil {
		t.Fatalf("StartWorker: %v", err)
	}
	// worker 的注册信息是写进 Redis 的，Inspector.Servers() 读出来的就是它实际用的配置。
	var found *asynq.ServerInfo
	wait(t, 15*time.Second, "Inspector.Servers() 里没看到本进程的 worker", func() bool {
		servers, err := insp.Servers()
		if err != nil {
			t.Fatalf("Servers(): %v", err)
		}
		for _, s := range servers {
			if s.PID == os.Getpid() {
				found = s
				return true
			}
		}
		return false
	})
	if found.Concurrency != TotalConcurrency {
		t.Errorf("worker 并发应为 %d，实际 %d", TotalConcurrency, found.Concurrency)
	}
	want := QueueWeights()
	if len(found.Queues) != len(want) {
		t.Errorf("队列数应为 %d，实际 %v", len(want), found.Queues)
	}
	for q, w := range want {
		if found.Queues[q] != w {
			t.Errorf("队列 %s 权重应为 %d，实际 %d（读自 Redis：%v）", q, w, found.Queues[q], found.Queues)
		}
	}
	t.Logf("worker 实配: concurrency=%d queues=%v host=%s", found.Concurrency, found.Queues, found.Host)

	// 三个队列都真的被这个 worker 消费掉。
	wait(t, 20*time.Second, fmt.Sprintf("三个队列的任务没被吃完（calls=%d）", calls.Load()), func() bool {
		return calls.Load() == 3
	})
	for _, q := range []string{QueueCritical, QueueNormal, QueueLow} {
		info, err := insp.GetQueueInfo(q)
		if err != nil {
			t.Fatalf("GetQueueInfo(%s): %v", q, err)
		}
		if info.ProcessedTotal < 1 || info.Pending != 0 {
			t.Errorf("%s 消费情况不对: pending=%d ProcessedTotal=%d", q, info.Pending, info.ProcessedTotal)
		}
	}
}

// b) 重试：MaxRetry(2) 就是「首跑 + 2 次重试」共 3 次，之后归档。断言的是次数，不是「跑过」。
func TestAsynqRetriesThenArchives(t *testing.T) {
	insp, _ := startAsynqEnv(t)
	old := retryBaseDelay
	retryBaseDelay = 50 * time.Millisecond
	t.Cleanup(func() { retryBaseDelay = old })

	const typ = "asynq.print.failing"
	calls := &atomic.Int64{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error {
		calls.Add(1)
		return errors.New("上游文件还没就绪")
	})
	t.Cleanup(func() { unregisterHandler(typ) })

	if err := StartWorker(0); err != nil {
		t.Fatalf("StartWorker: %v", err)
	}
	const maxRetry = 2
	if err := Dispatch(testCtx(1), typ, map[string]any{"docId": "D-fail"}, Options{Queue: QueueLow, MaxRetry: maxRetry}); err != nil {
		t.Fatalf("派发失败: %v", err)
	}

	// 首跑 + maxRetry 次重试 = 3 次。
	wait(t, 30*time.Second, fmt.Sprintf("重试次数不够（calls=%d，期望 %d）", calls.Load(), maxRetry+1), func() bool {
		return calls.Load() >= int64(maxRetry+1)
	})
	// 再等一会儿：重试预算用完后不该继续跑。
	time.Sleep(1500 * time.Millisecond)
	if got := calls.Load(); got != int64(maxRetry+1) {
		t.Errorf("MaxRetry(%d) 应该只执行 %d 次，实际 %d 次", maxRetry, maxRetry+1, got)
	}
	archived, err := insp.ListArchivedTasks(QueueLow, asynq.PageSize(10))
	if err != nil {
		t.Fatalf("ListArchivedTasks: %v", err)
	}
	if len(archived) != 1 {
		t.Errorf("重试用尽后任务应被归档，实际归档 %d 条", len(archived))
	}
	info, err := insp.GetQueueInfo(QueueLow)
	if err != nil {
		t.Fatalf("GetQueueInfo: %v", err)
	}
	// Redis 侧的失败记账按「任务」而不是「尝试」计数（实测 3 次失败尝试记 2 次），
	// 所以这里只要求它动起来；尝试次数本身已经用 calls 精确断言过了。
	if info.FailedTotal < 1 {
		t.Errorf("Redis 记账里这次任务一次失败都没有: %+v", info)
	}
	if s := CurrentStatus().Stats; s.Failed < int64(maxRetry+1) {
		t.Errorf("本层失败计数=%d，应 >=%d", s.Failed, maxRetry+1)
	}
	t.Logf("重试证据: 执行 %d 次，FailedTotal=%d，归档 %d 条", calls.Load(), info.FailedTotal, len(archived))
}

// d) 幂等：同一个幂等键重复派发只会有一条任务。
func TestAsynqDedupeKeyEnqueuesOnce(t *testing.T) {
	insp, _ := startAsynqEnv(t)
	const typ = "asynq.print.once"
	calls := &atomic.Int64{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error { calls.Add(1); return nil })
	t.Cleanup(func() { unregisterHandler(typ) })

	opts := Options{Queue: QueueNormal, DedupeKey: "print:DOC-77", DedupeTTL: time.Minute}
	for i := 0; i < 3; i++ {
		if err := Dispatch(testCtx(1), typ, map[string]any{"docId": "D-77"}, opts); err != nil {
			t.Fatalf("第 %d 次派发失败: %v", i+1, err)
		}
	}
	info, err := insp.GetQueueInfo(QueueNormal)
	if err != nil {
		t.Fatalf("GetQueueInfo: %v", err)
	}
	if info.Pending != 1 {
		t.Errorf("同键派发 3 次队列里应该只有 1 条，实际 pending=%d", info.Pending)
	}
	if s := CurrentStatus().Stats; s.Enqueued != 1 || s.Deduplicated != 2 {
		t.Errorf("计数应为 enqueued=1 deduplicated=2，实际 %+v", s)
	}
	// worker 起来后只该执行一次。
	if err := StartWorker(0); err != nil {
		t.Fatalf("StartWorker: %v", err)
	}
	wait(t, 15*time.Second, fmt.Sprintf("任务没被执行（calls=%d）", calls.Load()), func() bool { return calls.Load() == 1 })
	time.Sleep(time.Second)
	if calls.Load() != 1 {
		t.Errorf("业务副作用只能发生一次，实际 %d 次", calls.Load())
	}
}

// 环境里那个「PING 得通但 asynq 用不了」的 Redis 必须被挡在门外（本机 6379 的 3.0.504）。
// 写成不变式的断言，换台机器（6379 上是可用 Redis）也不会假失败：
// 档位说是 asynq，就必须真的能入队；说是 db，就必须给出「探测未通过」的理由。
func TestUnusableRedisIsNotPickedDespitePing(t *testing.T) {
	resetAfter(t)
	addr := "127.0.0.1:6379"
	cli := redis.NewClient(&redis.Options{Addr: addr, DB: asynqTestDB})
	pingErr := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return cli.Ping(ctx).Err()
	}()
	_ = cli.Close()
	if pingErr != nil {
		t.Skipf("%s 上没有 Redis（%v）：这条针对本机环境的守卫没有执行", addr, pingErr)
	}

	t.Setenv(EnvDriver, string(DriverAsynq))
	t.Setenv(EnvAddr, addr)
	t.Setenv(EnvDB, strconv.Itoa(asynqTestDB))
	t.Setenv(EnvPassword, "")

	const typ = "asynq6379.probe.task"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	d, err := Setup(Config{CacheDriver: "redis", RedisAddr: addr}, zap.NewNop())
	if err != nil {
		t.Fatalf("再坏的 Redis 也不该让 Setup 报错: %v", err)
	}
	t.Logf("%s 判定结果: driver=%q reason=%s", addr, d, Reason())

	opt := asynq.RedisClientOpt{Addr: addr, DB: asynqTestDB}
	insp := asynq.NewInspector(opt)
	defer func() { _ = insp.Close() }()
	t.Cleanup(func() { purgeAsynqQueues(t, opt) })

	switch d {
	case DriverDB:
		// PING 明明成功，那理由就必须落在「版本不够」或「入队失败」上，
		// 不能是「连不上」——否则说明门槛根本没检查 asynq 可用性。
		if !strings.Contains(Reason(), "版本") && !strings.Contains(Reason(), "入队") {
			t.Errorf("PING 能通的 Redis 却给出别的理由，门槛没落在 asynq 可用性上: %s", Reason())
		}
		// 降级之后必须还能干活。
		if err := Dispatch(testCtx(1), typ, map[string]any{"a": 1}, Options{}); err != nil {
			t.Errorf("降级到 db 后派发失败（没有任务管理器时应同步执行）: %v", err)
		}
		if h.calls.Load() != 1 {
			t.Errorf("降级路径上任务必须执行一次，实际 %d", h.calls.Load())
		}
	case DriverAsynq:
		// 说能用就得真能用：这一条是「假绿」的反义词。
		if err := Dispatch(testCtx(1), typ, map[string]any{"a": 1}, Options{Queue: QueueNormal}); err != nil {
			t.Fatalf("档位是 asynq 却入队失败（这就是假绿）: %v", err)
		}
		info, ierr := insp.GetQueueInfo(QueueNormal)
		if ierr != nil || info.Pending < 1 {
			t.Fatalf("档位是 asynq 但 Redis 里没有这条任务: pending=%+v err=%v", info, ierr)
		}
		t.Logf("%s 是可用的 Redis：asynq 入队得到确认，pending=%d", addr, info.Pending)
	default:
		t.Fatalf("档位不该是 %q", d)
	}
}

// Windows 语义：OnClose 里只调 Shutdown，绝不 join Run。这里量给它，并验证关停后仍能干活。
func TestAsynqShutdownDoesNotJoinRun(t *testing.T) {
	_, _ = startAsynqEnv(t)
	const typ = "asynq.shutdown.after"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	if err := StartWorker(0); err != nil {
		t.Fatalf("StartWorker: %v", err)
	}
	if err := Dispatch(testCtx(1), typ, nil, Options{}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	wait(t, 15*time.Second, "关停前任务没被执行", func() bool { return h.calls.Load() == 1 })

	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- Shutdown() }() // OnClose 就是这么调的
	var err error
	select {
	case err = <-done:
	case <-time.After(shutdownWait):
		t.Fatalf("Shutdown 超过 %v 没返回，OnClose 会把进程卡死", shutdownWait)
	}
	if err != nil {
		t.Fatalf("Shutdown 返回错误: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed > 10*time.Second {
		t.Errorf("Shutdown 用了 %v，OnClose 里等太久（asynq 的 Run 在 Windows 上不会返回，绝不能 join）", elapsed)
	}
	t.Logf("Shutdown 用时 %v 返回；档位回到 %q", elapsed, DriverNow())

	// 关停后核心链路还得活着：Dispatch 不 panic、不报「Redis 不可用」，同步把任务做完。
	if err := Dispatch(testCtx(1), typ, nil, Options{}); err != nil {
		t.Errorf("关停后派发应转为同步执行，得到 %v", err)
	}
	if h.calls.Load() != 2 {
		t.Errorf("关停后任务必须就地执行，实际累计 %d 次", h.calls.Load())
	}
}

// 租户在 asynq 线格式里往返一次要保真：雪花 ID 在 JSON 里是字符串。
func TestEnvelopeKeepsTenantAsString(t *testing.T) {
	resetAfter(t)
	id := idgen.ID(7301234567890123456)
	raw, err := json.Marshal(envelope{Tenant: id.String(), Payload: json.RawMessage(`{"a":1}`)})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"tenant":"`+id.String()+`"`) {
		t.Fatalf("租户必须以字符串上线: %s", raw)
	}
	var back envelope
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := idgen.Parse(back.Tenant)
	if err != nil || got != id {
		t.Fatalf("租户还原失败: %v err=%v", got, err)
	}
	ctx := withTenant(context.Background(), got)
	if id2, ok := tenant.From(ctx); !ok || id2 != id {
		t.Fatalf("上下文租户不对: %v %v", id2, ok)
	}
}
