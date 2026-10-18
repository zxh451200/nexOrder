package bizdict

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
)

// 字典是纯数据模块：没有路由、没有菜单，只负责把出厂字典幂等补齐。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "bizdict" }

// Register 不挂任何路由；权限与菜单由需要它们的单据模块自己声明。
func (module) Register(_ *gin.RouterGroup, _ *core.Deps) {}

// Seed 在初始化向导 / init 阶段种入业务字典，幂等。
func (module) Seed(db *gorm.DB) error { _, err := Seed(db); return err }

// SeedOnStartup 每次启动补齐缺失的字典项；字典齐全时只有类型表的若干次查询。
func (module) SeedOnStartup(db *gorm.DB) error { _, err := Seed(db); return err }
