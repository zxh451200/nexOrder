package gl

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	logmod "nextorder--git/modules/log"
)

func init() { core.RegisterBuiltin(module{}) }

const (
	PermList  = "gl:list"
	PermEdit  = "gl:edit"
	PermClose = "gl:close"
)

type module struct{}

func (module) Name() string { return "gl" }

func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/gl/accounts", core.Perm(PermList), h.Accounts)
	r.GET("/gl/trial-balance", core.Perm(PermList), h.Trial)
	r.GET("/gl/income-statement", core.Perm(PermList), h.Income)
	r.GET("/gl/balance-sheet", core.Perm(PermList), h.Balance)
	r.GET("/gl/openings", core.Perm(PermList), h.ListOpenings)
	r.PUT("/gl/openings", core.Perm(PermEdit), audit("总账", "openings"), h.SaveOpenings)
	r.POST("/gl/period-close", core.Perm(PermClose), audit("总账", "period_close"), h.ClosePeriod)
	r.POST("/gl/period-reopen", core.Perm(PermClose), audit("总账", "period_reopen"), h.ReopenPeriod)
	r.POST("/gl/year-close", core.Perm(PermClose), audit("总账", "year_close"), h.CloseYear)
	r.POST("/gl/year-reopen", core.Perm(PermClose), audit("总账", "year_reopen"), h.ReopenYear)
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
