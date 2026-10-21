package expense

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	"nextorder--git/internal/pkg/docflow"
	logmod "nextorder--git/modules/log"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "expense" }

// Seed 在初始化向导 / init 阶段种入菜单，幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/expenses", core.Perm("expense:list"), h.List)
	r.GET("/expenses/:id", core.Perm("expense:list"), h.Get)
	r.POST("/expenses", core.Perm("expense:edit"), audit("费用单", "create"), h.Create)
	r.PUT("/expenses/:id", core.Perm("expense:edit"), audit("费用单", "update"), h.Update)
	r.DELETE("/expenses/:id", core.Perm("expense:delete"), audit("费用单", "delete"), h.Delete)

	act := func(path string, action docflow.Action) {
		r.POST("/expenses/:id/"+path, core.Perm("expense:"+string(action)),
			middleware.RateLimit(d.Cache, d.Log, "expense-"+path, middleware.ByUser(), 60, time.Minute),
			audit("费用单", string(action)), h.Act(action))
	}
	act("submit", docflow.ActionSubmit)
	act("approve", docflow.ActionApprove)
	act("reject", docflow.ActionReject)
	act("unapprove", docflow.ActionUnapprove)
	act("void", docflow.ActionVoid)
}

// audit 在「请求时」取 logmod.Default()，因为业务模块的 init 早于内置日志模块。
func audit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}
