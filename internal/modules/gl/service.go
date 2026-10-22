package gl

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/pkg/idgen"
)

type Service struct {
	db     *gorm.DB
	seq    *bizdoc.Sequencer
	period *bizperiod.Service
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, seq: bizdoc.New(db), period: bizperiod.New(db)}
}

func (s *Service) DB() *gorm.DB { return s.db }

func tenantID(ctx context.Context) (int64, error) {
	if tid, ok := tenant.From(ctx); ok {
		return int64(tid), nil
	}
	return 0, response.BadRequest("error.bad_request").WithMsg("缺少租户上下文")
}

func periodRange(period string) (time.Time, time.Time, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(period))
	if err != nil {
		return time.Time{}, time.Time{}, response.BadRequest("error.bad_request").WithMsg("期间格式应为 YYYY-MM")
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0), nil
}

type sums struct {
	OpeningDebit  int64
	OpeningCredit int64
	PeriodDebit   int64
	PeriodCredit  int64
}

// aggregate 汇总某期间：期初 = 期初余额表(<=期间) + 期间前的已导出凭证；
// 本期发生 = 期间内已导出凭证。只有 exported 凭证进账，草稿不参与报表。
func (s *Service) aggregate(ctx context.Context, tid int64, period string, periodOnly bool) (map[string]*sums, error) {
	start, end, err := periodRange(period)
	if err != nil {
		return nil, err
	}
	out := map[string]*sums{}
	get := func(code string) *sums {
		v := out[code]
		if v == nil {
			v = &sums{}
			out[code] = v
		}
		return v
	}
	var opens []struct {
		Code   string
		Debit  int64
		Credit int64
	}
	if err := s.db.WithContext(ctx).Raw(
		"SELECT account_code AS code, COALESCE(SUM(debit_cent),0) AS debit, COALESCE(SUM(credit_cent),0) AS credit "+
			"FROM biz_gl_opening WHERE tenant_id = ? AND period <= ? GROUP BY account_code", tid, period).
		Scan(&opens).Error; err != nil {
		return nil, fmt.Errorf("gl: 查期初余额失败: %w", err)
	}
	for _, o := range opens {
		v := get(o.Code)
		v.OpeningDebit += o.Debit
		v.OpeningCredit += o.Credit
	}
	type act struct {
		Code   string
		Debit  int64
		Credit int64
	}
	var prior []act
	if !periodOnly {
		if err := s.db.WithContext(ctx).Raw(
			"SELECT i.account_code AS code, COALESCE(SUM(i.debit_cent),0) AS debit, COALESCE(SUM(i.credit_cent),0) AS credit "+
				"FROM biz_voucher_item i JOIN biz_voucher v ON v.id = i.voucher_id AND v.tenant_id = i.tenant_id "+
				"WHERE v.tenant_id = ? AND v.status IN ('approved','exported') AND v.deleted_at IS NULL AND v.voucher_date < ? GROUP BY i.account_code",
			tid, start).Scan(&prior).Error; err != nil {
			return nil, fmt.Errorf("gl: 汇总期初凭证失败: %w", err)
		}
		for _, a := range prior {
			v := get(a.Code)
			v.OpeningDebit += a.Debit
			v.OpeningCredit += a.Credit
		}
	}
	var periodRows []act
	if err := s.db.WithContext(ctx).Raw(
		"SELECT i.account_code AS code, COALESCE(SUM(i.debit_cent),0) AS debit, COALESCE(SUM(i.credit_cent),0) AS credit "+
			"FROM biz_voucher_item i JOIN biz_voucher v ON v.id = i.voucher_id AND v.tenant_id = i.tenant_id "+
			"WHERE v.tenant_id = ? AND v.status IN ('approved','exported') AND v.deleted_at IS NULL AND v.voucher_date >= ? AND v.voucher_date < ? "+
			"GROUP BY i.account_code", tid, start, end).Scan(&periodRows).Error; err != nil {
		return nil, fmt.Errorf("gl: 汇总本期凭证失败: %w", err)
	}
	for _, a := range periodRows {
		v := get(a.Code)
		v.PeriodDebit += a.Debit
		v.PeriodCredit += a.Credit
	}
	return out, nil
}

