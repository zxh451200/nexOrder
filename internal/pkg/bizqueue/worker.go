package bizqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"nextorder--git/pkg/idgen"
)

// retryBaseDelay 是指数退避的基数：第 n 次失败后等 2^n * retryBaseDelay，上限 30min。
// 打印与导出的失败大多是「上游文件没就绪」，退避比立刻重试有用。
// 做成包级变量是为了测试能把退避压缩到几十毫秒；生产不要动。
var retryBaseDelay = 5 * time.Second

// StartWorker 启动 asynq worker（只在 asynq 档有意义，其它档直接返回 nil）。
//
// 照 modules/exportcenter 的先例：模块 Register 里建 server 并起 goroutine，用 Deps.OnClose 收尾。
//
// Windows 上的关键一点：asynq 的 Server.Run = Start + waitForSignals + Shutdown，
// 而 waitForSignals 等的是 SIGTERM/SIGINT——Windows 进程收不到 SIGTERM，
// 于是外面调 Shutdown() 之后**Run 仍然不返回**（实测 Shutdown 15ms 返回、Run 十秒都不返回）。
// 所以：Run 只在 goroutine 里跑，任何人都不要去 join 它的返回值；
// OnClose 调 Shutdown() 让处理停下来就够了，进程该退就退。
func StartWorker(concurrency int) error {
	st := current.snapshot()
	if st == nil || st.loadDriver() != DriverAsynq {
		return nil // 非 asynq 档没有 worker 可起
	}
	if concurrency <= 0 {
		concurrency = TotalConcurrency
	}

	mux := buildMux(st)
	srv := asynq.NewServer(st.redis, asynq.Config{
		Concurrency:     concurrency,
		Queues:          QueueWeights(),
		RetryDelayFunc:  retryDelay,
		ShutdownTimeout: 30 * time.Second,
		Logger:          zapLogger{log: st.log},
	})
	st.attachServer(srv)

	errc := make(chan error, 1)
	go func() { errc <- srv.Run(mux) }()

	// Run 只在配置错误或 Redis 彻底不可用时立刻返回；给它一个短窗口，别让启动卡住。
	select {
	case err := <-errc:
		if err != nil {
			degradeAfterRunExit(st, err)
			return fmt.Errorf("bizqueue: asynq worker 未能启动: %w", err)
		}
	case <-time.After(runGrace):
	}

	// 窗口之后仍然要有人看着这个 goroutine：中途退出（Redis 掉了、配置被拒）
	// 不能变成「静默死掉、Dispatch 一直往没人消费的队列里塞」。
	go func() {
		if err := <-errc; err != nil {
			degradeAfterRunExit(st, err)
		}
	}()
	st.log.Info("bizqueue: asynq worker started",
		zap.Int("concurrency", concurrency),
		zap.String("redis", fmt.Sprintf("%s/db%d", st.redis.Addr, st.redis.DB)),
		zap.Any("queues", QueueWeights()))
	return nil
}

// buildMux 建 worker 的任务路由，并把此刻已注册的任务类型全部挂上。
// 之后新注册的类型由 RegisterHandler 即时补挂（见 state.bindMuxPattern）。
func buildMux(st *state) *asynq.ServeMux {
	st.mu.Lock()
	defer st.mu.Unlock()
	mux := asynq.NewServeMux()
	st.mux = mux
	st.pattern = map[string]bool{}
	for _, typ := range HandlerNames() {
		st.pattern[typ] = true
		mux.HandleFunc(typ, handleAsynqTask)
	}
	return mux
}

// degradeAfterRunExit 在 worker 退出时把档位摘下来，之后的派发直接走 db/同步。
func degradeAfterRunExit(st *state, err error) {
	// 只有当前还是这套状态时才降级：已经 Shutdown 或重建过的，别去动新的。
	if current.snapshot() != st {
		return
	}
	reason := "asynq worker 运行中退出，已降级到框架数据库队列：" + err.Error()
	if old := st.degradeToDB(reason); old != nil {
		_ = old.Close()
	}
	st.log.Error("bizqueue: asynq worker exited", zap.Error(err))
}

// handleAsynqTask 是 asynq 侧唯一入口：还原租户，再交给业务处理器。
// 找不到处理器时返回错误，让 asynq 按重试策略处理（可能是滚动发布时 worker 先到、注册还没到）。
func handleAsynqTask(ctx context.Context, t *asynq.Task) error {
	var env envelope
	if err := json.Unmarshal(t.Payload(), &env); err != nil {
		return fmt.Errorf("bizqueue: 任务载荷解析失败: %w", err)
	}
	if env.Tenant != "" {
		if id, err := idgen.Parse(env.Tenant); err == nil && id != 0 {
			ctx = withTenant(ctx, id)
		}
	}
	return runHandler(ctx, t.Type(), env.Payload)
}

// retryDelay 是指数退避：第 n 次失败后等 2^n * retryBaseDelay，上限 30min。
func retryDelay(n int, _ error, _ *asynq.Task) time.Duration {
	const maxDelay = 30 * time.Minute
	if n < 0 {
		return retryBaseDelay
	}
	if n >= 15 { // 2^15 * base 早就超上限了，别让位移溢出成负数
		return maxDelay
	}
	d := time.Duration(1<<uint(n)) * retryBaseDelay
	if d <= 0 || d > maxDelay {
		return maxDelay
	}
	return d
}

// Shutdown 停 worker 与客户端，注册到 Deps.OnClose。
//
// 两条 Windows 相关的规矩（都有实测支撑，见 worker_test.go）：
//  1. 只调 srv.Shutdown()，绝不等待 Run 返回——Run 里的 waitForSignals 在 Windows 上收不到信号，
//     join 它就是前人踩过的死锁。
//  2. Shutdown 会等在途任务跑完（最长 asynq.Config.ShutdownTimeout=30s），
//     所以这里包一层超时：OnClose 卡住会让整个进程退不出去。
func Shutdown() error {
	st := current.replace(nil)
	if st == nil {
		return nil
	}
	if srv := st.loadServer(); srv != nil {
		done := make(chan struct{})
		go func() {
			srv.Shutdown()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(shutdownWait):
			st.log.Warn("bizqueue: asynq Shutdown 超时，放弃等待（在途任务会被留在队列里）",
				zap.Duration("waited", shutdownWait))
		}
	}
	if cli := st.loadClient(); cli != nil {
		_ = cli.Close()
	}
	return nil
}

// zapLogger 把 asynq 的日志接口接到 zap 上（它按 printf 风格回调）。
type zapLogger struct{ log *zap.Logger }

func (l zapLogger) Debug(args ...any) { l.log.Debug(asynqSprint(args...)) }
func (l zapLogger) Info(args ...any)  { l.log.Info(asynqSprint(args...)) }
func (l zapLogger) Warn(args ...any)  { l.log.Warn(asynqSprint(args...)) }
func (l zapLogger) Error(args ...any) { l.log.Error(asynqSprint(args...)) }
func (l zapLogger) Fatal(args ...any) { l.log.Error(asynqSprint(args...)) }

func asynqSprint(args ...any) string { return fmt.Sprint(args...) }
