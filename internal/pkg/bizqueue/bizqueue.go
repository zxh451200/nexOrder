// Package bizqueue 是异步任务的派发适配层：asynq（Redis）→ db（框架 core/job）→ off（同步执行）三档。
//
// 为什么要有一层适配而不是直接 call 某一个：
//   - 延时、重试退避、按队列分优先级这些能力只有 asynq 有，而 asynq 要 Redis；
//     本项目的小部署（单机 + memory 缓存）根本没有 Redis。
//   - 框架自带的 core/job 是数据库持久化队列，多实例安全、有导出中心 UI，但没有 cron、没有延时、没有自动重试。
//   - 开发机直跑时两者都不想要：任务当场执行才好断点。
//
// 所以业务代码只 call Dispatch，档位由部署决定；探测不到可用的 Redis 就降级，绝不让应用起不来。
// 核心链路不依赖 Redis：降级是默认行为，不是异常。
//
// 档位选择的规矩（写在 Setup 里，改这里要同步改测试）：
//  1. NEXADMIN_BIZQUEUE_DRIVER 最优先，其次是 Config.Driver，再次是自动判定。
//  2. 自动判定时，只有 cache.driver=redis 且给了地址，或显式给了 NEXADMIN_BIZ_ASYNQ_ADDR，
//     asynq 才是候选；其余情况根本不探 Redis（cache.driver=memory 的部署里 Redis 不存在，
//     去猜 127.0.0.1:6379 只会撞上一个跟本项目无关的老 Redis）。
//  3. 候选也要过探测（PING + Redis 版本 + 真入队）才算数。PING 通但 asynq 用不了的 Redis 真实存在
//     （本机 6379 的 3.0.504 移植版就是这样：PING 与 Inspector.Queues() 都成功，入队必报 Lua 错），
//     所以探测以「真的入队成功」为准，不看能不能连上。
//
// 本包只做「注册处理器 + 派发 + 跑 worker」的机制，不含任何业务任务：
// 业务模块在自己包的 Register/Seed 里调用 RegisterHandler 把处理器交进来。
package bizqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"nextorder--git/core/auth"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// Driver 是当前生效的档位。
type Driver string

const (
	DriverAsynq Driver = "asynq" // Redis + asynq：延时、退避、队列优先级
	DriverDB    Driver = "db"    // 框架 core/job：数据库持久化队列
	DriverOff   Driver = "off"   // 同步执行（开发用）
)

// 队列名与权重（asynq 档）。
//
// 注意语义：asynq 的 Concurrency 是整个进程的并发上限，Queues 里的数字是**权重**（相对吞吐），
// 不是「每个队列独占 N 条 worker」。4/8/2 的取值按需求给定：
// 三个队列合计 14 条并发，biz_normal 吞吐最高，biz_low 慢吃。
const (
	QueueCritical = "biz_critical"
	QueueNormal   = "biz_normal"
	QueueLow      = "biz_low"
	// QueueProbe 只用于启动探测，探完立刻删掉，不留任务。
	QueueProbe = "biz_probe"

	ConcurrencyCritical = 4
	ConcurrencyNormal   = 8
	ConcurrencyLow      = 2
	// TotalConcurrency 是 worker 的进程级并发上限（= 三个权重之和，按需求给定）。
	TotalConcurrency = ConcurrencyCritical + ConcurrencyNormal + ConcurrencyLow

	// DefaultMaxRetry 是重试次数上限；指数退避见 retryDelay。
	DefaultMaxRetry = 5
	// DefaultDeadline 是单个任务一次执行的时间上限（asynq 档由 asynq.Timeout 实现）。
	DefaultDeadline = 10 * time.Minute
	// DefaultDedupeTTL 是幂等键的默认存活期：这期间内同键重复派发会被丢弃。
	DefaultDedupeTTL = 30 * time.Minute

	// defaultRedisDB 是 asynq 用的 Redis DB 序号：与框架缓存（DB 0）分开，
	// 免得清缓存时把队列任务一起清掉。NEXADMIN_BIZ_ASYNQ_DB 可覆盖。
	defaultRedisDB = 5
	// probeTimeout 是探测 Redis 的等待上限，别让它拖慢启动。
	probeTimeout = 2 * time.Second
	// minRedisMajor 是 asynq 的 Lua 脚本能跑起来的最低 Redis 大版本。
	// 依据是实测：Redis 3.0.504 上 asynq 的脚本一律报
	// "Wrong number of args calling Redis command From Lua script"，5.0 起正常。
	// 这只是快速拒绝，真正的门槛是 probe 里的真入队。
	minRedisMajor = 5
	// runGrace 是等待 worker 立刻失败的窗口：配置写错时 Run 会马上返回。
	runGrace = 300 * time.Millisecond
	// shutdownWait 是 Shutdown 最多等多久。asynq 的 Shutdown 在 Windows 上能让调用方返回，
	// 但阻塞在 Run 里的 goroutine 收不到 SIGTERM、不会退出（实测过），所以这里绝不 join Run。
	shutdownWait = 35 * time.Second
)

