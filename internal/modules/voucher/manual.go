package voucher

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

func (s *Service) CreateManual(ctx context.Context, f ManualForm) (*View, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	return s.saveManual(ctx, tid, 0, f)
}

func (s *Service) UpdateManual(ctx context.Context, id idgen.ID, f ManualForm) (*View, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	return s.saveManual(ctx, tid, id, f)
}

func validManual(f ManualForm) (time.Time, error) {
	day, err := time.Parse("2006-01-02", strings.TrimSpace(f.VoucherDate))
	if err != nil {
		return time.Time{}, badReq("凭证日期格式应为 YYYY-MM-DD")
	}
	if len(f.Items) < 2 {
		return time.Time{}, badReq("凭证至少需要两条分录")
	}
	var debit, credit int64
	for _, it := range f.Items {
		if strings.TrimSpace(it.AccountCode) == "" {
			return time.Time{}, badReq("分录必须选择科目")
		}
		if it.DebitCent < 0 || it.CreditCent < 0 {
			return time.Time{}, badReq("借贷金额不能为负")
		}
		if (it.DebitCent == 0) == (it.CreditCent == 0) {
			return time.Time{}, badReq("每条分录只能填借方或贷方，且不能为 0")
		}
		debit += it.DebitCent
		credit += it.CreditCent
	}
	if debit != credit {
		return time.Time{}, badReq("借贷不平衡：借方合计与贷方合计不一致")
	}
	return day, nil
}

func (s *Service) saveManual(ctx context.Context, tid int64, id idgen.ID, f ManualForm) (*View, error) {
	day, err := validManual(f)
	if err != nil {
		return nil, err
	}
	if err := s.guard.EnsureOpen(ctx, tid, day); err != nil {
		return nil, err
	}
	var saved idgen.ID
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var v Voucher
		if id != 0 {
			if err := tx.Where("id = ? AND tenant_id = ?", int64(id), tid).First(&v).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return response.NotFound("error.not_found")
				}
				return err
			}
			if v.SourceType != "manual" {
				return conflict("系统生成的凭证不能手工修改")
			}
			if v.Status != "draft" && v.Status != "rejected" {
				return conflict("只有草稿/已驳回凭证可以修改")
			}
		} else {
			code, err := s.seq.NextInTx(tx, ctx, tid, "voucher", day)
			if err != nil {
				return err
			}
			v = Voucher{Code: code, Status: "draft", SourceType: "manual", Summary: strings.TrimSpace(f.Summary)}
			v.TenantID = idgen.ID(tid)
		}
		v.VoucherDate = day
		v.Period = day.Format("2006-01")
		v.Summary = strings.TrimSpace(f.Summary)
		v.Remark = strings.TrimSpace(f.Remark)
		var debit, credit int64
		for _, it := range f.Items {
			debit += it.DebitCent
			credit += it.CreditCent
		}
		v.TotalDebitCent = debit
		v.TotalCreditCent = credit
		if id == 0 {
			if err := tx.Create(&v).Error; err != nil {
				return fmt.Errorf("voucher: 新建凭证失败: %w", err)
			}
		} else if err := tx.Save(&v).Error; err != nil {
			return fmt.Errorf("voucher: 保存凭证失败: %w", err)
		}
		saved = v.ID
		if err := tx.Where("voucher_id = ?", int64(v.ID)).Delete(&VoucherItem{}).Error; err != nil {
			return fmt.Errorf("voucher: 清理旧分录失败: %w", err)
		}
		for i, it := range f.Items {
			row := VoucherItem{
				VoucherID: v.ID, LineNo: i + 1, Summary: strings.TrimSpace(it.Summary),
				AccountCode: strings.TrimSpace(it.AccountCode), AccountName: strings.TrimSpace(it.AccountName),
				DebitCent: it.DebitCent, CreditCent: it.CreditCent,
			}
			if row.Summary == "" {
				row.Summary = v.Summary
			}
			row.TenantID = idgen.ID(tid)
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("voucher: 写分录失败: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, saved)
}

var voucherTransitions = map[string]map[string]string{
	"draft":     {"submit": "submitted", "void": "voided"},
	"rejected":  {"submit": "submitted", "void": "voided"},
	"submitted": {"approve": "approved", "reject": "rejected", "withdraw": "draft"},
}

// Act 执行手工/生成凭证的简单状态动作。审核前校验期间未结账。
func (s *Service) Act(ctx context.Context, id idgen.ID, action string) (*View, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	var v Voucher
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), tid).First(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	next, ok := voucherTransitions[v.Status][action]
	if !ok {
		return nil, conflict("凭证 " + v.Code + " 状态为 " + v.Status + "，不能执行 " + action)
	}
	if action == "approve" {
		if err := s.guard.EnsureOpen(ctx, tid, v.VoucherDate); err != nil {
			return nil, err
		}
	}
	res := s.db.WithContext(ctx).Model(&Voucher{}).
		Where("id = ? AND tenant_id = ? AND status = ?", int64(id), tid, v.Status).
		Update("status", next)
	if res.Error != nil {
		return nil, fmt.Errorf("voucher: 更新状态失败: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return nil, conflict("凭证状态已被他人改动，请刷新")
	}
	return s.Get(ctx, id)
}
