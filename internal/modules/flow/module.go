package flow

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	logmod "nextorder--git/modules/log"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "flow" }

// 建表不用写代码：migrations/business/<引擎>/013_flow.sql 由框架迁移运行器在启动时执行。

// Seed 种入菜单与按钮权限（setup.Seeder），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// audit 在「请求时」取 logmod.Default()：业务模块的 init 早于内置模块，注册阶段拿到的还是 nil。
func audit(typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware("flow", typ)(c)
			return
		}
		c.Next()
	}
}

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	h := NewHandler(svc)

	// 流程定义
	r.GET("/flows", core.Perm("flow:list"), h.FlowList)
	r.GET("/flows/:id", core.Perm("flow:list"), h.FlowGet)
	r.POST("/flows", core.Perm("flow:edit"), audit("create"), h.FlowCreate)
	r.PUT("/flows/:id", core.Perm("flow:edit"), audit("update"), h.FlowUpdate)
	r.DELETE("/flows/:id", core.Perm("flow:delete"), audit("delete"), h.FlowDelete)

	g := r.Group("/flow")
	g.GET("/doc-types", core.Perm("flow:list"), h.FlowDocTypes)
	// 只读：其它泳道靠它决定「这张单要不要走审批」，没有配置时单据可以直接审核
	g.GET("/required", core.Perm("flow:list"), h.Required)

	// 提交与裁决：动作各一个权限码；裁决再加按用户限流，防止脚本把待办连点穿
	g.POST("/submit", core.Perm("flow:submit"), audit("submit"), h.Submit)
	g.POST("/tasks/:id/decide",
		core.Perm("flow:approve"),
		middleware.RateLimit(d.Cache, d.Log, "flow:decide", middleware.ByUser(), 60, time.Minute),
		audit("decide"), h.Decide)
	g.POST("/tasks/:id/transfer",
		core.Perm("flow:transfer"),
		middleware.RateLimit(d.Cache, d.Log, "flow:transfer", middleware.ByUser(), 60, time.Minute),
		audit("transfer"), h.Transfer)
	g.POST("/tasks/:id/add-sign",
		core.Perm("flow:add_sign"),
		middleware.RateLimit(d.Cache, d.Log, "flow:add-sign", middleware.ByUser(), 60, time.Minute),
		audit("add_sign"), h.AddSign)
	g.POST("/docs/:docType/:docId/withdraw",
		core.Perm("flow:withdraw"),
		middleware.RateLimit(d.Cache, d.Log, "flow:withdraw", middleware.ByUser(), 30, time.Minute),
		audit("withdraw"), h.Withdraw)

	// 待办、我发起的、审批轨迹
	g.GET("/tasks", core.Perm("flow:list"), h.MyTasks)
	g.GET("/tasks/all", core.Perm("flow:all"), h.MyTasks)
	g.GET("/docs", core.Perm("flow:list"), h.MyDocs)
	g.GET("/trace/:id", core.Perm("flow:list"), h.Trace)
}
