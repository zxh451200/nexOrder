// Package bizqueue 把 internal/pkg/bizqueue 接进框架：决定档位、起 worker、优雅退出、给一个状态接口。
//
// 本模块不注册任何业务任务，只提供机制；业务模块在自己的 Register 里
// bizqueue.RegisterHandler("类型", 处理器)，派发用 bizqueue.Dispatch。
//
// 启停照 modules/exportcenter/module.go 的先例：Register 里起 goroutine，d.OnClose 里收尾，
// 不改 cmd/server/main.go。
package bizqueue

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"nextorder--git/core"
	"nextorder--git/core/cache"
	"nextorder--git/core/response"
	bizq "nextorder--git/internal/pkg/bizqueue"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "bizqueue" }

// Register 建立档位并启动 worker。任何一步失败都只降级、不返回错误：
// 没有 Redis 的部署必须能照常起来，这是这层存在的前提。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	// Driver 留空：bizqueue.Setup 自己按 NEXADMIN_BIZQUEUE_DRIVER > cache.driver 探测。
	cfg := bizq.Config{
		CacheDriver:   d.Config.Cache.Driver,
		RedisAddr:     d.Config.Cache.Addr,
		RedisPassword: d.Config.Cache.Password,
		Dedupe:        cacheDedupe{c: d.Cache}, // 幂等键走框架缓存：redis 时跨实例，memory 时本进程
	}
	driver, err := bizq.Setup(cfg, d.Log)
	if err != nil {
		// 档位名写错：明确落日志后按数据库队列继续，不让一个拼写错误阻止启动。
		d.Log.Error("bizqueue: 档位配置有误，按 db 档继续", zap.Error(err))
		cfg.Driver = string(bizq.DriverDB)
		cfg.CacheDriver, cfg.RedisAddr, cfg.RedisPassword = "", "", "" // 别再探一次 Redis
		if _, e := bizq.Setup(cfg, d.Log); e != nil {
			d.Log.Error("bizqueue: 降级也失败了", zap.Error(e))
		}
	}

	if driver == bizq.DriverAsynq {
		if e := bizq.StartWorker(0); e != nil {
			d.Log.Error("bizqueue: asynq worker 启动失败，本进程改为数据库队列", zap.Error(e))
			// StartWorker 内部已经把档位摘到 db；这里只补一句人话，别重复 Setup 把状态打回 asynq。
		}
	}
	if d.OnClose != nil {
		d.OnClose(func() {
			// bizqueue.Shutdown 只调 asynq 的 Shutdown，绝不 join Run：
			// Windows 上 Run 里的 waitForSignals 等的是 SIGTERM，永远等不到（实测）。
			if e := bizq.Shutdown(); e != nil {
				d.Log.Warn("bizqueue: 关闭 worker 出错", zap.Error(e))
			}
		})
	}
	st := bizq.CurrentStatus()
	d.Log.Info("bizqueue: queue adapter ready",
		zap.String("driver", string(st.Driver)),
		zap.String("reason", st.Reason),
		zap.String("dedupe", st.Dedupe))

	// 状态接口只给超管：里面是档位、队列名与已注册任务类型，属运维信息，不放进业务菜单。
	d.Admin.GET("/bizqueue/status", func(c *gin.Context) { response.OK(c, bizq.CurrentStatus()) })
}

// cacheDedupe 把幂等键接到框架缓存上。
//
// 只有 Counter（memory 与 redis 都实现）才有原子的「第一次才算数」语义：
// Incr 返回 1 表示这个 key 之前不存在，正是 Acquire 要的。
// 没有 Incr 的实现就不去重——挡路比重复执行更糟。
type cacheDedupe struct{ c cache.Cache }

func (d cacheDedupe) Acquire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if d.c == nil {
		return true, nil
	}
	cnt, ok := d.c.(cache.Counter)
	if !ok {
		return true, nil
	}
	n, _, err := cnt.Incr(ctx, cache.GlobalKey(key), ttl)
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// Release 让调用方在任务失败后能重派同一个幂等键。
func (d cacheDedupe) Release(ctx context.Context, key string) error {
	if d.c == nil {
		return nil
	}
	return d.c.Del(ctx, cache.GlobalKey(key))
}