func (s *Service) Accounts() []AccountView {
	out := make([]AccountView, 0, len(chart))
	for _, a := range chart {
		out = append(out, AccountView{Code: a.Code, Name: a.Name, Category: string(a.Category), Direction: a.Direction})
	}
	return out
}

func split(net int64) (debit, credit int64) {
	if net >= 0 {
		return net, 0
	}
	return 0, -net
}

func (s *Service) TrialBalance(ctx context.Context, period string) (*TrialBalance, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	data, err := s.aggregate(ctx, tid, period, false)
	if err != nil {
		return nil, err
	}
	res := &TrialBalance{Period: period, Rows: []TrialRow{}}
	seen := map[string]bool{}
	for _, a := range chart {
		x := data[a.Code]
		if x == nil {
			x = &sums{}
		}
		seen[a.Code] = true
		openNet := x.OpeningDebit - x.OpeningCredit
		closeNet := openNet + x.PeriodDebit - x.PeriodCredit
		od, oc := split(openNet)
		cd, cc := split(closeNet)
		res.Rows = append(res.Rows, TrialRow{
			Code: a.Code, Name: a.Name, Category: string(a.Category),
			OpeningDebit: od, OpeningCredit: oc, PeriodDebit: x.PeriodDebit, PeriodCredit: x.PeriodCredit,
			ClosingDebit: cd, ClosingCredit: cc,
		})
		res.TotalDebit += x.PeriodDebit
		res.TotalCredit += x.PeriodCredit
	}
	// 凭证里出现但科目表未登记的编码也要露出来，避免报表静默丢账。
	var unknown []string
	for code := range data {
		if !seen[code] {
			unknown = append(unknown, code)
		}
	}
	sort.Strings(unknown)
	for _, code := range unknown {
		x := data[code]
		openNet := x.OpeningDebit - x.OpeningCredit
		closeNet := openNet + x.PeriodDebit - x.PeriodCredit
		od, oc := split(openNet)
		cd, cc := split(closeNet)
		res.Rows = append(res.Rows, TrialRow{
			Code: code, Name: code + "（未登记科目）", Category: "unknown",
			OpeningDebit: od, OpeningCredit: oc, PeriodDebit: x.PeriodDebit, PeriodCredit: x.PeriodCredit,
			ClosingDebit: cd, ClosingCredit: cc,
		})
		res.TotalDebit += x.PeriodDebit
		res.TotalCredit += x.PeriodCredit
	}
	res.Balanced = res.TotalDebit == res.TotalCredit
	return res, nil
}

func (s *Service) IncomeStatement(ctx context.Context, period string) (*IncomeStatement, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	data, err := s.aggregate(ctx, tid, period, true)
	if err != nil {
		return nil, err
	}
	res := &IncomeStatement{Period: period, Rows: []StatementRow{}}
	for _, a := range chart {
		x := data[a.Code]
		if x == nil {
			continue
		}
		var amount int64
		switch a.Category {
		case Income:
			amount = x.PeriodCredit - x.PeriodDebit
			res.Revenue += amount
		case Expense:
			amount = x.PeriodDebit - x.PeriodCredit
			res.Expense += amount
		default:
			continue
		}
		if amount != 0 {
			res.Rows = append(res.Rows, StatementRow{Code: a.Code, Name: a.Name, AmountCent: amount})
		}
	}
	res.Profit = res.Revenue - res.Expense
	return res, nil
}

