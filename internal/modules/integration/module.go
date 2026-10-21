package integration

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	logmod "nextorder--git/modules/log"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "integration" }

func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 只提供运维探针：真实适配器由部署方实现 port 接口后自行装配。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler()
	r.GET("/integrations/ports", core.Perm("integration:list"), h.Ports)
	r.POST("/integrations/ports/:kind/probe",
		core.Perm("integration:probe"),
		middleware.RateLimit(d.Cache, d.Log, "integration-probe", middleware.ByUser(), 30, time.Minute),
		audit("integration", "probe"), h.Probe)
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