// 环境变量。
const (
	EnvDriver = "NEXADMIN_BIZQUEUE_DRIVER" // 强制档位：asynq|db|off
	EnvAddr   = "NEXADMIN_BIZ_ASYNQ_ADDR"  // Redis 地址覆盖（host:port）
	// EnvPassword 覆盖 Redis 密码。
	EnvPassword = "NEXADMIN_BIZ_ASYNQ_PASSWORD"
	// EnvDB 覆盖 asynq 使用的 Redis DB 序号。
	EnvDB = "NEXADMIN_BIZ_ASYNQ_DB"
	// EnvDebug 打开后把探测细节写到标准日志，排障用。
	EnvDebug = "NEXADMIN_BIZQUEUE_DEBUG"
	// fallbackAddr 只在「显式指定 asynq 档但哪儿都没给地址」时用，自动档不碰它。
	fallbackAddr = "127.0.0.1:6379"
)

// 对外可识别的错误。
var (
	// ErrUnknownTask 表示没有为该任务类型注册处理器。
	ErrUnknownTask = errors.New("bizqueue: unknown task type")
	// ErrQueueUnavailable 表示当前档位无法受理这次派发（例如 db 档但任务管理器没起来）。
	// 注意：它不会从 Dispatch 返回给业务——Dispatch 会改为同步执行；它是内部降级开关。
	ErrQueueUnavailable = errors.New("bizqueue: queue unavailable")
	// ErrPayload 表示载荷无法序列化（含 channel/func 之类）。
	ErrPayload = errors.New("bizqueue: payload not serializable")
)

// Options 是派发选项。零值即用默认。
type Options struct {
	Delay    time.Duration // 只有 asynq 档支持；db/off 档立即处理（见 SupportsDelay）
	Queue    string        // QueueCritical / QueueNormal / QueueLow，空 = Normal
	MaxRetry int           // 0 = DefaultMaxRetry
	Timeout  time.Duration // 单次执行上限，0 = DefaultDeadline
	// DedupeKey 非空时启用幂等：同一 key 在 DedupeTTL 内重复 Dispatch 不会再产生第二次业务副作用，
	// 第二次调用返回 nil（当作「已经排过了」）。不填就由调用方自己保证幂等。
	// asynq 档：进程内判定 + asynq 的唯一任务锁（按 类型+载荷+队列），多实例也基本不重；
	// db/off 档：只看 DedupeStore（默认进程内，接入框架缓存后跨实例取决于缓存实现）。
	DedupeKey string
	// DedupeTTL 是幂等窗口的长度，0 = DefaultDedupeTTL。
	DedupeTTL time.Duration
}

// Handler 是任务处理器。payload 是 Dispatch 时传入载荷的 JSON；ctx 带租户与取消信号。
type Handler func(ctx context.Context, payload json.RawMessage) error

// Config 是建立档位需要的输入，由调用方从框架配置里取（本包不依赖 core.Deps，方便单测）。
type Config struct {
	Driver        string      // 期望档位，空 = 自动
	CacheDriver   string      // 框架 cache.driver：memory | redis
	RedisAddr     string      // 框架 cache.addr
	RedisPassword string      // 框架 cache.password
	Dedupe        DedupeStore // 幂等键存储；nil = 进程内（见 SetDedupeStore）
}

