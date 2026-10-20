package docprint

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	logmod "nextorder--git/modules/log"
)

// 权限码：菜单与按钮都按这三个来，前缀 = 本模块名。
const (
	PermList   = "docprint:list"   // 看模板、看留痕、下载当次打印的 PDF
	PermEdit   = "docprint:edit"   // 模板增删改
	PermDesign = "docprint:design" // 渲染与批量打印（会产出文件、写留痕）
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "docprint" }

// Seed 种入菜单与按钮权限（setup.Seeder），幂等；同时给每个启用租户补出厂打印模板。
func (module) Seed(db *gorm.DB) error {
	if err := seedMenus(db); err != nil {
		return err
	}
	return seedDefaultTemplates(db)
}

// SeedOnStartup 每次启动补齐缺失的菜单与出厂模板（setup.StartupSeeder）。
func (module) SeedOnStartup(db *gorm.DB) error {
	if err := seedMenus(db); err != nil {
		return err
	}
	return seedDefaultTemplates(db)
}

// Register 注册路由、审计、限流，并把批量打印登记到任务队列。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	svc := NewService(d.DB)
	ds := NewDataSource(d.DB)
	art, err := NewArtifacts(d.Config, d.DB)
	if err != nil {
		// 存储起不来时模板管理仍然可用，只是打不出文件：把降级说出来，不要整个模块静默消失。
		d.Log.Error("docprint: 打印产物存储初始化失败，渲染与批量打印不可用", zap.Error(err))
		art = nil
	}
	h := NewHandler(svc, ds, art, d.Config, d.Log)
	if art != nil {
		RegisterBatchJob(NewBatchRunner(svc, ds, d.Config, d.Log))
	}

	audit := func(typ string) gin.HandlerFunc { return logAudit("打印模板", typ) }
	design := core.Perm(PermDesign)

	r.GET("/docprint/templates", core.Perm(PermList), h.ListTemplates)
	r.GET("/docprint/doc-types", core.Perm(PermList), h.DocTypes)
	r.GET("/docprint/logs", core.Perm(PermList), h.Logs)
	r.GET("/docprint/logs/:id/file", core.Perm(PermList), h.LogFile)
	r.GET("/docprint/templates/:id", core.Perm(PermList), h.GetTemplate)

	r.POST("/docprint/templates", core.Perm(PermEdit), audit("create"), h.CreateTemplate)
	r.PUT("/docprint/templates/:id", core.Perm(PermEdit), audit("update"), h.UpdateTemplate)
	r.DELETE("/docprint/templates/:id", core.Perm(PermEdit), audit("delete"), h.DeleteTemplate)

	// 渲染与批量都是「能吃掉很多 CPU / 内存」的入口，按用户限流；
	// 数字取的是「一个人手点打印点不出 429」的量：渲染 30/分钟、批量 10/分钟。
	r.POST("/docprint/validate", design, middleware.RateLimit(d.Cache, d.Log, "docprint_validate", middleware.ByUser(), 60, time.Minute), h.validateTemplate)
	r.POST("/docprint/render", design, middleware.RateLimit(d.Cache, d.Log, "docprint_render", middleware.ByUser(), 30, time.Minute), audit("render"), h.Render)
	r.POST("/docprint/batch", design, middleware.RateLimit(d.Cache, d.Log, "docprint_batch", middleware.ByUser(), 10, time.Minute), audit("batch"), h.Batch)
}

// logAudit 请求时才取 logmod.Default()：业务模块的 init 早于内置模块注册，
// 在 Register 里缓存会把审计中间件取成 nil（AGENTS.md 第 3 节）。
func logAudit(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := logmod.Default(); s != nil {
			s.Middleware(moduleName, typ)(c)
			return
		}
		c.Next()
	}
}
