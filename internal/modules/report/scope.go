package report

import (
	"gorm.io/gorm"

	"nextorder--git/core/datascope"
)

// 报表定义的可见性跟着操作者的数据范围走。
//
// biz_report 只有 owner_id（没有 dept_id），所以裁剪用 datascope 的 UserIDCond：
// 「我」与「我可见部门里的用户」由它合成一条条件，本包不复制一份它的逻辑。
// 共享报表（shared = true）是唯一的放宽项：这个开关的含义就是给全租户看，
// 但**共享的只是定义**，运行结果每次都由查看者自己的范围重新聚合。

func scopedReports(tx *gorm.DB, sc *datascope.Scope) *gorm.DB {
	if sc == nil || !sc.Limited() {
		return tx
	}
	cond, args, ok := sc.UserIDCond("owner_id")
	if !ok {
		return tx
	}
	return tx.Where("(shared = ? OR "+cond+")", append([]any{true}, args...)...)
}