// stats 是运行期计数，只用于状态接口与测试观测，不参与决策。
type stats struct {
	Dispatched   atomic.Int64 // 受理的派发次数
	Enqueued     atomic.Int64 // 真的进入队列（asynq 或 sys_job）的次数
	Deduplicated atomic.Int64 // 被幂等键丢掉的次数
	Fallbacks    atomic.Int64 // 队列不可用、改为同步执行的次数
	Executed     atomic.Int64 // 处理器成功执行的次数
	Failed       atomic.Int64 // 处理器返回错误的次数（含每次重试）
}

// state 是档位运行期状态。
//
// redis/log/stats 建好之后不再改，可以随便读；其余字段都归 mu 管——
// worker 意外退出时会把档位从 asynq 摘到 db（degradeToDB），而派发在别的 goroutine 里读。
type state struct {
	log   *zap.Logger
	stats *stats
	redis asynq.RedisClientOpt

	mu      sync.RWMutex
	driver  Driver
	reason  string
	client  *asynq.Client
	srv     *asynq.Server
	mux     *asynq.ServeMux
	pattern map[string]bool
}

// asynq 的 ServeMux 只做「精确名 / 最长前缀」匹配，没有通配符（见 v0.25.1 servemux.go 的 match），
// 而处理器是别的模块在各自 Register 里交的、先后顺序不保证。
// 所以这里自己盯着：worker 起来前登记的批量补上（buildMux），起来后登记的即时补上（bindMuxPattern）。

// bindMuxPattern 把一个任务类型登记进当前 worker 的 mux（幂等；mux 还没建就先记下，建时补）。
func (s *state) bindMuxPattern(taskType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pattern == nil {
		s.pattern = map[string]bool{}
	}
	if s.pattern[taskType] {
		return
	}
	s.pattern[taskType] = true
	if s.mux != nil {
		s.mux.HandleFunc(taskType, handleAsynqTask)
	}
}

// bindIfAsynq 只在 asynq 档补挂处理器：别的档位没有 mux 可挂。
func (s *state) bindIfAsynq(taskType string) {
	s.mu.RLock()
	d := s.driver
	s.mu.RUnlock()
	if d != DriverAsynq {
		return
	}
	s.bindMuxPattern(taskType)
}

func (s *state) loadDriver() Driver {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.driver
}

func (s *state) loadReason() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.reason
}

func (s *state) loadClient() *asynq.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.client
}

func (s *state) loadServer() *asynq.Server {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.srv
}

func (s *state) attachServer(srv *asynq.Server) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.srv = srv
}

// degradeToDB 把档位摘到 db（worker 退出、入队连续失败时用），返回需要关闭的客户端。
// 已经关掉客户端或已停机（client 为 nil）时不再重复处理。
func (s *state) degradeToDB(reason string) *asynq.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.driver == DriverDB {
		return nil
	}
	s.driver, s.reason = DriverDB, reason
	old := s.client
	s.client = nil
	return old
}

// control 保护档位运行期状态（应用可能被重建，Setup/Shutdown 会成对出现）。
type control struct {
	mu sync.Mutex
	st *state
}

var current = &control{}

// logger 返回运行期日志器；未初始化时返回 nop，调用方不用判空。
func (c *control) logger() *zap.Logger {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == nil || c.st.log == nil {
		return zap.NewNop()
	}
	return c.st.log
}

// snapshot 取当前运行期状态（可能为 nil：还没 Setup 或已 Shutdown）。
func (c *control) snapshot() *state {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st
}

// replace 换掉运行期状态并返回旧值。
func (c *control) replace(st *state) *state {
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.st
	c.st = st
	return old
}

// bindTaskType 在 asynq 档把任务类型登记给 worker 的 mux。
func (c *control) bindTaskType(taskType string) {
	if st := c.snapshot(); st != nil {
		st.bindIfAsynq(taskType)
	}
}

// statsNow 返回当前计数器（没有 state 时用一份全局的，调用方不判空）。
func (c *control) statsNow() *stats {
	if st := c.snapshot(); st != nil {
		return st.stats
	}
	return orphanStats
}

// orphanStats 给「还没 Setup / 已 Shutdown」的路径用，免得每处判空。
var orphanStats = &stats{}

// ---- 处理器注册表 ----

