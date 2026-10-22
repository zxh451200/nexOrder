package voucher

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

type Service struct {
	db    *gorm.DB
	seq   *bizdoc.Sequencer
	guard *bizperiod.Service
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, seq: bizdoc.New(db), guard: bizperiod.New(db)}
}

func (s *Service) DB() *gorm.DB { return s.db }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

func tenantID(ctx context.Context) (int64, error) {
	if tid, ok := tenant.From(ctx); ok {
		return int64(tid), nil
	}
	return 0, badReq("缺少租户上下文")
}

type sourceRow struct {
	ID         idgen.ID  `gorm:"column:id"`
	Code       string    `gorm:"column:code"`
	DocDate    time.Time `gorm:"column:doc_date"`
	Status     string    `gorm:"column:status"`
	AmountCent int64     `gorm:"column:amount_cent"`
	CostCent   int64     `gorm:"column:cost_cent"`
	OwnerID    idgen.ID  `gorm:"column:owner_id"`
	DeptID     idgen.ID  `gorm:"column:dept_id"`
	Direction  string    `gorm:"column:direction"`
	Kind       string    `gorm:"column:kind"`
}

// Generate 按单据类型生成凭证草稿。传 DocIDs 时只处理这些单据；否则按日期区间扫未生成的有效单据。
func (s *Service) Generate(ctx context.Context, f GenerateForm, sc *datascope.Scope) (*GenerateResult, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	meta, ok := sources[strings.TrimSpace(f.DocType)]
	if !ok {
		return nil, badReq("不支持生成凭证的单据类型：" + f.DocType)
	}
	rows, cogsByID, err := s.loadSources(ctx, tid, f)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &GenerateResult{Generated: []View{}, Skipped: []Skipped{}}, nil
	}
	res := &GenerateResult{Generated: []View{}, Skipped: []Skipped{}}
	for _, row := range rows {
		if !inScope(sc, row.OwnerID, row.DeptID) {
			res.Skipped = append(res.Skipped, Skipped{SourceCode: row.Code, Reason: "不在操作者数据范围内"})
			continue
		}
		if !docflow.IsEffective(row.Status) {
			res.Skipped = append(res.Skipped, Skipped{SourceCode: row.Code, Reason: "单据未生效（当前 " + row.Status + "）"})
			continue
		}
		if row.DocDate.IsZero() {
			res.Skipped = append(res.Skipped, Skipped{SourceCode: row.Code, Reason: "缺少单据日期"})
			continue
		}
		invAmt, cogsAmt := int64(0), int64(0)
		if f.DocType == "invoice_adjust" {
			invAmt, cogsAmt = row.AmountCent, cogsByID[row.ID]
		}
		lines := s.linesFor(f.DocType, row, invAmt, cogsAmt)
		if len(lines) == 0 {
			res.Skipped = append(res.Skipped, Skipped{SourceCode: row.Code, Reason: "金额为 0"})
			continue
		}
		v, err := s.generateOne(ctx, tid, f.DocType, meta.Label, row, lines)
		if err != nil {
			if errors.Is(err, errAlreadyGenerated) {
				res.Skipped = append(res.Skipped, Skipped{SourceCode: row.Code, Reason: "已生成凭证"})
				continue
			}
			return nil, err
		}
		res.Generated = append(res.Generated, *v)
	}
	return res, nil
}

var errAlreadyGenerated = errors.New("voucher: 已生成")

