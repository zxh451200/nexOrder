package bizqueue

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"nextorder--git/core/job"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// ---- 测试脚手架 ----

// resetAfter 把包级状态恢复干净：档位与幂等存储。
// 计数器随每次 Setup 重建，不用管。
// 这些状态是全局的（应用也只有一个），所以本包的测试一律不能 t.Parallel。
func resetAfter(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		_ = Shutdown()
		SetDedupeStore(nil)
	})
}

// unregisterHandler 摘掉测试注册的处理器，避免后面的测试看见幽灵类型。
// 同包测试直接改私有表，不导出这个口子给生产代码用。
func unregisterHandler(taskType string) {
	handlersMu.Lock()
	defer handlersMu.Unlock()
	delete(handlers, taskType)
}

func testCtx(tenantID int64) context.Context {
	return tenant.With(context.Background(), idgen.ID(tenantID))
}

// countingHandler 记录执行次数与最后一次看到的载荷/租户。
type countingHandler struct {
	calls   atomic.Int64
	payload atomic.Value // json.RawMessage
	tenant  atomic.Int64
	err     error
}

func (c *countingHandler) Serve(_ context.Context, raw json.RawMessage) error {
	c.calls.Add(1)
	c.payload.Store(raw)
	return c.err
}

func (c *countingHandler) Handler(tenantSink *atomic.Int64) Handler {
	return func(ctx context.Context, raw json.RawMessage) error {
		if id, ok := tenant.From(ctx); ok {
			tenantSink.Store(int64(id))
		}
		return c.Serve(ctx, raw)
	}
}

// ---- 档位判定 ----

// 自动档：cache.driver=memory 时连 Redis 都不该去碰（这是「核心链路不依赖 Redis」的第一道防线）。
// 本机 6379 上真跑着一个 Redis 3.0，如果代码去猜默认地址，这条测试就会变成 asynq。
func TestSetupAutoDoesNotTouchRedisWithoutRedisCache(t *testing.T) {
	resetAfter(t)
	t.Setenv(EnvDriver, "")
	t.Setenv(EnvAddr, "")

	d, err := Setup(Config{CacheDriver: "memory"}, zap.NewNop())
	if err != nil {
		t.Fatalf("Setup 返回错误: %v", err)
	}
	if d != DriverDB {
		t.Errorf("cache.driver=memory 时档位应为 db，得到 %q（reason=%s）", d, Reason())
	}
	if !strings.Contains(Reason(), "cache.driver=memory") {
		t.Errorf("降级原因没写清楚: %q", Reason())
	}
	if SupportsDelay() {
		t.Error("db 档不应该自称支持延时")
	}
}

// cache.driver=redis 但没给地址，同样不去猜默认端口。
func TestSetupRedisCacheWithoutAddrStaysDB(t *testing.T) {
	resetAfter(t)
	t.Setenv(EnvDriver, "")
	t.Setenv(EnvAddr, "")

	d, err := Setup(Config{CacheDriver: "redis", RedisAddr: "  "}, zap.NewNop())
	if err != nil {
		t.Fatalf("Setup 返回错误: %v", err)
	}
	if d != DriverDB {
		t.Errorf("没有地址时档位应为 db，得到 %q", d)
	}
	if !strings.Contains(Reason(), EnvAddr) {
		t.Errorf("原因里应该提示 %s 可以覆盖，得到 %q", EnvAddr, Reason())
	}
}

// 环境变量优先于配置：本地调试要能一句话切换。
func TestSetupEnvDriverWins(t *testing.T) {
	resetAfter(t)
	t.Setenv(EnvDriver, "off")

	d, err := Setup(Config{Driver: "asynq", CacheDriver: "redis", RedisAddr: "127.0.0.1:1"}, zap.NewNop())
	if err != nil {
		t.Fatalf("Setup 返回错误: %v", err)
	}
	if d != DriverOff || DriverNow() != DriverOff {
		t.Errorf("%s=off 应该压过配置里的 asynq，得到 %q", EnvDriver, d)
	}
}

// 档位名写错必须报出来（模块会记日志后按 db 继续），不能静默当成自动档。
func TestSetupRejectsUnknownDriverName(t *testing.T) {
	resetAfter(t)
	t.Setenv(EnvDriver, "")

	_, err := Setup(Config{Driver: "kafka"}, zap.NewNop())
	if err == nil {
		t.Fatal("未知档位名必须报错")
	}
	if !strings.Contains(err.Error(), "asynq|db|off") {
		t.Errorf("错误信息要列出可用档位，得到 %v", err)
	}
}