var (
	handlersMu sync.RWMutex
	handlers   = map[string]Handler{}
)

// RegisterHandler 登记一种任务类型及其处理器（留给业务模块的口子）。
// 同一类型重复注册时后者覆盖前者——与 core/job 的 Register 语义一致，
// 这样测试与向导激活后重建进程内实例都不会因为「已注册」而报错。
// 空类型或 nil 处理器是调用方的编程错误，直接 panic（与 core/job 同）。
func RegisterHandler(taskType string, h Handler) {
	if strings.TrimSpace(taskType) == "" || h == nil {
		panic("bizqueue: RegisterHandler needs a task type and a handler")
	}
	handlersMu.Lock()
	handlers[taskType] = h
	handlersMu.Unlock()
	current.bindTaskType(taskType)
}

// HandlerNames 返回已注册的任务类型（升序，便于状态接口展示）。
func HandlerNames() []string {
	handlersMu.RLock()
	defer handlersMu.RUnlock()
	out := make([]string, 0, len(handlers))
	for k := range handlers {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func lookupHandler(taskType string) (Handler, bool) {
	handlersMu.RLock()
	defer handlersMu.RUnlock()
	h, ok := handlers[taskType]
	return h, ok
}

// ---- 档位 ----

// Setup 决定档位并准备好 asynq 客户端（尚未启动 worker）。
// 返回实际生效的档位：探测失败一定降级，不返回「起不来」级别的错误。
// 唯一的错误是档位名写错——那是配置错误，必须让人知道（模块记日志后按 db 档继续）。
func Setup(cfg Config, zl *zap.Logger) (Driver, error) {
	if zl == nil {
		zl = zap.NewNop()
	}
	if cfg.Dedupe != nil {
		SetDedupeStore(cfg.Dedupe) // 不传就留着用进程内实现（见 dedupe.go）
	}

	want := strings.TrimSpace(cfg.Driver)
	if v := strings.TrimSpace(os.Getenv(EnvDriver)); v != "" {
		want = v // 环境变量优先：本地调试要能一句话说服 Redis 档
	}
	want = strings.ToLower(want)
	switch want {
	case "", "asynq", "db", "off":
	default:
		return "", fmt.Errorf("bizqueue: 未知档位 %q（可用 asynq|db|off）", want)
	}

	envAddr := strings.TrimSpace(os.Getenv(EnvAddr))
	st := &state{log: zl, redis: redisOptFrom(cfg, want == "asynq"), stats: &stats{}, driver: DriverDB}

	switch want {
	case "off":
		st.driver, st.reason = DriverOff, "显式指定 off：任务在调用方 goroutine 内同步执行"
	case "db":
		st.driver, st.reason = DriverDB, "显式指定 db：走框架 core/job 数据库队列"
	case "asynq":
		// 显式要求 asynq：地址哪儿都没给时退回 127.0.0.1:6379（redisOptFrom 里做的），
		// 但探测不过仍然降级——连不上的 Redis 不该阻止启动。
		if reason := probeAsynq(st.redis); reason != "" {
			degrade(st, "显式指定 asynq，但探测未通过，已降级到框架数据库队列："+reason, zl)
		} else {
			st.driver, st.reason = DriverAsynq, "显式指定 asynq 且探测通过：走 asynq"
			st.client = asynq.NewClient(st.redis)
		}
	default: // 自动
		candidate, why := asynqCandidate(cfg, envAddr)
		if !candidate {
			st.driver, st.reason = DriverDB, why
			zl.Info("bizqueue: asynq 不在候选内", zap.String("reason", why))
			break
		}
		reason := probeAsynq(st.redis) // 只探一次：探两遍就是往 Redis 塞两个探测任务
		if reason != "" {
			degrade(st, "Redis 探测未通过，已降级到框架数据库队列："+reason, zl)
			break
		}
		st.driver, st.reason = DriverAsynq, "cache.driver=redis 且探测通过：走 asynq"
		st.client = asynq.NewClient(st.redis)
	}

	// 重复 Setup（配置写错后重建、测试）要把上一个客户端关掉；worker 由 Shutdown 负责。
	old := current.replace(st)
	if old != nil && old.client != nil && old.client != st.client {
		_ = old.client.Close()
	}
	return st.driver, nil
}

// degrade 记录降级并置档位为 db。探测只跑一次，结果复用，别在这里探两遍。
func degrade(st *state, reason string, zl *zap.Logger) {
	st.driver, st.reason = DriverDB, reason
	zl.Warn("bizqueue: degraded to db queue", zap.String("reason", reason))
}

// asynqCandidate 判断自动档下要不要去探 Redis。规矩：cache.driver=redis 才可能用 asynq，
// 或者运维显式给了 NEXADMIN_BIZ_ASYNQ_ADDR。
func asynqCandidate(cfg Config, envAddr string) (bool, string) {
	if envAddr != "" {
		return true, ""
	}
	if strings.EqualFold(strings.TrimSpace(cfg.CacheDriver), "redis") {
		if strings.TrimSpace(cfg.RedisAddr) == "" {
			return false, "cache.driver=redis 但没有 cache.addr，且未设置 " + EnvAddr + "：按数据库队列处理"
		}
		return true, ""
	}
	return false, "cache.driver=" + orDefault(strings.TrimSpace(cfg.CacheDriver), "memory") +
		"（未配置 Redis）：按数据库队列处理，需要 asynq 请设 cache.driver=redis 或 " + EnvAddr
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// redisOptFrom 组装 Redis 连接参数。环境变量覆盖配置，DB 序号独立于框架缓存。
// 地址兜底到 fallbackAddr 只可能发生在 explicitAsynq 的路径上：
// 自动档压根不会走到这里猜 6379（见 asynqCandidate）。
func redisOptFrom(cfg Config, explicitAsynq bool) asynq.RedisClientOpt {
	opt := asynq.RedisClientOpt{Addr: strings.TrimSpace(cfg.RedisAddr), Password: strings.TrimSpace(cfg.RedisPassword), DB: defaultRedisDB}
	if v := strings.TrimSpace(os.Getenv(EnvAddr)); v != "" {
		opt.Addr = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvPassword)); v != "" {
		opt.Password = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvDB)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			opt.DB = n
		}
	}
	if opt.Addr == "" && explicitAsynq {
		opt.Addr = fallbackAddr
	}
	return opt
}

