package finance

import (
	"context"
	"sort"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// AgingAlerts 返回「逾期超过 N 天、仍未结清」的账单级清单（账龄报警簿）。
//
// 与账龄表的口径差异只在粒度：账龄按往来单位汇总五档，报警簿按单据列出最老的那几笔，
// 方便催收直接拿单号去对。范围裁剪同样在 SQL 的 WHERE 上，先裁剪再汇总。
func (s *Service) AgingAlerts(ctx context.Context, q ListQuery, overdueDays int, sc *datascope.Scope) (*AgingAlertView, error) {
	if overdueDays < 0 {
		overdueDays = 0
	}
	if overdueDays > 3650 {
		overdueDays = 3650
	}
	asOf := time.Now().UTC()
	if q.AsOf != nil {
		asOf = dayStart(*q.AsOf)
	}
	cutoff := asOf.AddDate(0, 0, -overdueDays)

	tx := s.db.WithContext(ctx).Model(&Bill{}).
		Select("id, code, partner_id, direction, doc_date, due_date, amount_cent, settled_cent, period").
		Where("status IN ?", docflow.EffectiveStatuses).
		Where("amount_cent <> settled_cent").
		Where("due_date IS NOT NULL AND due_date <= ?", cutoff)
	if q.Partner != 0 {
		tx = tx.Where("partner_id = ?", int64(q.Partner))
	}
	if q.Filters["direction"] != nil {
		tx = tx.Where("direction = ?", q.Filters["direction"])
	}
	if q.Family != "" {
		tx = tx.Where("direction IN ?", familyDirections(q.Family))
	}
	tx = scoped(tx, sc, "owner_id")

	var bills []Bill
	if err := tx.Find(&bills).Error; err != nil {
		return nil, err
	}
	ids := make([]idgen.ID, 0, len(bills))
	for _, b := range bills {
		ids = append(ids, b.PartnerID)
	}
	names := s.partnerNames(ctx, ids)

	rows := make([]AgingAlertRow, 0, len(bills))
	var total int64
	oldest := 0
	for _, b := range bills {
		bal := (b.AmountCent - b.SettledCent) * agingSign(b.Direction)
		if bal == 0 || b.DueDate == nil {
			continue
		}
		days64 := daysBetween(*b.DueDate, asOf)
		days := int(days64)
		if days > oldest {
			oldest = days
		}
		total += bal
		due := fmtDay(*b.DueDate)
		rows = append(rows, AgingAlertRow{
			ID: b.ID, Code: b.Code, PartnerID: b.PartnerID, PartnerName: names[int64(b.PartnerID)],
			Direction: b.Direction, DocDate: fmtDay(b.DocDate), DueDate: &due,
			OverdueDays: days, BalanceCent: bal, Period: b.Period,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].OverdueDays != rows[j].OverdueDays {
			return rows[i].OverdueDays > rows[j].OverdueDays
		}
		if rows[i].BalanceCent != rows[j].BalanceCent {
			return rows[i].BalanceCent > rows[j].BalanceCent
		}
		return rows[i].Code < rows[j].Code
	})
	return &AgingAlertView{
		AsOf: fmtDay(asOf), OverdueDays: overdueDays, Rows: rows,
		TotalCent: total, Count: len(rows), OldestDays: oldest,
	}, nil
}
