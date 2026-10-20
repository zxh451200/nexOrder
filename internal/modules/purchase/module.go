package purchase

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	"nextorder--git/internal/pkg/docflow"
	logmod "nextorder--git/modules/log"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "purchase" }

// 建表不用写代码：migrations/business/<引擎>/010_purchase.sql 由框架迁移运行器在启动时自动执行。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// perm 拼动作权限码（purchase:submit 之类），字面量只在 docflow 一处定义。
func perm(suffix string) string { return docflow.PermFor("purchase", suffix) }

// audit 把写操作挂上审计日志。
//
// 为什么不是直接写 logmod.Default().Middleware(...)：业务模块的 init() 早于内置 log 模块，
// 注册路由的那一刻 Default() 还是 nil，当场取就把中间件永久定成了空操作；
// 这里包一层，请求时才取，log 模块被停用（disabled_modules）也只是不记日志，不会 500。
func audit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}

// Register 注册路由。
//
// 路径有两个基名：/purchases 是生成器骨架的形状（前端 api.ts 与既有 mock 都用它），
// 任务书里的 /purchase/:id/<动作> 也一并挂上，同一 handler、同一权限码，不是两套行为。
// 动作路由的权限码逐个不同（docflow 的每个动作各有后缀）：反审核与红冲的危险程度
// 和改备注完全不是一档，用一个 edit 兜住就等于没有审批。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)

	// 提交/审核是「点一下刷屏」最容易发生的地方，按用户限流。
	throttle := middleware.RateLimit(d.Cache, d.Log, "biz-submit", middleware.ByUser(), 30, time.Minute)

	for _, base := range []string{"/purchases", "/purchase"} {
		r.GET(base, core.Perm(perm("list")), h.List)
		r.GET(base+"/:id", core.Perm(perm("list")), h.Get)
		r.POST(base, core.Perm(perm("edit")), audit("purchase", "create"), h.Create)
		r.PUT(base+"/:id", core.Perm(perm("edit")), audit("purchase", "update"), h.Update)
		r.DELETE(base+"/:id", core.Perm(perm("delete")), audit("purchase", "delete"), h.Delete)
		r.DELETE(base, core.Perm(perm("delete")), audit("purchase", "delete"), h.DeleteBatch)

		// 退货：从原单生成退货单，权限独立（purchase:return）。
		r.POST(base+"/:id/returns", core.Perm(perm("return")), audit("purchase", "return"), h.CreateReturn)
		r.GET(base+"/:id/returns", core.Perm(perm("list")), h.Returns)

		// 状态动作。finish 也在矩阵里（已审核 -> 已完成），一并挂出，
		// 否则单据永远停在 approved，状态机少一条出口。
		for _, name := range []string{"submit", "approve", "reject", "unapprove", "void", "reverse", "finish"} {
			code := perm(name)
			chain := []gin.HandlerFunc{core.Perm(code), audit("purchase", name), h.Action(name)}
			if name == "submit" || name == "approve" {
				chain = append([]gin.HandlerFunc{throttle}, chain...)
			}
			r.POST(base+"/:id/"+name, chain...)
		}
	}

	// 最近成交价：录单时带出「这个供应商上次卖给我们的价格」。
	r.GET("/purchases/price-hint", core.Perm(perm("list")), h.PriceHint)

	// 退货单全局列表：原单详情之外再给一个查询入口。
	r.GET("/purchase-returns", core.Perm(perm("list")), h.ListReturns)

	// 退货单的状态动作（与销售侧对称）。少了这一段，退货单永远停在 draft，
	// 而库存只认已生效单据做上游，「采购退货 → 退货出库」就断在这里。
	for _, name := range []string{"submit", "approve", "reject", "unapprove", "void", "reverse"} {
		code := perm(name)
		chain := []gin.HandlerFunc{core.Perm(code), audit("purchase", "return:"+name), h.ReturnAction(name)}
		if name == "submit" || name == "approve" {
			chain = append([]gin.HandlerFunc{throttle}, chain...)
		}
		r.POST("/purchase-returns/:id/"+name, chain...)
	}
}
