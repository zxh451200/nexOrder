// Package report 是进销存报表模块（P8）。
//
// 这个文件目前只是一个**占位注册**：`internal/modules/modules.go` 里已经有本包的空导入，
// 包不存在会让整个仓库编译失败（报的是 "directory not null" 这类与业务无关的错，
// 会把并行泳道全带偏）。所以先给一个最小合法形态，功能由后续实现填进来。
package report

import (
	"github.com/gin-gonic/gin"

	"nextorder--git/core"
)

func init() { core.RegisterBuiltin(module{}) }

type module struct{}

func (module) Name() string { return "report" }

// Register 暂不挂路由。实现阶段要在这里注册 /reports 相关接口，
// 权限码前缀固定用 report:（report:list / report:edit / report:delete / report:run）。
func (module) Register(_ *gin.RouterGroup, _ *core.Deps) {}
