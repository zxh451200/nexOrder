package attachment

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	logmod "nextorder--git/modules/log"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "attachment" }

// Seed / SeedOnStartup 只补权限点（隐藏菜单承载），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册单据附件路由。权限码 attachment:list / attachment:edit / attachment:delete；
// 附件不单独建菜单，入口在各单据详情页。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/attachments", core.Perm("attachment:list"), h.List)
	r.POST("/attachments", core.Perm("attachment:edit"), audit("单据附件", "create"), h.Create)
	r.DELETE("/attachments/:id", core.Perm("attachment:delete"), audit("单据附件", "delete"), h.Delete)
}

// audit 请求时才取 log 模块的默认实例（业务模块 init 早于内置 log 模块）。
func audit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}