func (s *Service) generateOne(ctx context.Context, tid int64, docType, label string, row sourceRow, lines []VoucherItem) (*View, error) {
	var out *View
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&Voucher{}).
			Where("tenant_id = ? AND source_type = ? AND source_id = ? AND deleted_at IS NULL", tid, docType, int64(row.ID)).
			Count(&n).Error; err != nil {
			return fmt.Errorf("voucher: 查重失败: %w", err)
		}
		if n > 0 {
			return errAlreadyGenerated
		}
		code, err := s.seq.NextInTx(tx, ctx, tid, "voucher", row.DocDate)
		if err != nil {
			return err
		}
		var debit, credit int64
		for i := range lines {
			lines[i].LineNo = i + 1
			lines[i].TenantID = idgen.ID(tid)
			debit += lines[i].DebitCent
			credit += lines[i].CreditCent
		}
		v := Voucher{
			Code: code, VoucherDate: row.DocDate, Period: row.DocDate.Format("2006-01"),
			Status: "draft", SourceType: docType, SourceID: row.ID, SourceCode: row.Code,
			Summary: label + " " + row.Code, TotalDebitCent: debit, TotalCreditCent: credit,
			OwnerID: row.OwnerID, DeptID: row.DeptID,
		}
		v.TenantID = idgen.ID(tid)
		if err := tx.Create(&v).Error; err != nil {
			return fmt.Errorf("voucher: 写凭证失败: %w", err)
		}
		for i := range lines {
			lines[i].VoucherID = v.ID
			if err := tx.Create(&lines[i]).Error; err != nil {
				return fmt.Errorf("voucher: 写凭证分录失败: %w", err)
			}
		}
		views, err := s.views(ctx, tx, []Voucher{v})
		if err != nil {
			return err
		}
		out = &views[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) linesFor(docType string, row sourceRow, invAmt, cogsAmt int64) []VoucherItem {
	summary := sources[docType].Label + " " + row.Code
	var lines []VoucherItem
	addPair := func(dr, cr account, amount int64) {
		if amount == 0 {
			return
		}
		if amount < 0 {
			dr, cr, amount = cr, dr, -amount
		}
		lines = append(lines,
			VoucherItem{Summary: summary, AccountCode: dr.Code, AccountName: dr.Name, DebitCent: amount},
			VoucherItem{Summary: summary, AccountCode: cr.Code, AccountName: cr.Name, CreditCent: amount},
		)
	}
	switch docType {
	case "purchase_in":
		addPair(accInventory, accAP, row.AmountCent)
	case "sales_out":
		addPair(accAR, accRevenue, row.AmountCent)
		addPair(accCOGS, accInventory, row.CostCent)
	case "sales_return":
		addPair(accRevenue, accAR, row.AmountCent)
		addPair(accInventory, accCOGS, row.CostCent)
	case "purchase_return":
		addPair(accAP, accInventory, row.AmountCent)
	case "payment":
		if row.Direction == "receivable" || row.Direction == "advance_recv" {
			addPair(accBank, accAR, row.AmountCent)
		} else {
			addPair(accAP, accBank, row.AmountCent)
		}
	case "expense":
		if row.Kind == "income" {
			addPair(accBank, accOtherIncome, row.AmountCent)
		} else {
			addPair(accAdmin, accBank, row.AmountCent)
		}
	case "invoice_adjust":
		addPair(accInventory, accAP, invAmt)
		addPair(accCOGS, accAP, cogsAmt)
	}
	return lines
}

