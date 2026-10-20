// Package bizalerts 是进销存的「到期提醒」：库存批次临期与账单逾期。
//
// 为什么单独成模块而不是塞进 stock/finance：这两个扫描要跨模块读表，
// 而业务模块之间不允许互相 import。提醒只依赖已经冻结的表结构（biz_batch / biz_bill / sys_notice），
// 由队列按租户派发，写进框架的通知中心（sys_notice），用户在小铃铛里看到。
//
// 为什么走 bizqueue：扫描是后台副作用，不该占请求线程；Redis 档由 asynq 延时/重试，
// 无 Redis 时 bizqueue 自动降级为就地同步执行（见 Dispatch 的 off/db 分支），功能不丢。
package bizalerts

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"nextorder--git/core"
	"nextorder--git/internal/pkg/bizqueue"
)

func init() { core.RegisterBuiltin(module{}) }

// 任务类型。前缀用 biz.，与框架任务（print_batch/report.export/user.export）区分开。
const (
	TaskExpiryScan = "biz.expiry.scan"
	TaskAgingScan  = "biz.aging.scan"
	TaskStockScan  = "biz.stock.scan"
)

type module struct{}

func (module) Name() string { return "bizalerts" }

// Register 注册两个队列处理器，并起一个后台调度器：
// 启动 20 秒后先扫一遍（等迁移与队列就绪），之后每 6 小时一次。
// 调度器自己不做业务查询，只按租户派发任务——单次扫描失败会被队列重试，不会拖死调度循环。
func (module) Register(_ *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	bizqueue.RegisterHandler(TaskExpiryScan, svc.ScanExpiry)
	bizqueue.RegisterHandler(TaskAgingScan, svc.ScanAging)
	bizqueue.RegisterHandler(TaskStockScan, svc.ScanStock)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(20 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				dispatchAll(ctx, svc, d)
				timer.Reset(6 * time.Hour)
			}
		}
	}()
	d.OnClose(func() {
		cancel()
		<-done
	})
}

// dispatchAll 按租户派发两类扫描。派发幂等键带上「今天」，
// 多实例或多轮调度撞在一起时当天只会产生一份任务；真正的去重由扫描自身的「当日同标题」再兜一层。
func dispatchAll(ctx context.Context, svc *Service, d *core.Deps) {
	tenants, err := svc.Tenants(ctx)
	if err != nil {
		if d.Log != nil {
			d.Log.Warn("bizalerts: 取租户列表失败，本轮跳过: " + err.Error())
		}
		return
	}
	day := time.Now().UTC().Format("20060102")
	for _, tid := range tenants {
		tctx := tenantCtx(ctx, tid)
		for _, typ := range []string{TaskExpiryScan, TaskAgingScan, TaskStockScan} {
			err := bizqueue.Dispatch(tctx, typ, scanPayload{TenantID: tid}, bizqueue.Options{
				Queue:     bizqueue.QueueLow,
				DedupeKey: typ + ":" + itoa(tid) + ":" + day,
				DedupeTTL: 20 * time.Hour,
			})
			if err != nil && d.Log != nil {
				d.Log.Warn("bizalerts: 派发失败 " + typ + ": " + err.Error())
			}
		}
	}
}
