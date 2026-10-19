package purchase

import (
	"context"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/pkg/idgen"
)

// 数据范围裁剪：采购单是「谁的单」很强的数据，业务员不应看到别人的成交额。
// biz_purchase 同时带 owner_id（单头负责人）和 dept_id（负责人所属部门，服务层落库时跟着 owner 写），
// 所以裁剪条件把「自己做的单」和「本部门别人的单」分开处理，写法与 modules/notice/scope.go 一致。

// scopedDocs 给查询加上数据范围条件。col 传主表名下的列（biz_purchase / biz_purchase_return 同构）。
// 列名只能是本包调用点写死的字面量（owner_id / dept_id），永远不来自请求；
// 所有取值一律走 ? 占位符，与 core/datascope 的 UserIDCond 同一写法。
func scopedDocs(tx *gorm.DB, sc *datascope.Scope, ownerCol, deptCol string) *gorm.DB {
	if sc == nil || !sc.Limited() {
		return tx
	}
	// 没有任何可见部门（范围是「仅本人」）时只看自己的单，不能退化成部门子查询。
	if len(sc.Depts) == 0 {
		return tx.Where(ownerCol+" = ?", int64(sc.UserID))
	}
	// 三条任一命中即可见：我负责 / 这单挂在我的部门 / 负责人是我部门的人。
	// 第三条是必要的：单据的 dept_id 是录单时的快照，人员调岗后旧单会留在原部门，
	// 只看 dept_id 会让新部门突然看不见自己接手供应商的在产单据。
	return tx.Where("("+ownerCol+" = ? OR "+deptCol+" IN ? OR "+ownerCol+
		" IN (SELECT id FROM sys_user WHERE dept_id IN ?))", int64(sc.UserID), sc.Depts, sc.Depts)
}

// CheckIDs 校验单据 id 全部在操作者范围内；范围外与不存在同样返回 403（防枚举），
// 批量时整批拒绝并只报数量。表名由调用方常量给出，不接受请求传入。
func (s *Service) CheckIDs(ctx context.Context, sc *datascope.Scope, ids ...idgen.ID) error {
	if !sc.Limited() {
		return nil
	}
	uniq := dedupeIDs(ids)
	if len(uniq) == 0 {
		return nil
	}
	var n int64
	tx := s.db.WithContext(ctx).Model(&Purchase{}).Where("id IN ?", uniq)
	if err := scopedDocs(tx, sc, "owner_id", "dept_id").Count(&n).Error; err != nil {
		return err
	}
	if denied := len(uniq) - int(n); denied > 0 {
		return datascope.Forbidden("采购单据", denied)
	}
	return nil
}
