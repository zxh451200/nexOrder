package finance

import (
	"context"

	"nextorder--git/pkg/idgen"
)

// 期末结账 / 反结账的路由入口。
//
// 期间的真实逻辑全在 bizperiod 内（它是横切闸门，别的模块也调它），这里只做三件事：
//  1. 把租户显式传进去（biz_period 不嵌 TenantModel，任务上下文里也敢用）；
//  2. 给出带人名的视图；
//  3. 把 close / reopen 拆成两个权限码——reopen 会把已封账的数据重新打开，是财务上最需要留痕的动作。

// CurrentPeriod 返回当前开账期间，供单据页顶部的横幅用。
// 只暴露一个月份、不暴露任何财务数据，所以路由不挂 finance:period——
// 录单的人（销售/采购/仓管）通常没有财务权限，却恰恰是最需要这个提示的人。
func (s *Service) CurrentPeriod(ctx context.Context, ac Actor) (string, error) {
	return s.period.OpenPeriod(ctx, ac.TenantID)
}

func (s *Service) Periods(ctx context.Context, ac Actor) (*PeriodsView, error) {
	rows, err := s.period.List(ctx, ac.TenantID)
	if err != nil {
		return nil, err
	}
	by := make([]idgen.ID, 0, len(rows))
	for i := range rows {
		by = append(by, idgen.ID(rows[i].ClosedBy))
	}
	un := s.userNames(ctx, by)
	out := PeriodsView{Rows: make([]PeriodView, len(rows))}
	for i, r := range rows {
		v := PeriodView{Period: r.Period, Status: r.Status, ClosedBy: idgen.ID(r.ClosedBy),
			ClosedByName: un[int64(r.ClosedBy)]}
		if r.ClosedAt != nil {
			s := r.ClosedAt.UTC().Format("2006-01-02 15:04:05")
			v.ClosedAt = &s
		}
		out.Rows[i] = v
	}
	open, err := s.period.OpenPeriod(ctx, ac.TenantID)
	if err != nil {
		return nil, err
	}
	out.OpenPeriod = open
	return &out, nil
}

// ClosePeriod 结账。期间不存在时 bizperiod 会建行，所以第一个月不需要先「建期间」。
func (s *Service) ClosePeriod(ctx context.Context, ac Actor, period, remark string) error {
	return s.period.Close(ctx, ac.TenantID, period, int64(ac.UserID), remark)
}

// ReopenPeriod 反结账。对未结账期间重复反结账会返回冲突——这不是鸡蛋里挑骨头：
// 静默成功会让操作者以为「已经打开了某个封着的期间」，而实际封着的是另一个。
func (s *Service) ReopenPeriod(ctx context.Context, ac Actor, period string) error {
	return s.period.Reopen(ctx, ac.TenantID, period)
}

// OpenPeriod 供前端顶部横幅显示「当前开账期间」。
func (s *Service) OpenPeriod(ctx context.Context, tenantID int64) (string, error) {
	return s.period.OpenPeriod(ctx, tenantID)
}
