// Package modules 汇总业务模块。每个业务模块在自己包的 init() 里调用 core.RegisterBuiltin，
// 标记行之间的空导入由 `nexadmin add module` 维护，请勿手改；cmd/server/main.go 已空导入本包。
package modules

import (
	// nexadmin:modules:begin
	_ "nextorder--git/internal/modules/attachment"
	_ "nextorder--git/internal/modules/bizalerts"
	_ "nextorder--git/internal/modules/bizdict"
	_ "nextorder--git/internal/modules/bizqueue"
	_ "nextorder--git/internal/modules/category"
	_ "nextorder--git/internal/modules/docprint"
	_ "nextorder--git/internal/modules/example"
	_ "nextorder--git/internal/modules/expense"
	_ "nextorder--git/internal/modules/finance"
	_ "nextorder--git/internal/modules/flow"
	_ "nextorder--git/internal/modules/gl"
	_ "nextorder--git/internal/modules/goods"
	_ "nextorder--git/internal/modules/integration"
	_ "nextorder--git/internal/modules/invoice"
	_ "nextorder--git/internal/modules/partner"
	_ "nextorder--git/internal/modules/purchase"
	_ "nextorder--git/internal/modules/quotation"
	_ "nextorder--git/internal/modules/report"
	_ "nextorder--git/internal/modules/sales"
	_ "nextorder--git/internal/modules/stock"
	_ "nextorder--git/internal/modules/voucher"
	_ "nextorder--git/internal/modules/warehouse"
	// nexadmin:modules:end
)
