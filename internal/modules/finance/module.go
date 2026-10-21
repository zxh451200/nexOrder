package finance

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	"nextorder--git/internal/pkg/docflow"
	logmod "nextorder--git/modules/log"
)

// 需要审计的写操作：钱动过的地方都要留痕。
var auditedActions = []docflow.Action{
	docflow.ActionSubmit, docflow.ActionApprove, docflow.ActionReject,
	docflow.ActionUnapprove, docflow.ActionVoid, docflow.ActionReverse,
}

// audit 在「请求时」取 logmod.Default()，不在注册时取：
// 业务模块的 init 早于内置模块，注册阶段拿到的还是 nil。
// 日志模块被停用时 Default() 为 nil，这时候放行请求而不是把整条路由打挂。
func audit(module, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(module, typ)(c)
			return
		}
		c.Next()
	}
}

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "finance" }

// 建表不用写代码：migrations/business/<引擎>/008_settlement.sql + 012_finance.sql 由框架迁移运行器在启动时执行。

// Seed 种入菜单与按钮权限（setup.Seeder），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)

	g := r.Group("/finance")

	// 账单
	g.GET("/bills", core.Perm("finance:list"), h.BillList)
	// 生成账单的退货候选单：退货单在销售/采购模块没有全局列表接口，由财务出一份只读候选。
	g.GET("/source-docs", core.Perm("finance:edit"), h.SourceDocs)
	g.GET("/bills/:id", core.Perm("finance:list"), h.BillGet)
	g.POST("/bills", core.Perm("finance:edit"), audit("finance", "create"), h.BillCreate)
	g.PUT("/bills/:id", core.Perm("finance:edit"), audit("finance", "update"), h.BillUpdate)
	g.DELETE("/bills/:id", core.Perm("finance:delete"), audit("finance", "delete"), h.BillDelete)
	g.DELETE("/bills", core.Perm("finance:delete"), audit("finance", "delete"), h.BillDeleteBatch)
	g.POST("/bills/generate", core.Perm("finance:edit"), audit("finance", "generate"), h.BillGenerate)

	// 收付款
	g.GET("/payments", core.Perm("finance:payment"), h.PaymentList)
	g.GET("/payments/:id", core.Perm("finance:payment"), h.PaymentGet)
	g.POST("/payments", core.Perm("finance:edit"), audit("finance", "create"), h.PaymentCreate)
	g.PUT("/payments/:id", core.Perm("finance:edit"), audit("finance", "update"), h.PaymentUpdate)
	g.DELETE("/payments/:id", core.Perm("finance:delete"), audit("finance", "delete"), h.PaymentDelete)
	g.DELETE("/payments", core.Perm("finance:delete"), audit("finance", "delete"), h.PaymentDeleteBatch)

	// 核销：单独一个权限码，核销与改单不是一回事
	g.GET("/settles", core.Perm("finance:settle"), h.SettleList)
	g.POST("/settles", core.Perm("finance:settle"), audit("finance", "settle"), h.SettleCreate)
	g.POST("/settles/:id/reverse", core.Perm("finance:settle"), audit("finance", "settle_reverse"), h.SettleReverse)

	// 账龄与对账单
	g.GET("/aging", core.Perm("finance:aging"), h.Aging)
	g.GET("/aging/alerts", core.Perm("finance:aging"), h.AgingAlerts)
	g.GET("/statement", core.Perm("finance:statement"), h.Statement)

	// 期末结账：close / reopen 各自一个权限码，reopen 是危险动作，另加限流与审计
	g.GET("/periods", core.Perm("finance:period"), h.PeriodList)
	// 当前开账期间：任何登录用户可读（只返回一个月份），单据页据此提示录单日期是否落在开账期间。
	g.GET("/periods/current", h.PeriodCurrent)
	g.POST("/periods/:period/close", core.Perm("finance:close"), audit("finance", "close"), h.PeriodClose)
	g.POST("/periods/:period/reopen",
		core.Perm("finance:reopen"),
		middleware.RateLimit(d.Cache, d.Log, "finance:reopen", middleware.ByUser(), 5, time.Minute),
		audit("finance", "reopen"),
		h.PeriodReopen)

	// 单据状态动作：每个动作一条路由，权限码来自 docflow 的矩阵（finance:approve 等），
	// 这样一个动作只有一个主人，前端拿到的 actions 与后端放行的是同一份表。
	for _, kind := range []struct {
		path string
		fn   func(*gin.Context, docflow.Action)
	}{
		{"/bills", h.doBillAction},
		{"/payments", h.doPaymentAction},
	} {
		for _, a := range auditedActions {
			action := a
			g.POST(kind.path+"/:id/"+string(action),
				core.Perm(docflow.PermFor("finance", string(action))),
				audit("finance", string(action)),
				func(c *gin.Context) { kind.fn(c, action) })
		}
	}
}

// doBillAction / doPaymentAction 是显式动作路由的落点：路径里的 :action 已经被路由本身决定，
// 不再从请求里读动作名，避免「路径写 approve、参数传 reject」这种自相矛盾的请求。
func (h *Handler) doBillAction(c *gin.Context, action docflow.Action) {
	h.docAction(c, "bill", action)
}

func (h *Handler) doPaymentAction(c *gin.Context, action docflow.Action) {
	h.docAction(c, "payment", action)
}

// knownAction 只保留状态机里真实存在的动作（finish 不在财务单据的业务口径内，但矩阵允许，故不拦）。
func knownAction(a docflow.Action) bool {
	for _, k := range append([]docflow.Action{docflow.ActionFinish}, auditedActions...) {
		if k == a {
			return true
		}
	}
	return false
}
