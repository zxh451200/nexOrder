// Package report 是进销存的报表模块（P8）：
// 保存的报表定义（biz_report）+ 白名单数据集的聚合运行 + 异步 xlsx 导出。
//
// 为什么报表要单独一个模块，而不是每个业务模块各出一张报表：
// 报表要跨销售 / 采购 / 库存 / 往来取数，而业务模块之间禁止互相 import（并行泳道会互相覆盖）。
// 这里的做法是只读 biz_ 表，取数口径由 internal/pkg/reportset 的注册表白名单限定 ——
// 用户能配置的只有注册名，最终进 SQL 的标识符永远是代码字面量。
//
// 三条正确性底线（改动本包前先读懂）：
//  1. 列名白名单是唯一可守的注入边界：未注册的维度 / 度量 / 过滤列一律 400，不做「清洗后放行」。
//  2. 先按数据范围裁剪，再聚合：范围条件进 WHERE，所以无权单据不会进合计。
//  3. 金额是分、数量是 1e-3、单价是 1e-4，全程整数运算；换算只在展示层做。
package report

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/auth"
	"nextorder--git/core/job"
	"nextorder--git/core/middleware"
	logmod "nextorder--git/modules/log"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "report" }

// Seed 种入菜单与按钮权限（setup.Seeder），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// audit 把写操作挂上审计日志。
//
// 为什么不是直接写 logmod.Default().Middleware(...)：业务模块的 init() 早于内置 log 模块，
// 注册路由的那一刻 Default() 还是 nil，当场取就把中间件永久定成了空操作。
// 这里包一层，请求时才取；log 模块被停用（disabled_modules）也只是不记日志，不会 500。
func audit(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware("report", action)(c)
			return
		}
		c.Next()
	}
}

// Register 注册报表接口。
//
// 编码（biz_report.code）是这套接口的业务键：/reports/:code/... 一律按编码定位，
// 前端与外部调用方都能用「人写的名字」直接访问一张报表，不必先查一次雪花 ID。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)

	for _, p := range []string{perm("list"), perm("edit"), perm("delete"), perm("run")} {
		auth.RegisterPerm(p)
	}

	// 运行是聚合查询，最容易被刷屏（自动刷新、脚本轮询），按用户限流。
	throttle := middleware.RateLimit(d.Cache, d.Log, "report-run", middleware.ByUser(), 30, time.Minute)

	r.GET("/report-datasets", core.Perm(perm("list")), h.Catalogs)

	r.GET("/reports", core.Perm(perm("list")), h.List)
	r.GET("/reports/:code", core.Perm(perm("list")), h.Get)
	r.POST("/reports", core.Perm(perm("edit")), audit("create"), h.Save)
	r.PUT("/reports/:code", core.Perm(perm("edit")), audit("update"), h.Save)
	r.DELETE("/reports/:code", core.Perm(perm("delete")), audit("delete"), h.Delete)
	r.DELETE("/reports", core.Perm(perm("delete")), audit("delete"), h.Delete)

	r.POST("/reports/:code/run", core.Perm(perm("run")), throttle, h.Run)
	// 导出不写审计：任务本身在导出中心可查（谁提交的、什么时候、参数是什么），
	// 而这一跳只是往 sys_job 里插一行，真正的取数发生在 worker 里。
	r.POST("/reports/:code/export", core.Perm(perm("run")), h.Export)

	// 异步导出处理器（core/job 的注册表是进程级的，一行注册；提交走 exportcenter 的形状）。
	job.Register(JobTypeExport, h.ExportJob)
}
