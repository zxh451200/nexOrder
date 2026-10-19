// Package bizperiod 管会计期间与「结账 / 反结账」。
//
// 为什么它是 P1 就要定稿的表而不是 P4 的功能：结账是横切闸门。
// 任何写单据、核销、盘点的入口都必须先问一句「这个日期所属期间结了吗」，
// 如果等到财务那期再补，就要回改每一个单据模块的 service；
// 放在这里由 docflow 统一调用，就只有一处。
//
// 竞品口径：国产进销存把「期末结账 + 反结账 + 关账后不可改当期单据」当标准必备功能，
// 没有结账，财务出不了报表。
package bizperiod

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
)

type periodRow struct {
	ID        int64      `gorm:"column:id"`
	TenantID  int64      `gorm:"column:tenant_id"`
	Period    string     `gorm:"column:period"`
	Status    string     `gorm:"column:status"`
	ClosedBy  int64      `gorm:"column:closed_by"`
	ClosedAt  *time.Time `gorm:"column:closed_at"`
	Remark    string     `gorm:"column:remark"`
	CreatedAt time.Time  `gorm:"column:created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at"`
}

func (periodRow) TableName() string { return "biz_period" }

const (
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Key 把单据日期换算成期间键 YYYY-MM。
func Key(t time.Time) string { return t.Format("2006-01") }

// Service 是期间闸。不嵌 TenantModel：结账动作也会从异步任务里被问到，
// 任务上下文不保证带租户，所以租户条件一律显式传。
type Service struct{ db *gorm.DB }

func New(db *gorm.DB) *Service { return &Service{db: db} }

// EnsureOpen 校验 docDate 所属期间尚未结账。
// 期间行不存在时按「未结账」放行——新建账套第一个月还没有任何期间记录，
// 这时候拒绝会把系统锁死在自己门外。
func (s *Service) EnsureOpen(ctx context.Context, tenantID int64, docDate time.Time) error {
	if docDate.IsZero() {
		return response.BadRequest("error.bad_request").WithMsg("单据日期不能为空")
	}
	key := Key(docDate)
	var row periodRow
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND period = ?", tenantID, key).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("bizperiod: 查期间失败: %w", err)
	}
	if row.Status == StatusClosed {
		return response.Forbidden("error.forbidden").
			WithMsg("期间 " + key + " 已结账，不能修改当期单据；如需调整请先反结账")
	}
	return nil
}

// Close 结账某期间。已经结账就幂等返回，不报错——定时任务和人工点击会撞在同一次操作上。
func (s *Service) Close(ctx context.Context, tenantID int64, period string, operatorID int64, remark string) error {
	if err := validPeriod(period); err != nil {
		return err
	}
	now := time.Now().UTC()
	var row periodRow
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND period = ?", tenantID, period).First(&row).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		row = periodRow{ID: time.Now().UnixNano(), TenantID: tenantID, Period: period,
			Status: StatusClosed, ClosedBy: operatorID, ClosedAt: &now, Remark: remark}
		if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
			return fmt.Errorf("bizperiod: 结账失败: %w", err)
		}
		return nil
	case err != nil:
		return fmt.Errorf("bizperiod: 查期间失败: %w", err)
	case row.Status == StatusClosed:
		return nil
	}
	res := s.db.WithContext(ctx).Model(&periodRow{}).
		Where("id = ? AND status <> ?", row.ID, StatusClosed).
		Updates(map[string]any{"status": StatusClosed, "closed_by": operatorID, "closed_at": now, "remark": remark})
	if res.Error != nil {
		return fmt.Errorf("bizperiod: 结账失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil // 并发下另一个请求刚结完，结果一致
	}
	return nil
}

// Reopen 反结账。这一步必须单独有权限（finance:reopen）并挂审计，
// 因为它把已经封账的数据重新打开，是财务上最需要留痕的动作。
func (s *Service) Reopen(ctx context.Context, tenantID int64, period string) error {
	if err := validPeriod(period); err != nil {
		return err
	}
	res := s.db.WithContext(ctx).Model(&periodRow{}).
		Where("tenant_id = ? AND period = ? AND status = ?", tenantID, period, StatusClosed).
		Updates(map[string]any{"status": StatusOpen, "closed_by": 0, "closed_at": nil})
	if res.Error != nil {
		return fmt.Errorf("bizperiod: 反结账失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return response.Conflict("error.conflict").WithMsg("期间 " + period + " 本来就不是已结账状态")
	}
	return nil
}

// List 返回租户全部期间，按 period 升序。
//
// 本期还没有任何记录时也要把它列出来（状态按「未结账」）：新建账套第一次结账前
// biz_period 是空表，如果这里如实返回空列表，界面就没有任何可结账的行——
// 第一个月永远结不了账。这与 EnsureOpen「没有行 = 未结账」的口径是同一条。
func (s *Service) List(ctx context.Context, tenantID int64) ([]Row, error) {
	var rows []periodRow
	if err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Order("period ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("bizperiod: 查期间列表失败: %w", err)
	}
	out := make([]Row, len(rows))
	hasCurrent := false
	cur := Key(time.Now())
	for i, r := range rows {
		out[i] = Row{Period: r.Period, Status: r.Status, ClosedBy: r.ClosedBy, ClosedAt: r.ClosedAt}
		if r.Period == cur {
			hasCurrent = true
		}
	}
	if !hasCurrent {
		out = append(out, Row{Period: cur, Status: StatusOpen})
		sort.Slice(out, func(i, j int) bool { return out[i].Period < out[j].Period })
	}
	return out, nil
}

// OpenPeriod 返回最早的未结账期间，供页面顶部的「当前开账期间」横幅用。
//
// 一条 open 行都没有时回落为本期（Key(now)），前提是本期没有已结账记录：
//   - 新建账套 biz_period 是空表，EnsureOpen 把「没有行」当成未结账，这里必须同口径，
//     否则横幅显示空、而单据其实可以写，两个界面各说各话；
//   - 本期已经结账时不能再谎报「开账」，返回空串让前端显示「—」。
func (s *Service) OpenPeriod(ctx context.Context, tenantID int64) (string, error) {
	var row periodRow
	err := s.db.WithContext(ctx).
		Where("tenant_id = ? AND status = ?", tenantID, StatusOpen).
		Order("period ASC").First(&row).Error
	if err == nil {
		return row.Period, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("bizperiod: 查开账期间失败: %w", err)
	}
	cur := Key(time.Now())
	var present periodRow
	err = s.db.WithContext(ctx).Where("tenant_id = ? AND period = ?", tenantID, cur).First(&present).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cur, nil
	}
	if err != nil {
		return "", fmt.Errorf("bizperiod: 查本期期间失败: %w", err)
	}
	if present.Status == StatusOpen {
		return cur, nil
	}
	return "", nil
}

// Row 是对外返回的期间视图。
type Row struct {
	Period   string     `json:"period"`
	Status   string     `json:"status"`
	ClosedBy int64      `json:"closedBy,string"`
	ClosedAt *time.Time `json:"closedAt,omitempty"`
}

func validPeriod(p string) error {
	if _, err := time.Parse("2006-01", p); err != nil {
		return response.BadRequest("error.bad_request").WithMsg("期间格式应为 YYYY-MM，当前为 " + p)
	}
	return nil
}