func (s *Service) BalanceSheet(ctx context.Context, period string) (*BalanceSheet, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	data, err := s.aggregate(ctx, tid, period, false)
	if err != nil {
		return nil, err
	}
	if _, _, err := periodRange(period); err != nil {
		return nil, err
	}
	// 期末余额：期初 + 本期发生；利润表科目未结转，单独作为「本年利润」进权益。
	res := &BalanceSheet{Period: period, Assets: []StatementRow{}, Liabilities: []StatementRow{}, Equity: []StatementRow{}}
	var income, expense int64
	for _, a := range chart {
		x := data[a.Code]
		if x == nil {
			x = &sums{}
		}
		closeNet := x.OpeningDebit - x.OpeningCredit + x.PeriodDebit - x.PeriodCredit
		switch a.Category {
		case Asset:
			if closeNet != 0 {
				res.Assets = append(res.Assets, StatementRow{Code: a.Code, Name: a.Name, AmountCent: closeNet})
			}
		case Liability:
			if closeNet != 0 {
				res.Liabilities = append(res.Liabilities, StatementRow{Code: a.Code, Name: a.Name, AmountCent: -closeNet})
			}
		case Equity:
			if closeNet != 0 {
				res.Equity = append(res.Equity, StatementRow{Code: a.Code, Name: a.Name, AmountCent: -closeNet})
			}
		case Income:
			income += x.OpeningCredit - x.OpeningDebit + x.PeriodCredit - x.PeriodDebit
		case Expense:
			expense += x.OpeningDebit - x.OpeningCredit + x.PeriodDebit - x.PeriodCredit
		}
	}
	res.CurrentProfit = income - expense
	if res.CurrentProfit != 0 {
		res.Equity = append(res.Equity, StatementRow{Code: "UNPOSTED", Name: "未结转损益", AmountCent: res.CurrentProfit})
	}
	for _, r := range res.Assets {
		res.TotalAssets += r.AmountCent
	}
	for _, r := range res.Liabilities {
		res.TotalLiability += r.AmountCent
	}
	for _, r := range res.Equity {
		res.TotalEquity += r.AmountCent
	}
	res.Difference = res.TotalAssets - res.TotalLiability - res.TotalEquity
	res.Balanced = res.Difference == 0
	return res, nil
}

func (s *Service) ListOpenings(ctx context.Context, period string) ([]OpeningView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Opening
	if err := s.db.WithContext(ctx).Where("tenant_id = ? AND period = ?", tid, strings.TrimSpace(period)).
		Order("account_code ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("gl: 查期初余额失败: %w", err)
	}
	out := make([]OpeningView, 0, len(rows))
	for _, r := range rows {
		name := r.AccountCode
		if a, ok := findAccount(r.AccountCode); ok {
			name = a.Name
		}
		out = append(out, OpeningView{AccountCode: r.AccountCode, AccountName: name, DebitCent: r.DebitCent, CreditCent: r.CreditCent, Remark: r.Remark})
	}
	return out, nil
}

func (s *Service) SaveOpenings(ctx context.Context, f OpeningForm) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if _, _, err := periodRange(f.Period); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, it := range f.Items {
		if _, ok := findAccount(it.AccountCode); !ok {
			return response.BadRequest("error.bad_request").WithMsg("未知科目编码：" + it.AccountCode)
		}
		if it.DebitCent < 0 || it.CreditCent < 0 {
			return response.BadRequest("error.bad_request").WithMsg("期初借贷金额不能为负")
		}
		if seen[it.AccountCode] {
			return response.BadRequest("error.bad_request").WithMsg("同一科目只能出现一次：" + it.AccountCode)
		}
		seen[it.AccountCode] = true
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id = ? AND period = ?", tid, f.Period).Delete(&Opening{}).Error; err != nil {
			return fmt.Errorf("gl: 清理旧期初失败: %w", err)
		}
		for _, it := range f.Items {
			if it.DebitCent == 0 && it.CreditCent == 0 {
				continue
			}
			row := Opening{AccountCode: it.AccountCode, Period: f.Period, DebitCent: it.DebitCent, CreditCent: it.CreditCent, Remark: strings.TrimSpace(it.Remark)}
			row.TenantID = idgen.ID(tid)
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("gl: 写期初余额失败: %w", err)
			}
		}
		return nil
	})
}
