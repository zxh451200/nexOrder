package gl

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// CloseYear 年结：把 3103 本年利润余额转入 4104 利润分配—未分配利润。
// 前提是当年 12 月已完成期末结转；年结凭证自动 approved，重复年结会被拒绝。
func (s *Service) CloseYear(ctx context.Context, year string, operatorID int64) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if _, err := time.Parse("2006", year); err != nil {
		return response.BadRequest("error.bad_request").WithMsg("年份格式应为 YYYY")
	}
	dec := year + "-12"
	rows, err := s.period.List(ctx, tid)
	if err != nil {
		return err
	}
	closed := false
	for _, r := range rows {
		if r.Period == dec && r.Status == "closed" {
			closed = true
		}
	}
	if !closed {
		return response.Conflict("error.conflict").WithMsg("请先完成 " + dec + " 期末结转，再做年结")
	}
	var existing int64
	if err := s.db.WithContext(ctx).Table("biz_voucher").
		Where("tenant_id = ? AND source_type = ? AND source_code = ? AND status <> ?", tid, "year_close", year, "voided").
		Count(&existing).Error; err != nil {
		return fmt.Errorf("gl: 查年结凭证失败: %w", err)
	}
	if existing > 0 {
		return response.Conflict("error.conflict").WithMsg(year + " 年已生成年结凭证")
	}
	data, err := s.aggregate(ctx, tid, dec, false)
	if err != nil {
		return err
	}
	x := data["3103"]
	if x == nil {
		return nil // 没有本年利润，直接结束（不生成空凭证）
	}
	net := x.OpeningDebit - x.OpeningCredit + x.PeriodDebit - x.PeriodCredit
	if net == 0 {
		return nil
	}
	profit := -net // 贷方余额为正利润
	day := time.Date(startYear(year), 12, 31, 0, 0, 0, 0, time.UTC)
	var lines []struct {
		code, name    string
		debit, credit int64
	}
	if profit > 0 {
		lines = []struct {
			code, name    string
			debit, credit int64
		}{
			{"3103", "本年利润", profit, 0},
			{"4104", "利润分配—未分配利润", 0, profit},
		}
	} else {
		lines = []struct {
			code, name    string
			debit, credit int64
		}{
			{"4104", "利润分配—未分配利润", -profit, 0},
			{"3103", "本年利润", 0, -profit},
		}
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		code, err := s.seq.NextInTx(tx, ctx, tid, "voucher", day)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		newID, err := idgen.Next()
		if err != nil {
			return err
		}
		var debit, credit int64
		for _, l := range lines {
			debit += l.debit
			credit += l.credit
		}
		v := voucherRow{
			ID: newID, Code: code, VoucherDate: day, Period: dec, Status: "approved",
			SourceType: "year_close", SourceCode: year, Summary: "年结 " + year,
			TotalDebitCent: debit, TotalCreditCent: credit, OwnerID: idgen.ID(operatorID),
			CreatedAt: now, UpdatedAt: now,
		}
		v.TenantID = idgen.ID(tid)
		if err := tx.Table("biz_voucher").Create(&v).Error; err != nil {
			return fmt.Errorf("gl: 写年结凭证失败: %w", err)
		}
		for i, l := range lines {
			iid, err := idgen.Next()
			if err != nil {
				return err
			}
			row := voucherItemRow{
				ID: iid, VoucherID: v.ID, LineNo: i + 1, Summary: v.Summary,
				AccountCode: l.code, AccountName: l.name, DebitCent: l.debit, CreditCent: l.credit,
				CreatedAt: now, UpdatedAt: now,
			}
			row.TenantID = idgen.ID(tid)
			if err := tx.Table("biz_voucher_item").Create(&row).Error; err != nil {
				return fmt.Errorf("gl: 写年结分录失败: %w", err)
			}
		}
		return nil
	})
}

// ReopenYear 反年结：作废年结凭证，12 月仍保持已结账，需要时可再反结账 12 月。
func (s *Service) ReopenYear(ctx context.Context, year string) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if _, err := time.Parse("2006", year); err != nil {
		return response.BadRequest("error.bad_request").WithMsg("年份格式应为 YYYY")
	}
	var v voucherRow
	err = s.db.WithContext(ctx).Table("biz_voucher").
		Where("tenant_id = ? AND source_type = ? AND source_code = ? AND status IN ('approved','exported')",
			tid, "year_close", year).Order("id DESC").First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return response.Conflict("error.conflict").WithMsg(year + " 没有可反年结的凭证")
	}
	if err != nil {
		return fmt.Errorf("gl: 查年结凭证失败: %w", err)
	}
	if err := s.db.WithContext(ctx).Table("biz_voucher").Where("id = ? AND tenant_id = ?", int64(v.ID), tid).
		Update("status", "voided").Error; err != nil {
		return fmt.Errorf("gl: 作废年结凭证失败: %w", err)
	}
	return nil
}

func startYear(year string) int {
	var y int
	_, _ = fmt.Sscanf(year, "%d", &y)
	return y
}