func (s *Service) loadSources(ctx context.Context, tid int64, f GenerateForm) ([]sourceRow, map[idgen.ID]int64, error) {
	if f.DocType == "invoice_adjust" {
		return s.loadInvoiceAdjusts(ctx, tid, f)
	}
	meta := sources[f.DocType]
	where := []string{"d.tenant_id = ?", "d.deleted_at IS NULL", "d.status IN ?"}
	args := []any{tid, docflow.EffectiveStatuses}
	if len(f.DocIDs) > 0 {
		where = append(where, "d.id IN ?")
		args = append(args, idList(f.DocIDs))
	} else {
		if f.From == "" || f.To == "" {
			return nil, nil, badReq("按日期生成时必须给出 from 与 to")
		}
		where = append(where, "d.doc_date >= ? AND d.doc_date <= ?")
		args = append(args, f.From, f.To)
	}
	amountCol := "d.total_amount_cent"
	if f.DocType == "payment" || f.DocType == "expense" {
		amountCol = "d.amount_cent"
	}
	extra := "'' AS direction, '' AS kind"
	if f.DocType == "payment" {
		extra = "d.direction AS direction, '' AS kind"
	} else if f.DocType == "expense" {
		extra = "'' AS direction, d.kind AS kind"
	}
	if f.DocType == "purchase_in" || f.DocType == "sales_out" {
		// 库存单据是多类型共用表，必须再加 doc_type 条件。
		where = append([]string{"d.doc_type = ?"}, where...)
		args = append([]any{f.DocType}, args...)
	}
	sql := "SELECT d.id, d.code, d.doc_date, d.status, " + amountCol + " AS amount_cent, d.owner_id, d.dept_id, " + extra +
		" FROM " + meta.Table + " d WHERE " + strings.Join(where, " AND ") + " ORDER BY d.doc_date ASC, d.id ASC LIMIT 1000"
	var rows []sourceRow
	if err := s.db.WithContext(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, nil, fmt.Errorf("voucher: 查待生成单据失败: %w", err)
	}
	if f.DocType == "sales_out" || f.DocType == "sales_return" {
		if err := s.fillSalesCost(ctx, tid, f.DocType, rows); err != nil {
			return nil, nil, err
		}
	}
	return rows, nil, nil
}

func (s *Service) loadInvoiceAdjusts(ctx context.Context, tid int64, f GenerateForm) ([]sourceRow, map[idgen.ID]int64, error) {
	where := []string{"i.tenant_id = ?", "i.deleted_at IS NULL", "i.status IN ?"}
	args := []any{tid, docflow.EffectiveStatuses}
	if len(f.DocIDs) > 0 {
		where = append(where, "i.id IN ?")
		args = append(args, idList(f.DocIDs))
	} else {
		if f.From == "" || f.To == "" {
			return nil, nil, badReq("按日期生成时必须给出 from 与 to")
		}
		where = append(where, "i.doc_date >= ? AND i.doc_date <= ?")
		args = append(args, f.From, f.To)
	}
	sql := "SELECT i.id, i.code, i.doc_date, i.status, COALESCE(SUM(a.amount_cent),0) AS amount_cent, " +
		"i.owner_id, i.dept_id, '' AS direction, '' AS kind " +
		"FROM biz_invoice i JOIN biz_invoice_adjust a ON a.invoice_id = i.id AND a.tenant_id = i.tenant_id " +
		"WHERE " + strings.Join(where, " AND ") + " GROUP BY i.id, i.code, i.doc_date, i.status, i.owner_id, i.dept_id " +
		"ORDER BY i.doc_date ASC, i.id ASC LIMIT 1000"
	var heads []sourceRow
	if err := s.db.WithContext(ctx).Raw(sql, args...).Scan(&heads).Error; err != nil {
		return nil, nil, fmt.Errorf("voucher: 查到票调整失败: %w", err)
	}
	cogs := map[idgen.ID]int64{}
	if len(heads) > 0 {
		ids := make([]idgen.ID, 0, len(heads))
		for _, h := range heads {
			ids = append(ids, h.ID)
		}
		var rows []struct {
			ID   idgen.ID `gorm:"column:id"`
			Cogs int64    `gorm:"column:cogs"`
		}
		if err := s.db.WithContext(ctx).Raw("SELECT invoice_id AS id, COALESCE(SUM(cogs_cent),0) AS cogs "+
			"FROM biz_invoice_adjust WHERE tenant_id = ? AND invoice_id IN ? GROUP BY invoice_id", tid, idList(ids)).
			Scan(&rows).Error; err != nil {
			return nil, nil, fmt.Errorf("voucher: 查销售成本调整失败: %w", err)
		}
		for _, r := range rows {
			cogs[r.ID] = r.Cogs
		}
	}
	return heads, cogs, nil
}