// DriverNow 返回当前档位。没有 Setup 过时返回 db（框架默认队列）。
func DriverNow() Driver {
	if st := current.snapshot(); st != nil {
		return st.loadDriver()
	}
	return DriverDB
}

// Reason 返回档位判定结果的人话说明（状态接口与日志用）。
func Reason() string {
	if st := current.snapshot(); st != nil {
		return st.loadReason()
	}
	return "尚未初始化，按 db 档处理"
}

// SupportsDelay 报告当前档位能不能真的延时。db 档没有 scheduled_at 列，
// 只能立即入队，这一点必须让调用方查得到，而不是悄悄吞掉选项。
func SupportsDelay() bool { return DriverNow() == DriverAsynq }

// QueueName 归一化队列名；未知名字按 Normal 处理（不因此拒绝派发）。
func QueueName(q string) string {
	switch strings.ToLower(strings.TrimSpace(q)) {
	case "critical", QueueCritical:
		return QueueCritical
	case "low", QueueLow:
		return QueueLow
	default:
		return QueueNormal
	}
}

// QueueWeights 返回队列名到权重的配置（状态接口与测试核对用）。
func QueueWeights() map[string]int {
	return map[string]int{QueueCritical: ConcurrencyCritical, QueueNormal: ConcurrencyNormal, QueueLow: ConcurrencyLow}
}

func (o Options) maxRetry() int {
	if o.MaxRetry <= 0 {
		return DefaultMaxRetry
	}
	return o.MaxRetry
}

func (o Options) deadline() time.Duration {
	if o.Timeout <= 0 {
		return DefaultDeadline
	}
	return o.Timeout
}

func (o Options) dedupeTTL() time.Duration {
	if o.DedupeTTL > 0 {
		return o.DedupeTTL
	}
	return DefaultDedupeTTL
}

// ---- 派发 ----

