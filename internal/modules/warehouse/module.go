package warehouse

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "warehouse" }

// 建表不用写代码：migrations/business/<引擎>/002_warehouse.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 warehouse:list / warehouse:edit / warehouse:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/warehouses", core.Perm("warehouse:list"), h.List)
	r.GET("/warehouses/:id", core.Perm("warehouse:list"), h.Get)
	r.POST("/warehouses", core.Perm("warehouse:edit"), h.Create)
	r.PUT("/warehouses/:id", core.Perm("warehouse:edit"), h.Update)
	r.DELETE("/warehouses/:id", core.Perm("warehouse:delete"), h.Delete)
	r.DELETE("/warehouses", core.Perm("warehouse:delete"), h.DeleteBatch)

	// 库位主数据（仓库下的存放位置）：权限复用仓库的 list / edit / delete，不新增权限码。
	r.GET("/warehouse-locations", core.Perm("warehouse:list"), h.ListLocations)
	r.GET("/warehouse-locations/:id", core.Perm("warehouse:list"), h.GetLocation)
	r.POST("/warehouse-locations", core.Perm("warehouse:edit"), h.CreateLocation)
	r.PUT("/warehouse-locations/:id", core.Perm("warehouse:edit"), h.UpdateLocation)
	r.DELETE("/warehouse-locations/:id", core.Perm("warehouse:delete"), h.DeleteLocation)
	r.DELETE("/warehouse-locations", core.Perm("warehouse:delete"), h.DeleteLocations)
}
