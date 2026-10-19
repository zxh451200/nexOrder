package bizqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"go.uber.org/zap"

	"nextorder--git/core/job"
)

// maxJobTypeLen 是 sys_job.type 列的长度（core/job 的 Job.Type 定义 size:64）。
const maxJobTypeLen = 64

// bridged 记哪些任务类型已经向 core/job 交过桥接处理器。
// job.Register 是全局的、进程存活期内撤不掉，所以只登记一次；重复登记没有坏处但没必要。
var bridged sync.Map // taskType -> struct{}

// ensureJobBridge 把一个 bizqueue 任务类型接到 core/job 上。
//
// 为什么必须接：core/job 的 Submit 会先查它自己的注册表（manager.go 的 handlerFor），
// 类型不在表里就直接返回 ErrUnknownType——也就是说「不接桥」的 db 档根本没法定位任务，
// 前一位作者的实现就是卡在这里：bizqueue 有自己的注册表，core/job 看不到它。
//
// 为什么可能不接：业务模块也可能自己 job.Register 了同名类型（导出类任务本来就是 job 的处理器）。
// 那种情况把任务直接交给它自己的处理器，绝不覆盖——覆盖等于把别人的任务劫持进 bizqueue。
func ensureJobBridge(taskType string) {
	if _, ok := bridged.Load(taskType); ok {
		return
	}
	if jobHasType(taskType) {
		bridged.Store(taskType, struct{}{})
		current.logger().Debug("bizqueue: 任务类型已由 core/job 注册，直接使用其处理器", zap.String("task", taskType))
		return
	}
	job.Register(taskType, jobBridge(taskType))
	bridged.Store(taskType, struct{}{})
}

// jobHasType 查 core/job 的注册表。job.Types() 是导出 API，没有「Has」，只能线性找。
func jobHasType(taskType string) bool {
	for _, t := range job.Types() {
		if t == taskType {
			return true
		}
	}
	return false
}

// jobBridge 是 db 档的执行出口：core/job 把 sys_job.params 原样交回来，租户由它的 worker 还原。
// 不产出结果文件（返回值里的 ResultFile 为空），所以不会在导出中心留下可下载的东西。
func jobBridge(taskType string) job.Handler {
	return func(ctx context.Context, j *job.Job, _ job.Report) (job.ResultFile, error) {
		raw := json.RawMessage(j.Params)
		if len(raw) == 0 {
			raw = json.RawMessage("{}")
		}
		if err := runHandler(ctx, taskType, raw); err != nil {
			return job.ResultFile{}, err
		}
		return job.ResultFile{}, nil
	}
}

// dispatchDB 回退到框架的数据库队列。任务管理器是 exportcenter 在 Register 里建的，
// 模块注册顺序不保证先后，所以这里每次请求时再取 job.Default()，不在启动时缓存。
//
// 返回 ErrQueueUnavailable 表示「这台 db 队列现在受理不了」，由 Dispatch 决定降级为同步执行；
// 返回其它错误表示受理失败但原因在数据本身（序列化、敏感词、唯一键），同样走同步执行，
// 只是日志里分得清。
func dispatchDB(ctx context.Context, taskType string, raw []byte, opts Options) error {
	m := job.Default()
	if m == nil {
		return fmt.Errorf("%w: 框架任务管理器未启用（exportcenter 已停用？），db 档无法派发 %q", ErrQueueUnavailable, taskType)
	}
	if len(taskType) > maxJobTypeLen {
		return fmt.Errorf("%w: 任务类型 %d 个字符，超过 sys_job.type 的 %d 上限", ErrQueueUnavailable, len(taskType), maxJobTypeLen)
	}
	if _, ok := tenantID(ctx); !ok {
		// Submit 要求 ctx 带租户（core/job 靠它写 tenant_id）；后台 goroutine 常常没有。
		return fmt.Errorf("%w: 上下文没有租户信息，sys_job 无法归属，%q 改为同步执行", ErrQueueUnavailable, taskType)
	}
	if opts.Delay > 0 {
		// 不假装支持：sys_job 没有 scheduled_at 列，只能立即入队。
		current.logger().Warn("bizqueue: db 档不支持延时，已立即入队",
			zap.String("task", taskType), zap.Duration("delay", opts.Delay))
	}
	ensureJobBridge(taskType)
	j, err := m.Submit(ctx, job.Submit{Type: taskType, Owner: actorID(ctx), Params: json.RawMessage(raw)})
	if err != nil {
		if errors.Is(err, job.ErrTooMany) {
			// 每用户在途上限（job.max_per_user）是为「一个人狂点导出」设的闸门，
			// 业务副作用不该被它挡死：交给调用方 goroutine 同步跑完。
			return fmt.Errorf("%w: 该用户在途任务已达上限（job.max_per_user）: %v", ErrQueueUnavailable, err)
		}
		return fmt.Errorf("bizqueue: 提交数据库队列任务失败: %w", err)
	}
	// sys_job 行号是这一档的外部凭据：出问题时可以拿它去「导出中心」或库里对账。
	current.logger().Info("bizqueue: 任务已进入数据库队列",
		zap.String("type", taskType), zap.String("jobId", j.ID.String()))
	current.statsNow().Enqueued.Add(1)
	return nil
}

// ProcessOnce 驱动一个排队中的任务并返回是否真的执行了。
// db 档走 core/job 的 RunOnce（抢占一条 queued 任务，同步跑完）；
// off 档是同步执行、本来就没有队列；asynq 档由 worker 自己消费，这里返回 false。
// 用途是测试与「立即处理一单」的运维入口。
func ProcessOnce(ctx context.Context) bool {
	if DriverNow() != DriverDB {
		return false
	}
	m := job.Default()
	if m == nil {
		return false
	}
	return m.RunOnce()
}