// Dispatch 派发一个任务。payload 会被序列化成 JSON，所以别放不可序列化的值，
// 也别放令牌/密码——框架的 core/job 会对参数键名做敏感词检查，这一层沿用同样的要求。
//
// 失败处理：asynq 入队失败 / db 队列不可用（任务管理器没起来、ctx 没有租户、超过每用户在途上限）
// 都不会把错误扔回业务链路，而是就地同步执行处理器，返回的是处理器本身的结果。
// 这是「核心链路不得依赖 Redis」的兑现方式：任务不丢，最坏是变慢，不是报错。
// 真正的编程错误（任务类型没注册、载荷不可序列化）照旧返回错误，那种情况必须炸。
func Dispatch(ctx context.Context, taskType string, payload any, opts Options) error {
	if strings.TrimSpace(taskType) == "" {
		return fmt.Errorf("%w: 任务类型不能为空", ErrUnknownTask)
	}
	if _, ok := lookupHandler(taskType); !ok {
		return fmt.Errorf("%w: %q", ErrUnknownTask, taskType)
	}
	raw, err := marshalPayload(payload)
	if err != nil {
		return err
	}
	current.statsNow().Dispatched.Add(1)

	if opts.DedupeKey != "" {
		ok, derr := acquireDedupe(ctx, opts.DedupeKey, opts.dedupeTTL())
		if derr != nil {
			// 幂等存储本身出问题：宁可重复执行也不丢任务，但要说出来。
			current.logger().Warn("bizqueue: 幂等键存储不可用，本次按未去重处理",
				zap.String("task", taskType), zap.String("key", opts.DedupeKey), zap.Error(derr))
		} else if !ok {
			current.statsNow().Deduplicated.Add(1)
			current.logger().Debug("bizqueue: 同键任务已在途中，丢弃本次派发",
				zap.String("task", taskType), zap.String("key", opts.DedupeKey))
			return nil
		}
	}

	switch DriverNow() {
	case DriverOff:
		err = runHandler(ctx, taskType, raw)
		releaseAfterFailure(ctx, opts, err)
		return err
	case DriverAsynq:
		if aerr := dispatchAsynq(ctx, taskType, raw, opts); aerr != nil {
			current.logger().Warn("bizqueue: asynq 派发失败，改为数据库队列/同步执行",
				zap.String("task", taskType), zap.Error(aerr))
			return dispatchFallback(ctx, taskType, raw, opts, aerr)
		}
		return nil
	default:
		if derr := dispatchDB(ctx, taskType, raw, opts); derr != nil {
			return dispatchFallback(ctx, taskType, raw, opts, derr)
		}
		return nil
	}
}

// dispatchFallback 是队列受理不了时的出口：就地同步执行，绝不把 Redis 的毛病带回业务链路。
func dispatchFallback(ctx context.Context, taskType string, raw json.RawMessage, opts Options, cause error) error {
	current.statsNow().Fallbacks.Add(1)
	if opts.Delay > 0 && !SupportsDelay() {
		current.logger().Warn("bizqueue: 当前档位不支持延时，立即同步执行", zap.Duration("delay", opts.Delay))
	}
	current.logger().Debug("bizqueue: 就地同步执行任务", zap.String("task", taskType), zap.Error(cause))
	err := runHandler(ctx, taskType, raw)
	releaseAfterFailure(ctx, opts, err)
	return err
}

func marshalPayload(payload any) (json.RawMessage, error) {
	if payload == nil {
		return json.RawMessage("{}"), nil
	}
	if raw, ok := payload.([]byte); ok { // 已经序列化好的 JSON 直接透传
		if len(raw) == 0 {
			return json.RawMessage("{}"), nil
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("%w: 传入的 []byte 不是合法 JSON", ErrPayload)
		}
		return json.RawMessage(raw), nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPayload, err)
	}
	if string(raw) == "null" {
		return json.RawMessage("{}"), nil
	}
	return raw, nil
}

// envelope 是 asynq 档的线格式：把租户与幂等键随载荷一起带过去。
// 框架的 core/job 不需要租户字段，因为它把 tenant_id 存在 sys_job 行上、执行时由 worker 还原。
type envelope struct {
	Tenant  string          `json:"tenant,omitempty"`
	Dedupe  string          `json:"dedupe,omitempty"`
	Payload json.RawMessage `json:"payload"`
}

