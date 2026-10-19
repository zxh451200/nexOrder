package bizqueue

import (
	"nextorder--git/core/job"
)

// Status 是状态接口要展示的事实，不猜、不美化。
type Status struct {
	Driver        Driver         `json:"driver"`
	Reason        string         `json:"reason"`
	SupportsDelay bool           `json:"supportsDelay"`
	Queues        []string       `json:"queues"`
	QueueWeights  map[string]int `json:"queueWeights"` // asynq 档的权重，不是「每队列独占并发」
	Concurrency   int            `json:"concurrency"`  // worker 的进程级并发上限
	Handlers      []string       `json:"handlers"`
	Ready         bool           `json:"ready"`  // 这一档现在能不能受理派发
	Dedupe        string         `json:"dedupe"` // 幂等键存储：in-process / injected
	RedisAddr     string         `json:"-"`      // 不带密码，且只在运维接口里展示地址
	Stats         Stats          `json:"stats"`
}

// Stats 是累计计数，用来一眼看出「有没有在偷偷降级」。
type Stats struct {
	Dispatched   int64 `json:"dispatched"`
	Enqueued     int64 `json:"enqueued"`
	Deduplicated int64 `json:"deduplicated"`
	Fallbacks    int64 `json:"fallbacks"`
	Executed     int64 `json:"executed"`
	Failed       int64 `json:"failed"`
}

// CurrentStatus 汇总当前档位与可用处理器。
func CurrentStatus() Status {
	d := DriverNow()
	st := current.snapshot()
	s := Status{
		Driver:        d,
		Reason:        Reason(),
		SupportsDelay: d == DriverAsynq,
		Queues:        []string{QueueCritical, QueueNormal, QueueLow},
		QueueWeights:  QueueWeights(),
		Concurrency:   TotalConcurrency,
		Handlers:      HandlerNames(),
		Dedupe:        dedupeBackend(),
	}
	switch d {
	case DriverAsynq:
		s.Ready = st != nil && st.loadClient() != nil && st.loadServer() != nil
	case DriverDB:
		s.Ready = job.Default() != nil
	case DriverOff:
		s.Ready = true
	}
	if st != nil {
		s.RedisAddr = st.redis.Addr
	}
	n := current.statsNow()
	s.Stats = Stats{
		Dispatched:   n.Dispatched.Load(),
		Enqueued:     n.Enqueued.Load(),
		Deduplicated: n.Deduplicated.Load(),
		Fallbacks:    n.Fallbacks.Load(),
		Executed:     n.Executed.Load(),
		Failed:       n.Failed.Load(),
	}
	return s
}
