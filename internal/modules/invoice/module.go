package invoice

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

// 权限码与菜单种子共用同一份常量：路由上挂的权限点，seed.go 里一定有同名 Perm，
// 由 internal/modules/perm_registry_test.go 扫描守卫。
const (
	PermList      = "invoice:list"
	PermEdit      = "invoice:edit"
	PermDelete    = "invoice:delete"
	PermSubmit    = "invoice:submit"
	PermApprove   = "invoice:approve"
	PermReject    = "invoice:reject"
	PermUnapprove = "invoice:unapprove"
	PermVoid      = "invoice:void"
	PermReverse   = "invoice:reverse"
	PermLink      = "invoice:link"
	PermIssue     = "invoice:issue"
)

type module struct{}

func (module) Name() string { return "invoice" }

// Seed 在初始化向导 / init 阶段种入菜单，幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))

	// 固定路径先于 /:id 注册，否则 Gin 会把 available-docs 当成一个发票 ID。
	r.GET("/invoices", core.Perm(PermList), h.List)
	r.GET("/invoices/available-docs", core.Perm(PermList), h.AvailableDocs)
	r.GET("/invoices/:id", core.Perm(PermList), h.Get)

	r.POST("/invoices", core.Perm(PermEdit), audit("发票", "create"), h.Create)
	r.PUT("/invoices/:id", core.Perm(PermEdit), audit("发票", "update"), h.Update)
	r.DELETE("/invoices/:id", core.Perm(PermDelete), audit("发票", "delete"), h.Delete)
	r.DELETE("/invoices", core.Perm(PermDelete), audit("发票", "delete"), h.BatchDelete)

	r.POST("/invoices/:id/submit", core.Perm(PermSubmit),
		rate(d, "submit"), audit("发票", "submit"), h.Act(docflow.ActionSubmit))
	r.POST("/invoices/:id/approve", core.Perm(PermApprove),
		rate(d, "approve"), audit("发票", "approve"), h.Act(docflow.ActionApprove))
	r.POST("/invoices/:id/reject", core.Perm(PermReject),
		rate(d, "reject"), audit("发票", "reject"), h.Act(docflow.ActionReject))
	r.POST("/invoices/:id/unapprove", core.Perm(PermUnapprove),
		rate(d, "unapprove"), audit("发票", "unapprove"), h.Act(docflow.ActionUnapprove))
	r.POST("/invoices/:id/void", core.Perm(PermVoid),
		rate(d, "void"), audit("发票", "void"), h.Act(docflow.ActionVoid))
	r.POST("/invoices/:id/reverse", core.Perm(PermReverse),
		rate(d, "reverse"), audit("发票", "reverse"), h.Act(docflow.ActionReverse))

	r.POST("/invoices/:id/issue", core.Perm(PermIssue),
		rate(d, "issue"), audit("发票", "issue"), h.Issue)

	r.POST("/invoices/:id/links", core.Perm(PermLink),
		rate(d, "link"), audit("发票", "link"), h.AddLink)
	r.DELETE("/invoices/:id/links/:linkId", core.Perm(PermLink),
		audit("发票", "unlink"), h.RemoveLink)
}

func rate(d *core.Deps, action string) gin.HandlerFunc {
	return middleware.RateLimit(d.Cache, d.Log, "invoice-"+action, middleware.ByUser(), 60, time.Minute)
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
