// Package report 是进销存的报表模块（P8）：
// 保存的报表定义（biz_report）+ 白名单数据集的聚合运行 + 异步 xlsx 导出。
//
// 为什么报表要单独一个模块而不是每个业务模块各出一张报表：
// 报表要跨销售/采购/库存/往来取数，而模块之间禁止互相 import（并行泳道会互相覆盖）。
// 这里的做法是只读 biz_ 表，取数口径由 internal/pkg/reportset 的注册表白名单限定 ——
// 用户能配置的只有注册名，SQL 里出现的标识符永远来自代码字面量。
package report

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Report 对应表 biz_report（见 migrations/business/<引擎>/016_report.sql，列已冻结）。
//
// group_by / metrics / filters 三列存的是**注册名**的 JSON，不是 SQL 片段：
// 落库的文本再脏，运行时也要过 reportset 的白名单，未注册即 400。
type Report struct {
	database.TenantModel
	Code      string         `gorm:"column:code"`
	Name      string         `gorm:"column:name"`
	Dataset   string         `gorm:"column:dataset"`
	GroupBy   string         `gorm:"column:group_by"`
	Metrics   string         `gorm:"column:metrics"`
	Filters   string         `gorm:"column:filters"`
	Chart     string         `gorm:"column:chart"`
	Shared    bool           `gorm:"column:shared"`
	Enabled   bool           `gorm:"column:enabled"`
	OwnerID   idgen.ID       `gorm:"column:owner_id"`
	Remark    string         `gorm:"column:remark"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Report) TableName() string { return "biz_report" }

// 展示方式取值来自字典 biz_chart_type（internal/modules/bizdict 已定稿，本模块只读）。
const (
	ChartTable = "table"
	ChartBar   = "bar"
	ChartLine  = "line"
	ChartPie   = "pie"
)

func validChart(c string) bool {
	switch c {
	case ChartTable, ChartBar, ChartLine, ChartPie:
		return true
	}
	return false
}
