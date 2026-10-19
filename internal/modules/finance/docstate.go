package finance

import (
	"context"

	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 单据状态推进只有一条路：docflow.Apply。
// 本文件里不出现任何 UPDATE status —— 转移矩阵的全部价值就是「规则只有一处」，
// 财务自己写一句就会让「已审核能不能反审核」这种问题有两个答案。

// DocAction 账单的状态动作（submit / approve / reject / unapprove / void / reverse）。
func (s *Service) DocAction(ctx context.Context, ac Actor, kind string, id idgen.ID, action docflow.Action) (string, error) {
	switch kind {
	case "bill":
		return s.billAction(ctx, ac, id, action)
	case "payment":
		return s.paymentAction(ctx, ac, id, action)
	}
	return "", badReq("单据类型不支持状态流转：" + kind)
}

func (s *Service) billAction(ctx context.Context, ac Actor, id idgen.ID, action docflow.Action) (string, error) {
	m, err := s.getBill(ctx, id, ac.Scope)
	if err != nil {
		return "", err
	}
	if err := s.ensureOpen(ctx, m.DocDate); err != nil {
		return "", err
	}
	if err := s.checkBillActionSideEffects(ctx, m, action); err != nil {
		return "", err
	}
	return docflow.Apply(ctx, s.db, s.period, m, int64(id), m.Status, action,
		docflow.Options{TenantID: ac.TenantID, DocDate: m.DocDate})
}

// checkBillActionSideEffects 管的是「状态机之外」的账目事实：
// 已核销过的账单不能反审核/作废/红冲，否则 settled_cent 指的是一笔已经不成立的往来，
// Σbiz_settle 与账单余额当场分叉。要冲请先反冲核销。
func (s *Service) checkBillActionSideEffects(ctx context.Context, m *Bill, action docflow.Action) error {
	switch action {
	case docflow.ActionUnapprove, docflow.ActionVoid, docflow.ActionReverse:
		if m.SettledCent != 0 {
			has, err := s.hasSettles(ctx, m.ID)
			if err != nil {
				return err
			}
			if has {
				return conflict("账单 " + m.Code + " 已有核销记录，请先反冲核销再执行该操作")
			}
		}
	}
	return nil
}

func (s *Service) paymentAction(ctx context.Context, ac Actor, id idgen.ID, action docflow.Action) (string, error) {
	m, err := s.getPayment(ctx, id, ac.Scope)
	if err != nil {
		return "", err
	}
	if err := s.ensureOpen(ctx, m.DocDate); err != nil {
		return "", err
	}
	if action == docflow.ActionUnapprove || action == docflow.ActionVoid || action == docflow.ActionReverse {
		settled, err := s.paymentSettled(ctx, m.ID)
		if err != nil {
			return "", err
		}
		if settled != 0 {
			return "", conflict("收付款单 " + m.Code + " 已被核销，请先反冲核销再执行该操作")
		}
	}
	return docflow.Apply(ctx, s.db, s.period, m, int64(id), m.Status, action,
		docflow.Options{TenantID: ac.TenantID, DocDate: m.DocDate})
}
