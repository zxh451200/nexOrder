package goods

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

func (module) Name() string { return "goods" }

// 建表不用写代码：migrations/business/<引擎>/004_goods.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 goods:list / goods:edit / goods:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/goodses", core.Perm("goods:list"), h.List)
	r.GET("/goodses/:id", core.Perm("goods:list"), h.Get)
	r.POST("/goodses", core.Perm("goods:edit"), h.Create)
	r.PUT("/goodses/:id", core.Perm("goods:edit"), h.Update)
	r.DELETE("/goodses/:id", core.Perm("goods:delete"), h.Delete)
	r.DELETE("/goodses", core.Perm("goods:delete"), h.DeleteBatch)

	// 商品多规格：同一商品下规格编码唯一；库存仍按 仓库+商品+批次（SKU 只进单据明细）。
	r.GET("/goods-skus", core.Perm("goods:list"), h.ListSKUs)
	r.POST("/goods-skus", core.Perm("goods:edit"), audit("商品", "sku"), h.CreateSKU)
	r.PUT("/goods-skus/:id", core.Perm("goods:edit"), audit("商品", "sku_update"), h.UpdateSKU)
	r.DELETE("/goods-skus/:id", core.Perm("goods:delete"), audit("商品", "sku_delete"), h.DeleteSKU)

	// Excel 导入：模板下载 + 上传。导入写多行，按用户限流并留审计。
	r.GET("/goodses/import-template", core.Perm("goods:edit"), h.ImportTemplate)
	r.POST("/goodses/import", core.Perm("goods:edit"),
		middleware.RateLimit(d.Cache, d.Log, "goods-import", middleware.ByUser(), 10, time.Minute),
		audit("商品", "import"), h.Import)
}

// audit 与其它业务模块同一写法：请求时才取 log 模块默认实例（业务 init 早于内置 log 模块）。
func audit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}
