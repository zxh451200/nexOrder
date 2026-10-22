package stock

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextorder--git/core"
	"nextorder--git/core/middleware"
	"nextorder--git/internal/pkg/docflow"
	logmod "nextorder--git/modules/log"
)

// 与 internal/modules/modules.go 里的空导入配合：init 注册，main.go 不用再改。
func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "stock" }

// Seed 种入菜单与按钮权限（setup.Seeder，初始化向导 / init 时），幂等。
func (module) Seed(db *gorm.DB) error { return seedMenus(db) }

// SeedOnStartup 每次启动补齐缺失的菜单（setup.StartupSeeder）；已齐全时只有一次查询。
func (module) SeedOnStartup(db *gorm.DB) error { return seedMenus(db) }

// auditLimit 是审核类动作的限流窗口。审核会改库存与成本，被脚本连点或误操作重复触发时
// 代价最高，所以单独限一道；幂等键与状态机仍是正确性的最终保证，限流只减压力。
func auditLimit(d *core.Deps) gin.HandlerFunc {
	return middleware.RateLimit(d.Cache, d.Log, "biz-audit", middleware.ByUser(), 30, time.Minute)
}

// opLog 惰性取审计服务。
//
// 业务模块的 init 早于内置模块注册，Register 里直接把 logmod.Default() 缓存下来会拿到 nil，
// 所以每一句都在请求时才取；取不到就放行，审计缺一条不该把业务写死。
func opLog(moduleName, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		s := logmod.Default()
		if s == nil {
			c.Next()
			return
		}
		s.Middleware(moduleName, typ)(c)
	}
}

// auditRoutes 给一张单据挂七个动作。每个动作一个独立权限码（stock:submit / :approve / :reverse …），
// 不用一个 edit 兜全部——反审核与红冲的危险程度和改备注完全不是一回事。
func auditRoutes(r *gin.RouterGroup, d *core.Deps, h *Handler, prefix string) {
	write := func(path string, action docflow.Action) {
		r.POST(prefix+path, core.Perm(ActionPerm(action)), auditLimit(d), opLog("库存单据", string(action)), h.docActionFor(action))
	}
	write("/submit", docflow.ActionSubmit)
	write("/approve", docflow.ActionApprove)
	write("/reject", docflow.ActionReject)
	write("/unapprove", docflow.ActionUnapprove)
	write("/finish", docflow.ActionFinish)
	// 调拨收货：与 finish 同一条状态转移（approved -> done），单独一个权限码，
	// 前端在调拨单上把它显示成「收货」而不是「完成」。
	r.POST(prefix+"/receive", core.Perm("stock:receive"), auditLimit(d), opLog("库存单据", "receive"),
		h.docActionFor(docflow.ActionFinish))
	write("/void", docflow.ActionVoid)
	write("/reverse", docflow.ActionReverse)
}

// docActionFor 把动作绑到处理函数上（gin 的闭包循环陷阱：action 必须按值传进来）。
func (h *Handler) docActionFor(action docflow.Action) gin.HandlerFunc {
	return func(c *gin.Context) { h.docAction(c, action) }
}

// stocktakeActionFor 是盘点单的同一套动作。
func (h *Handler) stocktakeActionFor(action docflow.Action) gin.HandlerFunc {
	return func(c *gin.Context) { h.stocktakeAction(c, action) }
}

// auditStocktakeRoutes 是盘点单的同一套动作。
func auditStocktakeRoutes(r *gin.RouterGroup, d *core.Deps, h *Handler, prefix string) {
	write := func(path string, action docflow.Action) {
		r.POST(prefix+path, core.Perm(ActionPerm(action)), auditLimit(d), opLog("库存盘点", string(action)), h.stocktakeActionFor(action))
	}
	write("/submit", docflow.ActionSubmit)
	write("/approve", docflow.ActionApprove)
	write("/reject", docflow.ActionReject)
	write("/unapprove", docflow.ActionUnapprove)
	write("/finish", docflow.ActionFinish)
	write("/void", docflow.ActionVoid)
	write("/reverse", docflow.ActionReverse)
}

// auditAssemblyRoutes 是组装/拆装单的动作；权限沿用 stock:*，页面独立。
func auditAssemblyRoutes(r *gin.RouterGroup, d *core.Deps, h *Handler, prefix string) {
	write := func(path string, action docflow.Action) {
		r.POST(prefix+path, core.Perm(ActionPerm(action)), auditLimit(d), opLog("组装单", string(action)), h.assemblyActionFor(action))
	}
	write("/submit", docflow.ActionSubmit)
	write("/approve", docflow.ActionApprove)
	write("/reject", docflow.ActionReject)
	write("/unapprove", docflow.ActionUnapprove)
	write("/finish", docflow.ActionFinish)
	write("/void", docflow.ActionVoid)
	write("/reverse", docflow.ActionReverse)
}

// auditCostAdjustRoutes 是成本调价单的动作；权限沿用 stock:*。
func auditCostAdjustRoutes(r *gin.RouterGroup, d *core.Deps, h *Handler, prefix string) {
	write := func(path string, action docflow.Action) {
		r.POST(prefix+path, core.Perm(ActionPerm(action)), auditLimit(d), opLog("成本调价", string(action)), h.costAdjustActionFor(action))
	}
	write("/submit", docflow.ActionSubmit)
	write("/approve", docflow.ActionApprove)
	write("/reject", docflow.ActionReject)
	write("/unapprove", docflow.ActionUnapprove)
	write("/finish", docflow.ActionFinish)
	write("/void", docflow.ActionVoid)
	write("/reverse", docflow.ActionReverse)
}