// 显式指定 asynq 但 Redis 连不上：只降级，不返回「起不来」。
func TestSetupExplicitAsynqUnreachableDegrades(t *testing.T) {
	resetAfter(t)
	t.Setenv(EnvDriver, "asynq")
	t.Setenv(EnvAddr, "127.0.0.1:1")

	start := time.Now()
	d, err := Setup(Config{}, zap.NewNop())
	if err != nil {
		t.Fatalf("连不上 Redis 不是启动错误，Setup 却返回: %v", err)
	}
	if d != DriverDB {
		t.Errorf("探测失败必须降级到 db，得到 %q", d)
	}
	if !strings.Contains(Reason(), "探测未通过") {
		t.Errorf("原因要写明是探测失败，得到 %q", Reason())
	}
	if elapsed := time.Since(start); elapsed > probeTimeout+time.Second {
		t.Errorf("探测拖慢了启动: %v", elapsed)
	}
}

// ---- 派发的输入校验 ----

func TestDispatchRejectsUnknownTaskType(t *testing.T) {
	resetAfter(t)
	t.Setenv(EnvDriver, "off")
	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := Dispatch(context.Background(), "nope.not.registered", map[string]any{}, Options{}); !errors.Is(err, ErrUnknownTask) {
		t.Errorf("未注册的类型必须报 ErrUnknownTask，得到 %v", err)
	}
	if err := Dispatch(context.Background(), "   ", nil, Options{}); !errors.Is(err, ErrUnknownTask) {
		t.Errorf("空类型必须报 ErrUnknownTask，得到 %v", err)
	}
}

func TestDispatchRejectsUnserializablePayload(t *testing.T) {
	resetAfter(t)
	const typ = "unit.badpayload"
	RegisterHandler(typ, func(context.Context, json.RawMessage) error { return nil })
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := Dispatch(context.Background(), typ, make(chan int), Options{}); !errors.Is(err, ErrPayload) {
		t.Errorf("不可序列化载荷必须报 ErrPayload，得到 %v", err)
	}
}

func TestMarshalPayloadAcceptsRawJSON(t *testing.T) {
	resetAfter(t)
	raw, err := marshalPayload([]byte(`{"a":1}`))
	if err != nil || string(raw) != `{"a":1}` {
		t.Errorf("合法 JSON 的 []byte 应原样透传，得到 %q err=%v", raw, err)
	}
	if _, err := marshalPayload([]byte(`not json`)); !errors.Is(err, ErrPayload) {
		t.Errorf("非法 JSON 的 []byte 要拒绝，得到 %v", err)
	}
	for _, v := range []any{nil, []byte{}, json.RawMessage("null")} {
		raw, err := marshalPayload(v)
		if err != nil || string(raw) != "{}" {
			t.Errorf("%T 空载荷应归一成 {}，得到 %q err=%v", v, raw, err)
		}
	}
}

// ---- off 档：同步执行 ----

func TestOffDriverRunsSynchronouslyWithTenant(t *testing.T) {
	resetAfter(t)
	const typ = "unit.off.sync"
	seen := &atomic.Int64{}
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(seen))
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	err := Dispatch(testCtx(4242), typ, map[string]any{"docId": "7"}, Options{})
	if err != nil {
		t.Fatalf("off 档同步执行不该报错: %v", err)
	}
	if h.calls.Load() != 1 {
		t.Fatalf("处理器应被调用 1 次，实际 %d", h.calls.Load())
	}
	if seen.Load() != 4242 {
		t.Errorf("同步执行要保留上下文租户，得到 %d", seen.Load())
	}
	if got := string(h.payload.Load().(json.RawMessage)); !strings.Contains(got, "docId") {
		t.Errorf("载荷没带到处理器: %s", got)
	}
	if s := CurrentStatus(); s.Stats.Executed != 1 || s.Stats.Fallbacks != 0 {
		t.Errorf("off 档计数不对: %+v", s.Stats)
	}
}

// 处理器 panic 不能把调用方（HTTP 请求）带下去。
func TestOffDriverRecoversHandlerPanic(t *testing.T) {
	resetAfter(t)
	const typ = "unit.off.panic"
	RegisterHandler(typ, func(context.Context, json.RawMessage) error { panic("boom") })
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	err := Dispatch(context.Background(), typ, nil, Options{})
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("处理器 panic 要转成错误返回，得到 %v", err)
	}
}

// ---- 幂等键 ----

