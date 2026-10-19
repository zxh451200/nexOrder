package bizqueue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"nextorder--git/core"
	"nextorder--git/core/cache"
	"nextorder--git/core/config"
	"nextorder--git/core/job"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"

	bizq "nextorder--git/internal/pkg/bizqueue"
)

// 这一组测的是「接进框架」这一段：没有 Redis 时模块必须注册得起来、状态接口给得出真实档位、
// OnClose 关得掉、业务派发照样能落地。

func init() { gin.SetMode(gin.TestMode) }

// newDeps 手工搭一份 core.Deps（不启动 cmd/server，8090 不归本测试）。
func newDeps(cacheCfg config.Cache) (*gin.Engine, *core.Deps, *[]func()) {
	engine := gin.New()
	r := engine.Group("/api/v1")
	admin := engine.Group("/api/v1/admin")
	var closers []func()
	d := &core.Deps{
		Config: &config.Config{Cache: cacheCfg},
		DB:     nil,
		Log:    zap.NewNop(),
		Public: r,
		Admin:  admin,
		// 缓存实现照 app 启动时的样子造，memory 档也能验证幂等键这道接口。
		Cache: mustCache(cacheCfg),
		OnClose: func(f func()) {
			closers = append(closers, f)
		},
	}
	return engine, d, &closers
}

func mustCache(cfg config.Cache) cache.Cache {
	c, err := cache.New(cfg)
	if err != nil {
		return nil
	}
	return c
}