// fillSalesCost 从库存流水取销售出库/销售退货的实际成本，供凭证记主营业务成本。
// 出库流水的 amount_cent 是负数，取反得到正成本；销售退货对应的 other_in 流水是正数。
func (s *Service) fillSalesCost(ctx context.Context, tid int64, docType string, rows []sourceRow) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	var q string
	if docType == "sales_out" {
		q = "SELECT doc_id AS id, COALESCE(SUM(-amount_cent),0) AS cost FROM biz_stock_ledger " +
			"WHERE tenant_id = ? AND doc_type = 'sales_out' AND doc_id IN ? AND qty_milli < 0 GROUP BY doc_id"
	} else {
		q = "SELECT origin_doc_id AS id, COALESCE(SUM(amount_cent),0) AS cost FROM biz_stock_ledger " +
			"WHERE tenant_id = ? AND origin_doc_type = 'sales_return' AND origin_doc_id IN ? GROUP BY origin_doc_id"
	}
	var costs []struct {
		ID   idgen.ID `gorm:"column:id"`
		Cost int64    `gorm:"column:cost"`
	}
	if err := s.db.WithContext(ctx).Raw(q, tid, idList(ids)).Scan(&costs).Error; err != nil {
		return fmt.Errorf("voucher: 查销售成本失败: %w", err)
	}
	byID := map[idgen.ID]int64{}
	for _, c := range costs {
		byID[c.ID] = c.Cost
	}
	for i := range rows {
		rows[i].CostCent = byID[rows[i].ID]
	}
	return nil
}

func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&Voucher{}).Where("biz_voucher.tenant_id = ?", tid)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		base = base.Where("(code LIKE ? OR source_code LIKE ? OR summary LIKE ?)", likeArg(kw), likeArg(kw), likeArg(kw))
	}
	if q.Status != "" {
		base = base.Where("status = ?", q.Status)
	}
	if q.SourceType != "" {
		base = base.Where("source_type = ?", q.SourceType)
	}
	if q.From != "" {
		base = base.Where("voucher_date >= ?", q.From)
	}
	if q.To != "" {
		base = base.Where("voucher_date <= ?", q.To)
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("voucher: 统计失败: %w", err)
	}
	var rows []Voucher
	if err := base.Session(&gorm.Session{}).Order("voucher_date DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("voucher: 查列表失败: %w", err)
	}
	views, err := s.views(ctx, s.db, rows)
	return views, total, err
}

