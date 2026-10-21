package quotation

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	"nextorder--git/core/seed"
	"nextorder--git/internal/pkg/bizmenu"
	"nextorder--git/internal/pkg/docflow"
	logmod "nextorder--git/modules/log"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "quotation" }

func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/quotations", core.Perm("quotation:list"), h.List)
	r.GET("/quotations/:id", core.Perm("quotation:list"), h.Get)
	r.POST("/quotations", core.Perm("quotation:edit"), audit("报价单", "create"), h.Create)
	r.PUT("/quotations/:id", core.Perm("quotation:edit"), audit("报价单", "update"), h.Update)
	r.DELETE("/quotations/:id", core.Perm("quotation:delete"), audit("报价单", "delete"), h.Delete)

	act := func(path string, action docflow.Action) {
		r.POST("/quotations/:id/"+path, core.Perm("quotation:"+string(action)),
			middleware.RateLimit(d.Cache, d.Log, "quotation-"+path, middleware.ByUser(), 60, time.Minute),
			audit("报价单", string(action)), h.Act(action))
	}
	act("submit", docflow.ActionSubmit)
	act("approve", docflow.ActionApprove)
	act("reject", docflow.ActionReject)
	act("unapprove", docflow.ActionUnapprove)
	act("void", docflow.ActionVoid)
}

func audit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}

// seedMenus 报价单挂在销售目录下；标题 key 在 quotation 页面的语言包里。
func seedMenus(db *gorm.DB) error {
	_, err := seed.Menus(db, []seed.MenuItem{
		bizmenu.Sales(),
		{Parent: "dir:/sales", Code: "quotation:list", Type: "menu", Title: "quotation.menu", Icon: "FileSignature",
			Path: "/quotations", Component: "quotation/QuotationPage", Perm: "quotation:list", Sort: 30, KeepAlive: true},
		{Parent: "quotation:list", Code: "quotation:edit", Type: "button", Title: "common.edit", Perm: "quotation:edit", Sort: 10},
		{Parent: "quotation:list", Code: "quotation:delete", Type: "button", Title: "common.delete", Perm: "quotation:delete", Sort: 20},
		{Parent: "quotation:list", Code: "quotation:submit", Type: "button", Title: "quotation.action.submit", Perm: "quotation:submit", Sort: 30},
		{Parent: "quotation:list", Code: "quotation:approve", Type: "button", Title: "quotation.action.approve", Perm: "quotation:approve", Sort: 40},
		{Parent: "quotation:list", Code: "quotation:reject", Type: "button", Title: "quotation.action.reject", Perm: "quotation:reject", Sort: 50},
		{Parent: "quotation:list", Code: "quotation:unapprove", Type: "button", Title: "quotation.action.unapprove", Perm: "quotation:unapprove", Sort: 60},
		{Parent: "quotation:list", Code: "quotation:void", Type: "button", Title: "quotation.action.void", Perm: "quotation:void", Sort: 70},
	})
	return err
}
