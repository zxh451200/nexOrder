package bizqueue

import (
	"context"
	"sync"
	"time"
)

// DedupeStore 是幂等键存储。Acquire 语义：第一次拿到这个 key 返回 true 并占住 ttl；
// 占用期内再来同 key 返回 false。占不住或存储本身坏了要返回 error，
// 由调用方决定「宁可重复执行也不丢任务」。
type DedupeStore interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

// DedupeReleaser 是可选能力：任务失败后把幂等键放开，允许调用方重新派发。
// 框架缓存（core/cache）只有 Incr 没有 Del 语义之外的锁操作，所以这里做成可选接口，
// 不支持的实现就是「失败后同键在窗口内不再重跑」——由调用方自己决定要不要换个键。
type DedupeReleaser interface {
	Release(ctx context.Context, key string) error
}

var (
	dedupeMu    sync.Mutex
	dedupeStore DedupeStore = &memoryDedupe{}
)

// SetDedupeStore 换掉幂等键存储。模块启动时会把它接到框架缓存上
// （cache.driver=redis 时跨实例生效，memory 时只有本进程生效）。
// 传 nil 表示恢复进程内实现。
func SetDedupeStore(s DedupeStore) {
	dedupeMu.Lock()
	defer dedupeMu.Unlock()
	if s == nil {
		dedupeStore = &memoryDedupe{}
		return
	}
	dedupeStore = s
}

// dedupeBackend 返回当前存储的名字，只给状态接口看，别拿它做判断。
func dedupeBackend() string {
	dedupeMu.Lock()
	defer dedupeMu.Unlock()
	if _, ok := dedupeStore.(*memoryDedupe); ok {
		return "in-process"
	}
	return "injected"
}

// dedupeKeyOf 把调用方给的 key 变成存储里的 key：带上用途前缀与租户，
// 免得两个租户用了同一个业务编号就互相把对方的任务吞掉。
func dedupeKeyOf(ctx context.Context, key string) string {
	if id, ok := tenantID(ctx); ok && id != 0 {
		return "bizqueue:dedupe:t" + id.String() + ":" + key
	}
	return "bizqueue:dedupe:t0:" + key
}

func acquireDedupe(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	dedupeMu.Lock()
	s := dedupeStore
	dedupeMu.Unlock()
	return s.Acquire(ctx, dedupeKeyOf(ctx, key), ttl)
}

// releaseDedupe 在同步执行失败时放开幂等键；存储不支持就什么都不做。
func releaseDedupe(ctx context.Context, key string) {
	if key == "" {
		return
	}
	dedupeMu.Lock()
	s := dedupeStore
	dedupeMu.Unlock()
	r, ok := s.(DedupeReleaser)
	if !ok {
		return
	}
	_ = r.Release(ctx, dedupeKeyOf(ctx, key))
}

// releaseAfterFailure 是同步路径的统一收尾：跑失败了就别让幂等键继续挡着重试。
func releaseAfterFailure(ctx context.Context, opts Options, err error) {
	if err != nil && opts.DedupeKey != "" {
		releaseDedupe(ctx, opts.DedupeKey)
	}
}

// ---- 进程内实现 ----

// memoryDedupe 是本进程内的幂等键表：默认实现，没有任何外部依赖。
// 它的边界要讲清楚——多实例部署时挡不住别的进程，那种部署本来也应该有 Redis（asynq 档）。
type memoryDedupe struct {
	mu   sync.Mutex
	seen map[string]time.Time // key -> 过期时间
}

func (m *memoryDedupe) Acquire(_ context.Context, key string, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		ttl = DefaultDedupeTTL
	}
	exp := time.Now().Add(ttl)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = make(map[string]time.Time)
	}
	if until, ok := m.seen[key]; ok && until.After(time.Now()) {
		return false, nil
	}
	m.seen[key] = exp
	m.gcLocked(time.Now())
	return true, nil
}

func (m *memoryDedupe) Release(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.seen, key)
	return nil
}

// gcLocked 顺手清掉过期项：调用方不催，但别让它无限长。
// 每次 Acquire 摊销扫一遍，表小了成本可忽略。
func (m *memoryDedupe) gcLocked(now time.Time) {
	if len(m.seen) < 512 {
		return
	}
	for k, until := range m.seen {
		if !until.After(now) {
			delete(m.seen, k)
		}
	}
}

// KeyString 给测试与状态展示用：把租户与 key 的组合格式暴露出来，方便断言。
func KeyString(ctx context.Context, key string) string { return dedupeKeyOf(ctx, key) }