func TestDedupeKeyBlocksSecondDispatch(t *testing.T) {
	resetAfter(t)
	const typ = "unit.dedupe.once"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	ctx := testCtx(1)
	opts := Options{DedupeKey: "print:DOC-001", DedupeTTL: time.Minute}
	if err := Dispatch(ctx, typ, map[string]any{"id": 1}, opts); err != nil {
		t.Fatalf("第一次派发失败: %v", err)
	}
	if err := Dispatch(ctx, typ, map[string]any{"id": 1}, opts); err != nil {
		t.Fatalf("重复派发不该报错（幂等语义是「已经排过了」）: %v", err)
	}
	if h.calls.Load() != 1 {
		t.Errorf("同键重复派发只能有 1 次业务副作用，实际 %d", h.calls.Load())
	}
	if got := CurrentStatus().Stats.Deduplicated; got != 1 {
		t.Errorf("Deduplicated 计数应为 1，实际 %d", got)
	}
	// 不同键照常执行。
	if err := Dispatch(ctx, typ, map[string]any{"id": 2}, Options{DedupeKey: "print:DOC-002"}); err != nil {
		t.Fatalf("不同键派发失败: %v", err)
	}
	if h.calls.Load() != 2 {
		t.Errorf("不同幂等键应各自执行一次，实际 %d", h.calls.Load())
	}
}

// 两个租户用同一个业务编号不能互相吞任务。
func TestDedupeKeyIsTenantScoped(t *testing.T) {
	resetAfter(t)
	const typ = "unit.dedupe.tenant"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	opts := Options{DedupeKey: "same", DedupeTTL: time.Minute}
	if err := Dispatch(testCtx(11), typ, nil, opts); err != nil {
		t.Fatalf("租户 11 派发失败: %v", err)
	}
	if err := Dispatch(testCtx(22), typ, nil, opts); err != nil {
		t.Fatalf("租户 22 派发失败: %v", err)
	}
	if h.calls.Load() != 2 {
		t.Errorf("跨租户同键必须各自执行，实际 %d 次", h.calls.Load())
	}
	if KeyString(testCtx(11), "same") == KeyString(testCtx(22), "same") {
		t.Error("幂等键没有带租户前缀")
	}
}

// 同步执行失败后要放开幂等键，否则一次抖动就把这个单据永久堵死。
func TestDedupeKeyReleasedAfterSyncFailure(t *testing.T) {
	resetAfter(t)
	const typ = "unit.dedupe.retry"
	calls := &atomic.Int64{}
	RegisterHandler(typ, func(context.Context, json.RawMessage) error {
		calls.Add(1)
		return errors.New("上游还没就绪")
	})
	t.Cleanup(func() { unregisterHandler(typ) })

	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	ctx := testCtx(7)
	opts := Options{DedupeKey: "print:DOC-9", DedupeTTL: time.Minute}
	if err := Dispatch(ctx, typ, nil, opts); err == nil {
		t.Fatal("处理器返回错误时 Dispatch 要把它传出去")
	}
	if err := Dispatch(ctx, typ, nil, opts); err == nil {
		t.Fatal("第二次仍然要报错")
	}
	if calls.Load() != 2 {
		t.Errorf("失败后同键要允许重试，实际执行 %d 次", calls.Load())
	}
}

// 幂等存储自己坏掉时：宁可重复执行，也不能把任务吞掉。
func TestDedupeStoreFailureDoesNotDropTask(t *testing.T) {
	resetAfter(t)
	const typ = "unit.dedupe.brokenstore"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	SetDedupeStore(failingStore{})
	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := Dispatch(testCtx(3), typ, nil, Options{DedupeKey: "k"}); err != nil {
		t.Fatalf("存储故障不该影响派发: %v", err)
	}
	if h.calls.Load() != 1 {
		t.Errorf("存储故障时任务仍要执行，实际 %d 次", h.calls.Load())
	}
}

type failingStore struct{}

func (failingStore) Acquire(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("cache down")
}

// ---- db 档没有 Redis 也必须活着（本期的核心承诺）----

