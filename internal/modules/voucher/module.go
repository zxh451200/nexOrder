package voucher

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	logmod "nextorder--git/modules/log"
)

func init() { core.RegisterBuiltin(module{}) }

const (
	PermList    = "voucher:list"
	PermEdit    = "voucher:edit"
	PermDelete  = "voucher:delete"
	PermExport  = "voucher:export"
	PermApprove = "voucher:approve"
)

type module struct{}

func (module) Name() string { return "voucher" }

func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/vouchers", core.Perm(PermList), h.List)
	r.GET("/vouchers/:id", core.Perm(PermList), h.Get)
	r.POST("/vouchers", core.Perm(PermEdit), audit("凭证", "create"), h.CreateManual)
	r.PUT("/vouchers/:id", core.Perm(PermEdit), audit("凭证", "update"), h.UpdateManual)
	r.POST("/vouchers/:id/submit", core.Perm(PermEdit), audit("凭证", "submit"), h.Act("submit"))
	r.POST("/vouchers/:id/approve", core.Perm(PermApprove), audit("凭证", "approve"), h.Act("approve"))
	r.POST("/vouchers/:id/reject", core.Perm(PermApprove), audit("凭证", "reject"), h.Act("reject"))
	r.POST("/vouchers/:id/withdraw", core.Perm(PermEdit), audit("凭证", "withdraw"), h.Act("withdraw"))
	r.POST("/vouchers/:id/void", core.Perm(PermEdit), audit("凭证", "void"), h.Act("void"))
	r.POST("/vouchers/generate", core.Perm(PermEdit), audit("凭证", "generate"), h.Generate)
	r.POST("/vouchers/export", core.Perm(PermExport), audit("凭证", "export"), h.Export)
	r.DELETE("/vouchers/:id", core.Perm(PermDelete), audit("凭证", "delete"), h.Delete)
	r.DELETE("/vouchers", core.Perm(PermDelete), audit("凭证", "delete"), h.DeleteBatch)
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
