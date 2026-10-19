package bizqueue

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// probeAsynq 判断这个 Redis 能不能真的跑 asynq。返回空串表示可用，非空是「为什么不可用」。
//
// 为什么不能只 PING：本机上就有一个反例——127.0.0.1:6379 的 Redis 3.0.504（Windows 非官方移植版）
// PING 正常、Inspector.Queues() 也能返回，但 asynq 的 Lua 脚本一律失败
// （"Wrong number of args calling Redis command From Lua script"）。
// 只看「连得上」是假绿，所以门槛是**真的入队成功**。
func probeAsynq(opt asynq.RedisClientOpt) string {
	if reason := probePingAndVersion(opt); reason != "" {
		return reason
	}
	return probeEnqueue(opt)
}

// probePingAndVersion 做两件便宜的事：连通性 + 大版本下限。
// 版本判定只是快速拒绝（省掉一次没用的入队），拿不到 INFO 时不据此拒绝，交给真入队判定。
func probePingAndVersion(opt asynq.RedisClientOpt) string {
	cli := redis.NewClient(&redis.Options{
		Addr:     opt.Addr,
		Password: opt.Password,
		DB:       opt.DB,
	})
	defer func() { _ = cli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		return fmt.Sprintf("%s 不可达: %v", opt.Addr, err)
	}
	res := cli.Info(ctx, "server")
	if err := res.Err(); err != nil {
		return "" // INFO 被代理挡住之类：不据此下结论，后面还有真入队这一关
	}
	redisVersion := infoField(res.String(), "redis_version")
	if redisVersion == "" {
		return ""
	}
	major, err := strconv.Atoi(strings.SplitN(redisVersion, ".", 2)[0])
	if err != nil {
		return ""
	}
	if major < minRedisMajor {
		return fmt.Sprintf("%s 的版本是 %s，低于 asynq 可用的下限（Redis %d.0+，Lua 脚本会直接报错）",
			opt.Addr, redisVersion, minRedisMajor)
	}
	return ""
}

func infoField(info, field string) string {
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == field {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// probeEnqueue 走一次真入队再把它删掉。这是唯一能证明「asynq 在这台 Redis 上可用」的检查。
// 探到的是「Lua 跑不通」这一类连 PING 看不出来的问题（Redis 3.0 就是这情况）。
func probeEnqueue(opt asynq.RedisClientOpt) string {
	cli := asynq.NewClient(opt)
	defer func() { _ = cli.Close() }()
	task := asynq.NewTask(probeTaskType, []byte(`{"probe":true}`))
	// MaxRetry(0) + 短超时：万一有 worker 恰好接管了这个探测队列，也只失败一次、不会反复重试。
	_, err := cli.Enqueue(task,
		asynq.Queue(QueueProbe),
		asynq.MaxRetry(0),
		asynq.Timeout(5*time.Second),
	)
	if err != nil {
		return fmt.Sprintf("%s 连得上但 asynq 无法入队: %v", opt.Addr, err)
	}
	insp := asynq.NewInspector(opt)
	defer func() { _ = insp.Close() }()
	if err := insp.DeleteQueue(QueueProbe, true); err != nil {
		// 队列没删干净不影响可用性判定，只是留了个空队列；说出来即可。
		debugf("清理探测队列 %s 失败: %v", QueueProbe, err)
	}
	return ""
}

// probeTaskType 是探测任务的名字：不注册处理器，被谁抢到都会立刻归档，不影响业务。
const probeTaskType = "bizqueue.probe"

// debugf 只在 NEXADMIN_BIZQUEUE_DEBUG 打开时输出：探测路径上的杂音不值得进正常日志。
func debugf(format string, a ...any) {
	if os.Getenv(EnvDebug) != "" {
		log.Printf("bizqueue: "+format, a...)
	}
}