// Redis 不存在 + 框架任务管理器没起来：Dispatch 就地同步执行，不 panic、不把错误扔回业务链路。
func TestNoRedisNoJobManagerStillDispatches(t *testing.T) {
	resetAfter(t)
	const typ = "unit.noredis.sync"
	h := &countingHandler{}
	RegisterHandler(typ, h.Handler(&atomic.Int64{}))
	t.Cleanup(func() { unregisterHandler(typ) })

	t.Setenv(EnvDriver, "")
	t.Setenv(EnvAddr, "127.0.0.1:1") // 一定连不上的端口
	d, err := Setup(Config{CacheDriver: "redis", RedisAddr: "127.0.0.1:1"}, zap.NewNop())
	if err != nil {
		t.Fatalf("没有 Redis 必须能起起来，Setup 却报错: %v", err)
	}
	if d != DriverDB {
		t.Fatalf("应降级到 db，得到 %q", d)
	}
	if job.Default() != nil {
		t.Skip("本测试要求框架任务管理器未启用")
	}
	err = Dispatch(testCtx(5), typ, map[string]any{"k": "v"}, Options{Delay: time.Minute, Queue: QueueCritical})
	if err != nil {
		t.Fatalf("db 队列不可用时应同步执行并只返回处理器结果，得到 %v", err)
	}
	if h.calls.Load() != 1 {
		t.Errorf("任务不能丢：处理器应执行 1 次，实际 %d", h.calls.Load())
	}
	s := CurrentStatus()
	if s.Stats.Fallbacks < 1 {
		t.Errorf("降级次数要记进状态（别偷偷降级），实际 %+v", s.Stats)
	}
	if s.Ready {
		t.Error("db 档而任务管理器未启用时 Ready 应为 false")
	}
}

// ---- 队列与退避的纯函数 ----

func TestQueueNameNormalization(t *testing.T) {
	cases := map[string]string{
		"":            QueueNormal,
		"critical":    QueueCritical,
		" CRITICAL ":  QueueCritical,
		QueueCritical: QueueCritical,
		"low":         QueueLow,
		QueueLow:      QueueLow,
		"biz_normal":  QueueNormal,
		"whatever":    QueueNormal, // 未知队列不拒绝派发，归到 normal
	}
	for in, want := range cases {
		if got := QueueName(in); got != want {
			t.Errorf("QueueName(%q) = %q，期望 %q", in, got, want)
		}
	}
	if w := QueueWeights(); len(w) != 3 || w[QueueCritical] != ConcurrencyCritical ||
		w[QueueNormal] != ConcurrencyNormal || w[QueueLow] != ConcurrencyLow {
		t.Errorf("队列权重应为 %d/%d/%d，得到 %v", ConcurrencyCritical, ConcurrencyNormal, ConcurrencyLow, w)
	}
}

func TestOptionsDefaults(t *testing.T) {
	var o Options
	if o.maxRetry() != DefaultMaxRetry || o.deadline() != DefaultDeadline || o.dedupeTTL() != DefaultDedupeTTL {
		t.Errorf("零值选项应取默认值: %d %v %v", o.maxRetry(), o.deadline(), o.dedupeTTL())
	}
	o = Options{MaxRetry: -3, Timeout: -time.Second, DedupeTTL: 0}
	if o.maxRetry() != DefaultMaxRetry || o.deadline() != DefaultDeadline {
		t.Errorf("负数选项要落回默认: %d %v", o.maxRetry(), o.deadline())
	}
	if dedupeLockTTL(time.Millisecond) != time.Second {
		t.Error("asynq 的唯一锁要求 >=1s，换算函数没兜住")
	}
	if dedupeLockTTL(48*time.Hour) != 24*time.Hour {
		t.Error("幂等窗口过长时应按 24h 收口")
	}
}

func TestRetryDelayIsExponentialAndCapped(t *testing.T) {
	old := retryBaseDelay
	retryBaseDelay = 5 * time.Second
	t.Cleanup(func() { retryBaseDelay = old })

	if got := retryDelay(0, nil, nil); got != 5*time.Second {
		t.Errorf("第 0 次失败后应等一个基数，得到 %v", got)
	}
	if got := retryDelay(3, nil, nil); got != 40*time.Second {
		t.Errorf("2^3*5s = 40s，得到 %v", got)
	}
	if got := retryDelay(20, nil, nil); got != 30*time.Minute {
		t.Errorf("超过上限应停在 30min，得到 %v", got)
	}
	if got := retryDelay(62, nil, nil); got != 30*time.Minute {
		t.Errorf("位移不该溢出成负数，得到 %v", got)
	}
	if got := retryDelay(-1, nil, nil); got != 5*time.Second {
		t.Errorf("负数按第 0 次处理，得到 %v", got)
	}
}

func TestProcessOnceOnlyDrivesDBDriver(t *testing.T) {
	resetAfter(t)
	if _, err := Setup(Config{Driver: "off"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if ProcessOnce(context.Background()) {
		t.Error("off 档没有队列可驱动")
	}
	if _, err := Setup(Config{Driver: "db"}, zap.NewNop()); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if ProcessOnce(context.Background()) {
		t.Error("任务管理器未启用时 ProcessOnce 不该声称执行过")
	}
}
