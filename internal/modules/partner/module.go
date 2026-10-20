package partner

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

func (module) Name() string { return "partner" }

// 建表不用写代码：migrations/business/<引擎>/003_partner.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 partner:list / partner:edit / partner:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/partners", core.Perm("partner:list"), h.List)
	r.GET("/partners/:id", core.Perm("partner:list"), h.Get)
	r.POST("/partners", core.Perm("partner:edit"), h.Create)
	r.PUT("/partners/:id", core.Perm("partner:edit"), h.Update)
	r.DELETE("/partners/:id", core.Perm("partner:delete"), h.Delete)
	r.DELETE("/partners", core.Perm("partner:delete"), h.DeleteBatch)

	// 协议价：往来单位 × 商品的当前约定单价。权限复用 partner:list/edit/delete，
	// 不新增权限点，避免再种一套菜单按钮。
	r.GET("/partner-prices", core.Perm("partner:list"), h.ListPrices)
	r.POST("/partner-prices", core.Perm("partner:edit"), audit("往来单位", "price"), h.SavePrice)
	r.DELETE("/partner-prices/:id", core.Perm("partner:delete"), audit("往来单位", "price_delete"), h.DeletePrice)

	// 地址：一个往来单位多个收货/开票地址，默认地址最多一条。
	r.GET("/partner-addrs", core.Perm("partner:list"), h.ListAddrs)
	r.POST("/partner-addrs", core.Perm("partner:edit"), audit("往来单位", "addr"), h.CreateAddr)
	r.PUT("/partner-addrs/:id", core.Perm("partner:edit"), audit("往来单位", "addr_update"), h.UpdateAddr)
	r.DELETE("/partner-addrs/:id", core.Perm("partner:delete"), audit("往来单位", "addr_delete"), h.DeleteAddr)

	// Excel 导入：模板下载 + 上传。导入写多行数据，按用户限流并留审计。
	r.GET("/partners/import-template", core.Perm("partner:edit"), h.ImportTemplate)
	r.POST("/partners/import", core.Perm("partner:edit"),
		middleware.RateLimit(d.Cache, d.Log, "partner-import", middleware.ByUser(), 10, time.Minute),
		audit("往来单位", "import"), h.Import)
}

// audit 在请求时才取 log 模块的默认实例：业务模块 init 早于内置 log 模块，
// 注册路由那一刻 Default() 还是 nil，当场取值会把中间件永久定成空操作。
func audit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}