// (a) 无 Redis：模块 Register 不 panic、档位落到 db、状态接口 200，派发照样执行。
func TestModuleRegisterWithoutRedisStaysAlive(t *testing.T) {
	t.Setenv(bizq.EnvDriver, "")
	t.Setenv(bizq.EnvAddr, "127.0.0.1:1") // 一定连不上的端口
	t.Setenv(bizq.EnvDB, "0")
	t.Setenv(bizq.EnvPassword, "")
	t.Cleanup(func() { _ = bizq.Shutdown() })

	// cache.driver=redis 是「有 Redis」的声明，地址却指向死端口：探测必须失败并降级。
	engine, d, closers := newDeps(config.Cache{Driver: "redis", Addr: "127.0.0.1:1"})
	r := engine.Group("/api/v1")
	done := make(chan struct{})
	go func() {
		defer close(done)
		module{}.Register(r, d) // 这一段 panic 就等于应用起不来
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("模块 Register 卡住了：没有 Redis 时不该阻塞启动")
	}

	if got := bizq.DriverNow(); got != bizq.DriverDB {
		t.Errorf("没有可用 Redis 时档位应为 db，得到 %q（原因=%s）", got, bizq.Reason())
	}
	if !strings.Contains(bizq.Reason(), "127.0.0.1:1") {
		t.Errorf("降级原因要点名是哪个地址不行，得到 %q", bizq.Reason())
	}
	if len(*closers) == 0 {
		t.Error("Register 没登记 OnClose，worker 无从优雅退出")
	}

	const typ = "module.report.print"
	var calls atomic.Int64
	var seenTenant atomic.Int64
	bizq.RegisterHandler(typ, func(ctx context.Context, raw json.RawMessage) error {
		calls.Add(1)
		if id, ok := tenant.From(ctx); ok {
			seenTenant.Store(int64(id))
		}
		return nil
	})
	t.Cleanup(func() { job.SetDefault(nil) })

	// 框架任务管理器没起来（exportcenter 不在本测试里），db 档受理不了 → 同步执行。
	ctx := tenant.With(context.Background(), idgen.ID(990001))
	if err := bizq.Dispatch(ctx, typ, map[string]any{"docId": "D-1"}, bizq.Options{Queue: bizq.QueueCritical}); err != nil {
		t.Errorf("没有 Redis 的核心链路不该报错: %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("任务必须落地执行一次，实际 %d 次", calls.Load())
	}
	if seenTenant.Load() != 990001 {
		t.Errorf("同步执行也要保住租户，得到 %d", seenTenant.Load())
	}
}

// 状态接口给出的必须是真实档位与真实配置，别写「猜测的漂亮话」。
func TestModuleStatusRouteReportsRealDriver(t *testing.T) {
	t.Setenv(bizq.EnvDriver, string(bizq.DriverOff))
	t.Setenv(bizq.EnvAddr, "")
	t.Cleanup(func() { _ = bizq.Shutdown() })

	engine, d, _ := newDeps(config.Cache{Driver: "memory"})
	module{}.Register(engine.Group("/api/v1"), d)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/bizqueue/status", nil)
	engine.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("状态接口应 200，得到 %d（body=%s）", w.Code, w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Driver        string         `json:"driver"`
			Reason        string         `json:"reason"`
			SupportsDelay bool           `json:"supportsDelay"`
			Queues        []string       `json:"queues"`
			QueueWeights  map[string]int `json:"queueWeights"`
			Concurrency   int            `json:"concurrency"`
			Ready         bool           `json:"ready"`
			Dedupe        string         `json:"dedupe"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("状态接口不是合法 JSON: %v（body=%s）", err, w.Body.String())
	}
	if body.Data.Driver != string(bizq.DriverOff) {
		t.Errorf("档位应为 off，得到 %q", body.Data.Driver)
	}
	if body.Data.SupportsDelay {
		t.Error("off 档不该自称支持延时")
	}
	if !body.Data.Ready {
		t.Error("off 档总能干活，Ready 应为 true")
	}
	if strings.Join(body.Data.Queues, ",") != "biz_critical,biz_normal,biz_low" {
		t.Errorf("队列名不对: %v", body.Data.Queues)
	}
	if body.Data.QueueWeights["biz_critical"] != 4 || body.Data.QueueWeights["biz_normal"] != 8 ||
		body.Data.QueueWeights["biz_low"] != 2 {
		t.Errorf("权重应为 4/8/2，得到 %v", body.Data.QueueWeights)
	}
	if body.Data.Concurrency != 14 {
		t.Errorf("并发上限应为 14（4+8+2），得到 %d", body.Data.Concurrency)
	}
	if body.Data.Dedupe != "injected" {
		t.Errorf("模块把幂等键接到了框架缓存上，dedupe 应报 injected，得到 %q", body.Data.Dedupe)
	}
	if body.Data.Reason == "" {
		t.Error("状态接口必须给出档位判定理由")
	}
}

// OnClose 里的 Shutdown 必须自己返回：Windows 上 asynq 的 Run 收不到 SIGTERM，
// 谁去 join 它谁就把进程停不下来。这条测试用超时把这个约束钉住。
func TestModuleOnCloseShutsDownWithoutHanging(t *testing.T) {
	t.Setenv(bizq.EnvDriver, string(bizq.DriverOff))
	t.Setenv(bizq.EnvAddr, "")

	engine, d, closers := newDeps(config.Cache{Driver: "memory"})
	module{}.Register(engine.Group("/api/v1"), d)
	if len(*closers) == 0 {
		t.Fatal("没有 OnClose 可测")
	}
	done := make(chan struct{})
	go func() {
		for _, f := range *closers {
			f()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("OnClose 里的关停卡住了：不能等待 asynq Run 返回")
	}
	if got := bizq.DriverNow(); got != bizq.DriverDB {
		t.Errorf("Shutdown 后档位应回到未初始化的 db，得到 %q", got)
	}
}

// 幂等键接到框架缓存上的适配器行为：memory 缓存也要真的挡住第二次。
func TestCacheDedupeAdapterBlocksSecondAcquire(t *testing.T) {
	c := mustCache(config.Cache{Driver: "memory"})
	if c == nil {
		t.Fatal("memory 缓存建不出来")
	}
	s := cacheDedupe{c: c}
	ctx := context.Background()
	key := bizq.KeyString(ctx, "print:DOC-1")

	ok, err := s.Acquire(ctx, key, time.Minute)
	if err != nil || !ok {
		t.Fatalf("第一次占用应成功: ok=%v err=%v", ok, err)
	}
	ok, err = s.Acquire(ctx, key, time.Minute)
	if err != nil {
		t.Fatalf("第二次占用不该报错: %v", err)
	}
	if ok {
		t.Error("同键第二次必须占不住，否则幂等没生效")
	}
	if err := s.Release(ctx, key); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if ok, err = s.Acquire(ctx, key, time.Minute); err != nil || !ok {
		t.Errorf("Release 后要能重新占用: ok=%v err=%v", ok, err)
	}
	// key 落在框架的 nex: 命名空间里，恢复出厂时能一起清掉。
	if !strings.HasPrefix(key, "bizqueue:dedupe:") {
		t.Errorf("包内 key 该有自己的前缀，得到 %q", key)
	}
}

// 没有 Counter 能力的缓存实现不去重，也别把派发挡死。
func TestCacheDedupeAdapterWithoutCounter(t *testing.T) {
	s := cacheDedupe{c: noCounterCache{}}
	ok, err := s.Acquire(context.Background(), "k", time.Minute)
	if err != nil || !ok {
		t.Errorf("没有原子计数时应该放行: ok=%v err=%v", ok, err)
	}
	s2 := cacheDedupe{c: nil}
	if ok, err := s2.Acquire(context.Background(), "k", time.Minute); err != nil || !ok {
		t.Errorf("缓存缺失时应该放行: ok=%v err=%v", ok, err)
	}
}

type noCounterCache struct{}

func (noCounterCache) Get(context.Context, string) (string, error) { return "", nil }
func (noCounterCache) Set(context.Context, string, string, time.Duration) error {
	return nil
}
func (noCounterCache) Del(context.Context, ...string) error         { return nil }
func (noCounterCache) Exists(context.Context, string) (bool, error) { return false, nil }
func (noCounterCache) Close() error                                 { return nil }
