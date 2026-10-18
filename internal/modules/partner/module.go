package partner

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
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
}