// Register 注册库存路由（/api/v1 下，默认要求登录）。
//
// 路由前缀一律 /stock/*，与并行泳道的 /sales、/purchase 不撞；
// 同 method+path 重复注册会 panic，所以这里每条路径只出现一次。
func (module) Register(r *gin.RouterGroup, d *core.Deps) {
	h := NewHandler(NewService(d.DB))

	// 库存单据
	r.GET("/stock/docs", core.Perm(permList), h.ListDocs)
	r.GET("/stock/docs/:id", core.Perm(permList), h.GetDoc)
	r.POST("/stock/docs", core.Perm(permEdit), opLog("库存单据", "create"), h.CreateDoc)
	r.PUT("/stock/docs/:id", core.Perm(permEdit), opLog("库存单据", "update"), h.UpdateDoc)
	r.DELETE("/stock/docs/:id", core.Perm(permDelete), opLog("库存单据", "delete"), h.DeleteDoc)
	r.DELETE("/stock/docs", core.Perm(permDelete), opLog("库存单据", "delete"), h.DeleteDocsBatch)
	auditRoutes(r, d, h, "/stock/docs/:id")

	// 物料清单
	r.GET("/stock/boms", core.Perm(permList), h.ListBOMs)
	r.GET("/stock/boms/:id", core.Perm(permList), h.GetBOM)
	r.POST("/stock/boms", core.Perm(permEdit), opLog("物料清单", "create"), h.CreateBOM)
	r.PUT("/stock/boms/:id", core.Perm(permEdit), opLog("物料清单", "update"), h.UpdateBOM)
	r.DELETE("/stock/boms/:id", core.Perm(permDelete), opLog("物料清单", "delete"), h.DeleteBOM)
	r.DELETE("/stock/boms", core.Perm(permDelete), opLog("物料清单", "delete"), h.DeleteBOMsBatch)

	// 组装 / 拆装
	r.GET("/stock/assemblies", core.Perm(permList), h.ListAssemblies)
	r.GET("/stock/assemblies/:id", core.Perm(permList), h.GetAssembly)
	r.POST("/stock/assemblies", core.Perm(permEdit), opLog("组装单", "create"), h.CreateAssembly)
	r.PUT("/stock/assemblies/:id", core.Perm(permEdit), opLog("组装单", "update"), h.UpdateAssembly)
	r.DELETE("/stock/assemblies/:id", core.Perm(permDelete), opLog("组装单", "delete"), h.DeleteAssembly)
	r.DELETE("/stock/assemblies", core.Perm(permDelete), opLog("组装单", "delete"), h.DeleteAssembliesBatch)
	auditAssemblyRoutes(r, d, h, "/stock/assemblies/:id")

	// 成本调价
	r.GET("/stock/cost-adjusts", core.Perm(permList), h.ListCostAdjusts)
	r.GET("/stock/cost-adjusts/:id", core.Perm(permList), h.GetCostAdjust)
	r.POST("/stock/cost-adjusts", core.Perm(permEdit), opLog("成本调价", "create"), h.CreateCostAdjust)
	r.PUT("/stock/cost-adjusts/:id", core.Perm(permEdit), opLog("成本调价", "update"), h.UpdateCostAdjust)
	r.DELETE("/stock/cost-adjusts/:id", core.Perm(permDelete), opLog("成本调价", "delete"), h.DeleteCostAdjust)
	r.DELETE("/stock/cost-adjusts", core.Perm(permDelete), opLog("成本调价", "delete"), h.DeleteCostAdjustsBatch)
	auditCostAdjustRoutes(r, d, h, "/stock/cost-adjusts/:id")

	// 盘点单
	r.GET("/stock/stocktakes", core.Perm(permList), h.ListStocktakes)
	r.GET("/stock/stocktakes/candidates", core.Perm(permList), h.StocktakeCandidates)
	r.GET("/stock/stocktakes/:id", core.Perm(permList), h.GetStocktake)
	r.POST("/stock/stocktakes", core.Perm(permEdit), opLog("库存盘点", "create"), h.CreateStocktake)
	r.PUT("/stock/stocktakes/:id", core.Perm(permEdit), opLog("库存盘点", "update"), h.UpdateStocktake)
	r.DELETE("/stock/stocktakes/:id", core.Perm(permDelete), opLog("库存盘点", "delete"), h.DeleteStocktake)
	auditStocktakeRoutes(r, d, h, "/stock/stocktakes/:id")

	// 台账与流水
	// 期初导入：模板 + 上传；导入即走「期初建账」单据并提交审核（数量/流水/成本层由 postDoc 保证一致）。
	r.GET("/stock/opening/import-template", core.Perm(permEdit), h.OpeningImportTemplate)
	r.POST("/stock/opening/import", core.Perm(permEdit), auditLimit(d), opLog("库存单据", "opening_import"), h.OpeningImport)

	// 查询：结存 / 流水 / 对账
	r.GET("/stock/balances", core.Perm(permList), h.ListBalances)
	r.GET("/stock/balances/by-location", core.Perm(permList), h.ListLocationBalances)
	r.GET("/stock/ledger", core.Perm(permList), h.ListLedger)
	r.GET("/stock/balance/check", core.Perm(permList), h.CheckBalance)

	// 批次与序列号
	r.GET("/stock/batches", core.Perm(permList), h.ListBatches)
	r.GET("/stock/batches/expiring", core.Perm(permList), h.ListExpiring)
	r.GET("/stock/serials", core.Perm(permList), h.ListSerials)

	// 上游生成
	r.GET("/stock/upstream/available", core.Perm(permList), h.ListUpstream)
	r.POST("/stock/upstream/generate", core.Perm(permEdit), opLog("库存单据", "generate"), h.Generate)

	// 状态机可用动作（前端按钮）
	r.GET("/stock/actions", core.Perm(permList), h.Actions)
}