func (s *Service) Get(ctx context.Context, id idgen.ID) (*View, error) {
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
	views, err := s.views(ctx, s.db, []Voucher{v})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) views(ctx context.Context, tx *gorm.DB, rows []Voucher) ([]View, error) {
	out := make([]View, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	var items []VoucherItem
	if err := tx.WithContext(ctx).Where("voucher_id IN ?", idList(ids)).Order("voucher_id ASC, line_no ASC").Find(&items).Error; err != nil {
		return nil, fmt.Errorf("voucher: 查分录失败: %w", err)
	}
	byV := map[idgen.ID][]ItemView{}
	for _, it := range items {
		byV[it.VoucherID] = append(byV[it.VoucherID], ItemView{
			ID: it.ID, LineNo: it.LineNo, Summary: it.Summary, AccountCode: it.AccountCode,
			AccountName: it.AccountName, DebitCent: it.DebitCent, CreditCent: it.CreditCent,
			AuxType: it.AuxType, AuxName: it.AuxName,
		})
	}
	for _, r := range rows {
		v := View{
			ID: r.ID, Code: r.Code, VoucherDate: r.VoucherDate.Format("2006-01-02"), Period: r.Period,
			Status: r.Status, SourceType: r.SourceType, SourceCode: r.SourceCode, Summary: r.Summary,
			TotalDebitCent: r.TotalDebitCent, TotalCreditCent: r.TotalCreditCent,
			ExportedAt: r.ExportedAt, Remark: r.Remark, Items: byV[r.ID], CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		if v.Items == nil {
			v.Items = []ItemView{}
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, ids []idgen.ID) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return badReq("请选择要删除的凭证")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []Voucher
		if err := tx.Where("id IN ? AND tenant_id = ?", ids64(ids), tid).Find(&rows).Error; err != nil {
			return fmt.Errorf("voucher: 查待删凭证失败: %w", err)
		}
		if len(rows) != len(ids) {
			return response.NotFound("error.not_found")
		}
		for _, r := range rows {
			if r.Status != "draft" {
				return conflict("凭证 " + r.Code + " 已导出，不能删除")
			}
		}
		if err := tx.Where("voucher_id IN ?", ids64(ids)).Delete(&VoucherItem{}).Error; err != nil {
			return fmt.Errorf("voucher: 删分录失败: %w", err)
		}
		return tx.Where("id IN ? AND tenant_id = ?", ids64(ids), tid).Delete(&Voucher{}).Error
	})
}

// ExportCSV 生成金蝶/用友/浪潮通用导入 CSV（UTF-8 BOM），并把凭证标记为已导出。
func (s *Service) ExportCSV(ctx context.Context, ids []idgen.ID) ([]byte, string, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, "", err
	}
	var rows []Voucher
	if err := s.db.WithContext(ctx).Where("id IN ? AND tenant_id = ?", ids64(ids), tid).Order("voucher_date ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, "", fmt.Errorf("voucher: 查凭证失败: %w", err)
	}
	if len(rows) != len(ids) {
		return nil, "", response.NotFound("error.not_found")
	}
	for _, r := range rows {
		if r.Status == "rejected" || r.Status == "voided" {
			return nil, "", conflict("凭证 " + r.Code + " 状态为 " + r.Status + "，不能导出")
		}
		// 系统生成的凭证审核前也允许导出（保持既有流程）；手工凭证必须先审核。
		if r.SourceType == "manual" && r.Status != "approved" && r.Status != "exported" {
			return nil, "", conflict("手工凭证 " + r.Code + " 未审核，不能导出")
		}
	}
	views, err := s.views(ctx, s.db, rows)
	if err != nil {
		return nil, "", err
	}
	buf := &bytes.Buffer{}
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(buf)
	_ = w.Write([]string{"凭证日期", "会计期间", "凭证字", "凭证号", "分录序号", "摘要", "科目编码", "科目名称", "借方金额", "贷方金额", "辅助核算类型", "辅助核算名称"})
	for _, v := range views {
		for _, it := range v.Items {
			_ = w.Write([]string{
				v.VoucherDate, v.Period, "记", v.Code, fmt.Sprintf("%d", it.LineNo), it.Summary,
				it.AccountCode, it.AccountName, yuan(it.DebitCent), yuan(it.CreditCent), it.AuxType, it.AuxName,
			})
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	if err := s.db.WithContext(ctx).Model(&Voucher{}).Where("id IN ? AND tenant_id = ?", ids64(ids), tid).
		Updates(map[string]any{"status": "exported", "exported_at": now, "updated_at": now}).Error; err != nil {
		return nil, "", fmt.Errorf("voucher: 标记已导出失败: %w", err)
	}
	name := "voucher-" + now.Format("20060102-150405") + ".csv"
	return buf.Bytes(), name, nil
}

func yuan(cent int64) string {
	neg := cent < 0
	if neg {
		cent = -cent
	}
	s := fmt.Sprintf("%d.%02d", cent/100, cent%100)
	if neg {
		return "-" + s
	}
	return s
}

func inScope(sc *datascope.Scope, owner, dept idgen.ID) bool {
	if sc == nil || sc.All || sc.Limited() == false {
		return true
	}
	if owner != 0 && int64(owner) == int64(sc.UserID) {
		return true
	}
	if dept != 0 {
		for _, d := range sc.Depts {
			if int64(dept) == d {
				return true
			}
		}
	}
	return false
}

func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

func idList(ids []idgen.ID) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		out = append(out, int64(id))
	}
	return out
}

func ids64(ids []idgen.ID) []int64 { return idList(ids) }
