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

// ClosePeriod 生成期末结转凭证（收入/成本费用 -> 本年利润），然后关账。
// 系统生成凭证直接置 approved：结转账是关账动作的一部分，不需要再人工审一次。
func (s *Service) ClosePeriod(ctx context.Context, period string, operatorID int64) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	start, _, err := periodRange(period)
	if err != nil {
		return err
	}
	data, err := s.aggregate(ctx, tid, period, true)
	if err != nil {
		return err
	}
	var lines []struct {
		Account string
		Name    string
		Debit   int64
		Credit  int64
	}
	add := func(code string, debit, credit int64) {
		if debit == 0 && credit == 0 {
			return
		}
		name := code
		if a, ok := findAccount(code); ok {
			name = a.Name
		}
		lines = append(lines, struct {
			Account string
			Name    string
			Debit   int64
			Credit  int64
		}{code, name, debit, credit})
	}
	for _, a := range chart {
		x := data[a.Code]
		if x == nil {
			continue
		}
		switch a.Category {
		case Income:
			net := x.PeriodCredit - x.PeriodDebit
			if net >= 0 {
				add(a.Code, net, 0)
				add("3103", 0, net)
			} else {
				add("3103", -net, 0)
				add(a.Code, 0, -net)
			}
		case Expense:
			net := x.PeriodDebit - x.PeriodCredit
			if net >= 0 {
				add("3103", net, 0)
				add(a.Code, 0, net)
			} else {
				add(a.Code, -net, 0)
				add("3103", 0, -net)
			}
		}
	}
	day := start.AddDate(0, 1, -1)
	if len(lines) > 0 {
		var existing int64
		if err := s.db.WithContext(ctx).Model(&struct{}{}).Table("biz_voucher").
			Where("tenant_id = ? AND source_type = ? AND source_code = ? AND status <> ?", tid, "period_close", period, "voided").
			Count(&existing).Error; err != nil {
			return fmt.Errorf("gl: 查结转凭证失败: %w", err)
		}
		if existing > 0 {
			return response.Conflict("error.conflict").WithMsg("期间 " + period + " 已生成结转凭证")
		}
		err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			code, err := s.seq.NextInTx(tx, ctx, tid, "voucher", day)
			if err != nil {
				return err
			}
			var debit, credit int64
			for _, l := range lines {
				debit += l.Debit
				credit += l.Credit
			}
			now := time.Now().UTC()
			newID, err := idgen.Next()
			if err != nil {
				return err
			}
			v := voucherRow{
				ID: newID, Code: code, VoucherDate: day, Period: period, Status: "approved",
				SourceType: "period_close", SourceCode: period, Summary: "期末结转 " + period,
				TotalDebitCent: debit, TotalCreditCent: credit, OwnerID: idgen.ID(operatorID),
				CreatedAt: now, UpdatedAt: now,
			}
			v.TenantID = idgen.ID(tid)
			if err := tx.Table("biz_voucher").Create(&v).Error; err != nil {
				return fmt.Errorf("gl: 写结转凭证失败: %w", err)
			}
			for i, l := range lines {
				iid, err := idgen.Next()
				if err != nil {
					return err
				}
				row := voucherItemRow{
					ID: iid, VoucherID: v.ID, LineNo: i + 1, Summary: v.Summary,
					AccountCode: l.Account, AccountName: l.Name, DebitCent: l.Debit, CreditCent: l.Credit,
					CreatedAt: now, UpdatedAt: now,
				}
				row.TenantID = idgen.ID(tid)
				if err := tx.Table("biz_voucher_item").Create(&row).Error; err != nil {
					return fmt.Errorf("gl: 写结转分录失败: %w", err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if err := s.period.Close(ctx, tid, period, operatorID, "期末结转"); err != nil {
		return err
	}
	return nil
}

// ReopenPeriod 反结账：把本期结转凭证置 voided，再打开期间。
func (s *Service) ReopenPeriod(ctx context.Context, period string) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if _, _, err := periodRange(period); err != nil {
		return err
	}
	var v voucherRow
	err = s.db.WithContext(ctx).Table("biz_voucher").
		Where("tenant_id = ? AND source_type = ? AND source_code = ? AND status IN ('approved','exported')",
			tid, "period_close", period).Order("id DESC").First(&v).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("gl: 查结转凭证失败: %w", err)
	}
	if err == nil {
		if e := s.db.WithContext(ctx).Table("biz_voucher").Where("id = ? AND tenant_id = ?", int64(v.ID), tid).
			Update("status", "voided").Error; e != nil {
			return fmt.Errorf("gl: 作废结转凭证失败: %w", e)
		}
	}
	if err := s.period.Reopen(ctx, tid, period); err != nil {
		return err
	}
	return nil
}

// 下面两个本地结构只用于按表名写结转凭证，避免 gl 包 import voucher 模块。
type voucherRow struct {
	ID              idgen.ID  `gorm:"column:id;primaryKey"`
	TenantID        idgen.ID  `gorm:"column:tenant_id"`
	Code            string    `gorm:"column:code"`
	VoucherDate     time.Time `gorm:"column:voucher_date"`
	Period          string    `gorm:"column:period"`
	Status          string    `gorm:"column:status"`
	SourceType      string    `gorm:"column:source_type"`
	SourceID        idgen.ID  `gorm:"column:source_id"`
	SourceCode      string    `gorm:"column:source_code"`
	Summary         string    `gorm:"column:summary"`
	TotalDebitCent  int64     `gorm:"column:total_debit_cent"`
	TotalCreditCent int64     `gorm:"column:total_credit_cent"`
	OwnerID         idgen.ID  `gorm:"column:owner_id"`
	DeptID          idgen.ID  `gorm:"column:dept_id"`
	Remark          string    `gorm:"column:remark"`
	CreatedAt       time.Time `gorm:"column:created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
}

type voucherItemRow struct {
	ID          idgen.ID  `gorm:"column:id;primaryKey"`
	TenantID    idgen.ID  `gorm:"column:tenant_id"`
	VoucherID   idgen.ID  `gorm:"column:voucher_id"`
	LineNo      int       `gorm:"column:line_no"`
	Summary     string    `gorm:"column:summary"`
	AccountCode string    `gorm:"column:account_code"`
	AccountName string    `gorm:"column:account_name"`
	DebitCent   int64     `gorm:"column:debit_cent"`
	CreditCent  int64     `gorm:"column:credit_cent"`
	AuxType     string    `gorm:"column:aux_type"`
	AuxID       idgen.ID  `gorm:"column:aux_id"`
	AuxName     string    `gorm:"column:aux_name"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}