// dispatchAsynq 入队到 Redis。
func dispatchAsynq(ctx context.Context, taskType string, raw []byte, opts Options) error {
	st := current.snapshot()
	if st == nil || st.loadDriver() != DriverAsynq {
		return fmt.Errorf("%w: 当前档位不是 asynq", ErrQueueUnavailable)
	}
	cli := st.loadClient()
	if cli == nil {
		return fmt.Errorf("%w: asynq 客户端不可用", ErrQueueUnavailable)
	}
	env, err := json.Marshal(envelope{Tenant: tenantIDString(ctx), Dedupe: opts.DedupeKey, Payload: raw})
	if err != nil {
		return fmt.Errorf("bizqueue: 组装任务信封失败: %w", err)
	}
	asynqOpts := []asynq.Option{
		asynq.Queue(QueueName(opts.Queue)),
		asynq.MaxRetry(opts.maxRetry()),
		asynq.Timeout(opts.deadline()),
	}
	if opts.Delay > 0 {
		asynqOpts = append(asynqOpts, asynq.ProcessIn(opts.Delay))
	}
	if opts.DedupeKey != "" {
		// 进程内的幂等键挡不住别的实例，这里再要一道 asynq 的唯一锁：
		// 唯一性按「任务类型 + 载荷 + 队列」算，幂等键就在载荷里，所以同键同载荷只有一条。
		asynqOpts = append(asynqOpts, asynq.Unique(dedupeLockTTL(opts.dedupeTTL())))
	}
	info, err := cli.EnqueueContext(ctx, asynq.NewTask(taskType, env), asynqOpts...)
	if err != nil {
		if errors.Is(err, asynq.ErrDuplicateTask) {
			current.statsNow().Deduplicated.Add(1)
			return nil
		}
		return fmt.Errorf("bizqueue: 入队失败: %w", err)
	}
	// 入队成功要说得出「进的是哪个队列、Redis 给了什么任务号」：
	// 这是这一档唯一的外部凭据，出问题时就靠它对账。「连得上 Redis」不算证据。
	st.log.Info("bizqueue: 任务已入队",
		zap.String("type", taskType),
		zap.String("queue", QueueName(opts.Queue)),
		zap.String("taskId", info.ID),
		zap.Duration("delay", opts.Delay))
	current.statsNow().Enqueued.Add(1)
	return nil
}

// dedupeLockTTL 把幂等窗口换算成 asynq 唯一锁的存活期（它要求 >= 1s，上限按天收）。
func dedupeLockTTL(ttl time.Duration) time.Duration {
	if ttl < time.Second {
		return time.Second
	}
	if ttl > 24*time.Hour {
		return 24 * time.Hour
	}
	return ttl
}

// runHandler 在当前 goroutine 里执行处理器（off 档、降级路径，以及 asynq worker 的共用出口）。
// 处理器 panic 在这里兜住：同步路径就在 HTTP 请求里，别把进程带下去。
func runHandler(ctx context.Context, taskType string, raw json.RawMessage) (err error) {
	h, ok := lookupHandler(taskType)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownTask, taskType)
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("bizqueue: 处理器 panic: %v", r)
			current.logger().Error("bizqueue: handler panic", zap.String("task", taskType), zap.Any("panic", r))
		}
	}()
	err = h(ctx, raw)
	if err != nil {
		current.statsNow().Failed.Add(1)
	} else {
		current.statsNow().Executed.Add(1)
	}
	return err
}

// actorID 取当前登录用户作为任务属主；异步上下文里没有登录态时记 0，
// 任务仍属当前租户，只是不出现在某个人的「导出中心」列表里。
func actorID(ctx context.Context) idgen.ID {
	if cl := auth.ClaimsFromContext(ctx); cl != nil {
		return cl.UserID
	}
	return 0
}

func tenantIDString(ctx context.Context) string {
	if id, ok := tenant.From(ctx); ok {
		return id.String()
	}
	return ""
}

// tenantID 取上下文里的租户；没有时 ok=false。
func tenantID(ctx context.Context) (idgen.ID, bool) { return tenant.From(ctx) }

// withTenant 把租户放回上下文（asynq worker 还原用）。
func withTenant(ctx context.Context, id idgen.ID) context.Context { return tenant.With(ctx, id) }
