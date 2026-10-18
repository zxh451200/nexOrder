package purchase

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "purchase" }

// 建表不用写代码：migrations/business/<引擎>/010_purchase.sql 由框架迁移运行器在启动时自动执行（重启服务即可）。

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// Register 注册路由（/api/v1 下，默认要求登录），权限码 purchase:list / purchase:edit / purchase:delete。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))
	r.GET("/purchases", core.Perm("purchase:list"), h.List)
	r.GET("/purchases/:id", core.Perm("purchase:list"), h.Get)
	r.POST("/purchases", core.Perm("purchase:edit"), h.Create)
	r.PUT("/purchases/:id", core.Perm("purchase:edit"), h.Update)
	r.DELETE("/purchases/:id", core.Perm("purchase:delete"), h.Delete)
	r.DELETE("/purchases", core.Perm("purchase:delete"), h.DeleteBatch)
}
