package invoice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizcost"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 发票方向与它允许勾稽的库存单据类型。两个方向都必须显式映射，
// 不用「不是 input 就是 output」这种猜测：字典里将来多一个值时会安静地走错分支。
const (
	DirectionInput  = "input"
	DirectionOutput = "output"

	docTypeInvoice    = "invoice"
	docTypePurchaseIn = "purchase_in"
	docTypeSalesOut   = "sales_out"

	maxInvoiceNoRunes = 64
	maxRemarkRunes    = 500
)

// Actor 是操作者身份；数据范围由 handler 解析后传入。
type Actor struct {
	UserID   idgen.ID
	TenantID int64
}

// Service 是发票与勾稽的业务层。所有写库规则都收在这里：
// handler 只解析参数，异步任务将来复用同一段逻辑。
type Service struct {
	db    *gorm.DB
	seq   *bizdoc.Sequencer
	guard *bizperiod.Service
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, seq: bizdoc.New(db), guard: bizperiod.New(db)}
}

// DB 供 handler 解析数据范围。
func (s *Service) DB() *gorm.DB { return s.db }

func badReq(msg string) error   { return response.BadRequest("error.bad_request").WithMsg(msg) }
func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

var editableStatus = docflow.StatusSet(docflow.StatusDraft, docflow.StatusRejected)

// actionsOf 只暴露本模块注册了路由的动作。
// docflow.Allowed(approved) 还包含 finish，但发票没有「完成」这一步，不能渲染成按钮。
func actionsOf(status string) []string {
	switch status {
	case docflow.StatusDraft, docflow.StatusRejected:
		return []string{string(docflow.ActionSubmit), string(docflow.ActionVoid)}
	case docflow.StatusSubmitted:
		return []string{string(docflow.ActionApprove), string(docflow.ActionReject)}
	case docflow.StatusApproved:
		return []string{string(docflow.ActionUnapprove), string(docflow.ActionReverse)}
	}
	return []string{}
}

func actionAllowed(status string, action docflow.Action) bool {
	for _, a := range actionsOf(status) {
		if a == string(action) {
			return true
		}
	}
	return false
}

// directionDocType 是方向 → 库存单据类型的唯一映射处。
func directionDocType(direction string) (string, error) {
	switch direction {
	case DirectionInput:
		return docTypePurchaseIn, nil
	case DirectionOutput:
		return docTypeSalesOut, nil
	}
	return "", badReq("发票方向只能是 input（进项）或 output（销项）")
}

// formValues 是校验并规范化后的表单值。
type formValues struct {
	direction  string
	invoiceNo  string
	partnerID  idgen.ID
	docDate    time.Time
	amountCent int64
	taxCent    int64
	remark     string
}

func parseRequiredDate(s *string) (time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return time.Time{}, badReq("请选择单据日期")
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*s))
	if err != nil {
		return time.Time{}, badReq("单据日期格式应为 YYYY-MM-DD")
	}
	return t.UTC(), nil
}

// validateForm 只做与数据库无关的入参校验；写库前还要过期间闸与数据范围。
func validateForm(f Form) (formValues, error) {
	var v formValues
	v.direction = strings.TrimSpace(f.Direction)
	if _, err := directionDocType(v.direction); err != nil {
		return v, err
	}
	v.invoiceNo = strings.TrimSpace(f.InvoiceNo)
	if utf8.RuneCountInString(v.invoiceNo) > maxInvoiceNoRunes {
		return v, badReq("对方票号不能超过 64 个字符")
	}
	if f.PartnerID == 0 {
		return v, badReq("请选择往来单位")
	}
	v.partnerID = f.PartnerID
	if f.AmountCent <= 0 {
		return v, badReq("发票金额必须大于 0")
	}
	if f.TaxCent < 0 {
		return v, badReq("税额不能为负")
	}
	v.amountCent = f.AmountCent
	v.taxCent = f.TaxCent
	docDate, err := parseRequiredDate(f.DocDate)
	if err != nil {
		return v, err
	}
	v.docDate = docDate
	v.remark = strings.TrimSpace(f.Remark)
	if utf8.RuneCountInString(v.remark) > maxRemarkRunes {
		return v, badReq("备注不能超过 500 个字符")
	}
	return v, nil
}

func tenantIDOf(ctx context.Context, ac Actor) int64 {
	if ac.TenantID != 0 {
		return ac.TenantID
	}
	if tid, ok := tenant.From(ctx); ok {
		return int64(tid)
	}
	return 0
}

func contextTenantID(ctx context.Context) int64 {
	if tid, ok := tenant.From(ctx); ok {
		return int64(tid)
	}
	return 0
}

// scopedInvoices 与费用单同一口径：自己负责 / 本部门 / 负责人属于可见部门。
func scopedInvoices(tx *gorm.DB, sc *datascope.Scope) *gorm.DB {
	if sc == nil || !sc.Limited() {
		return tx
	}
	if len(sc.Depts) == 0 {
		return tx.Where("owner_id = ?", int64(sc.UserID))
	}
	return tx.Where("(owner_id = ? OR dept_id IN ? OR owner_id IN (SELECT id FROM sys_user WHERE dept_id IN ?))",
		int64(sc.UserID), sc.Depts, sc.Depts)
}

func (s *Service) canOwn(ctx context.Context, tx *gorm.DB, sc *datascope.Scope, tenantID int64, owner idgen.ID) error {
	if sc == nil || !sc.Limited() || owner == sc.UserID {
		return nil
	}
	var u struct{ DeptID int64 }
	if err := tx.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", int64(owner), tenantID).Scan(&u).Error; err != nil {
		return err
	}
	if u.DeptID != 0 && sc.HasDept(u.DeptID) {
		return nil
	}
	return response.Forbidden("error.forbidden").WithMsg("负责人超出你的数据范围")
}

func (s *Service) deptOf(ctx context.Context, tx *gorm.DB, tenantID int64, owner idgen.ID) (idgen.ID, error) {
	if owner == 0 {
		return 0, nil
	}
	var u struct{ DeptID int64 }
	if err := tx.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND tenant_id = ?", int64(owner), tenantID).Scan(&u).Error; err != nil {
		return 0, err
	}
	return idgen.ID(u.DeptID), nil
}

func normalizePage(page, size int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 200 {
		size = 200
	}
	return page, size
}

// ---- 保存 / 删除 ----

// Save 新建或修改发票。只有草稿/已驳回能改；审核后金额不可改（状态已不是可编辑态）。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form, ac Actor, sc *datascope.Scope) (*View, error) {
	v, err := validateForm(f)
	if err != nil {
		return nil, err
	}
	tid := tenantIDOf(ctx, ac)
	if tid == 0 {
		return nil, badReq("缺少租户上下文")
	}
	if err := s.guard.EnsureOpen(ctx, tid, v.docDate); err != nil {
		return nil, err
	}

	var savedID idgen.ID
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		owner := f.OwnerID
		var doc Invoice
		if id == 0 {
			if owner == 0 {
				owner = ac.UserID
			}
		} else {
			cur, e := s.lockInvoice(ctx, tx, id, tid, sc)
			if e != nil {
				return e
			}
			doc = *cur
			if !editableStatus[doc.Status] {
				return conflict("只有草稿/已驳回的发票能修改，当前状态 " + doc.Status)
			}
			// 换了日期就要同时确认「原期间」也没结账，否则等于从封账月份里把单子抽走。
			if !sameDay(doc.DocDate, v.docDate) {
				if e := s.guard.EnsureOpen(ctx, tid, doc.DocDate); e != nil {
					return e
				}
			}
			if owner == 0 {
				owner = doc.OwnerID
			}
		}
		if err := s.canOwn(ctx, tx, sc, tid, owner); err != nil {
			return err
		}

		linked, linkCount, e := s.linkSum(ctx, tx, id)
		if e != nil {
			return e
		}
		if id != 0 {
			if v.amountCent < linked {
				return badReq(fmt.Sprintf("发票金额不能低于已勾稽合计 %d 分，请先删除多余勾稽", linked))
			}
			// 已有勾稽时不允许改方向/往来单位：否则勾稽双方的方向与主体会对不上。
			if linkCount > 0 && (doc.Direction != v.direction || doc.PartnerID != v.partnerID) {
				return conflict("已有勾稽关系，不能修改发票方向或往来单位；请先删除勾稽")
			}
		}
		dept, e := s.deptOf(ctx, tx, tid, owner)
		if e != nil {
			return e
		}

		if id == 0 {
			code, e := s.seq.NextInTx(tx, ctx, tid, docTypeInvoice, v.docDate)
			if e != nil {
				return e
			}
			doc = Invoice{
				Code: code, InvoiceNo: v.invoiceNo, Direction: v.direction, PartnerID: v.partnerID,
				DocDate: v.docDate, AmountCent: v.amountCent, TaxCent: v.taxCent,
				Status: docflow.StatusDraft, OwnerID: owner, DeptID: dept,
				Period: bizperiod.Key(v.docDate), Remark: v.remark,
			}
			doc.TenantID = idgen.ID(tid)
			if e := tx.Create(&doc).Error; e != nil {
				return e
			}
			savedID = doc.ID
			return nil
		}

		if e := tx.Model(&doc).Updates(map[string]any{
			"invoice_no": v.invoiceNo, "direction": v.direction, "partner_id": int64(v.partnerID),
			"doc_date": v.docDate, "amount_cent": v.amountCent, "tax_cent": v.taxCent,
			"owner_id": int64(owner), "dept_id": int64(dept), "period": bizperiod.Key(v.docDate),
			"remark": v.remark, "updated_at": time.Now().UTC(),
		}).Error; e != nil {
			return e
		}
		savedID = doc.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, savedID, sc)
}

// Delete 删除草稿/已驳回的发票（软删），勾稽关系随之硬删。
// 已生效发票的勾稽已经影响过成本，只能反审核/红冲，不能删除。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID, sc *datascope.Scope) error {
	ids = dedupeIDs(ids)
	if len(ids) == 0 {
		return badReq("请选择要删除的发票")
	}
	tid := tenantIDOf(ctx, Actor{})
	if tid == 0 {
		return badReq("缺少租户上下文")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []Invoice
		q := tx.Where("id IN ?", ids64(ids))
		q = scopedInvoices(q, sc)
		if err := q.Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return datascope.Forbidden("发票", len(ids)-len(rows))
		}
		for i := range rows {
			if err := s.guard.EnsureOpen(ctx, tid, rows[i].DocDate); err != nil {
				return err
			}
			if !editableStatus[rows[i].Status] {
				return conflict("发票 " + rows[i].Code + " 状态为 " + rows[i].Status + "，不能删除；请先反审核或走红冲")
			}
			var adjusted int64
			if err := tx.Model(&Adjust{}).Where("invoice_id = ?", int64(rows[i].ID)).Count(&adjusted).Error; err != nil {
				return err
			}
			if adjusted > 0 {
				return conflict("发票 " + rows[i].Code + " 存在未冲销的成本调整，请先反审核")
			}
		}
		for i := range rows {
			if err := tx.Where("invoice_id = ?", int64(rows[i].ID)).Delete(&Link{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", int64(rows[i].ID)).Delete(&Invoice{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ---- 查询 ----

// Get 返回发票详情；范围外与不存在同样 404。
func (s *Service) Get(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*View, error) {
	tid := contextTenantID(ctx)
	var doc Invoice
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedInvoices(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	base, err := s.buildViews(ctx, []Invoice{doc})
	if err != nil {
		return nil, err
	}
	out := base[0]
	links, err := s.linksOf(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	lv, err := s.linkViews(ctx, links)
	if err != nil {
		return nil, err
	}
	out.Links = lv
	out.LinkCount = len(lv)
	for _, l := range links {
		out.LinkedCent += l.AmountCent
	}
	adjusts, err := s.adjustmentViews(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	out.Adjustments = adjusts
	return &out, nil
}

// List 分页列表，按数据范围裁剪。
func (s *Service) List(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]View, int64, error) {
	page, size := normalizePage(q.Page, q.PageSize)
	tid := contextTenantID(ctx)
	tx := s.db.WithContext(ctx).Model(&Invoice{}).Where("tenant_id = ?", int64(tid))
	tx = scopedInvoices(tx, sc)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("(code LIKE ? OR invoice_no LIKE ? OR remark LIKE ?)", like, like, like)
	}
	if dir := strings.TrimSpace(q.Direction); dir != "" {
		tx = tx.Where("direction = ?", dir)
	}
	if q.PartnerID != 0 {
		tx = tx.Where("partner_id = ?", int64(q.PartnerID))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		tx = tx.Where("status = ?", st)
	}
	if q.From != nil {
		tx = tx.Where("doc_date >= ?", *q.From)
	}
	if q.To != nil {
		tx = tx.Where("doc_date < ?", q.To.AddDate(0, 0, 1))
	}
	var total int64
	if err := tx.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var docs []Invoice
	if err := tx.Order("doc_date DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&docs).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.buildViews(ctx, docs)
	if err != nil {
		return nil, 0, err
	}
	// 列表也带出勾稽合计与笔数：前端不需要再逐单请求详情就能看到「勾了多少」。
	for i := range docs {
		links, e := s.linksOf(ctx, docs[i].ID)
		if e != nil {
			return nil, 0, e
		}
		views[i].LinkCount = len(links)
		for _, l := range links {
			views[i].LinkedCent += l.AmountCent
		}
	}
	return views, total, nil
}

// AvailableDocs 列出可勾稽的出入库单：已生效、方向匹配、往来单位匹配、还有未开票余额。
func (s *Service) AvailableDocs(ctx context.Context, direction string, partnerID idgen.ID, keyword string, page, size int) ([]AvailableDocView, int64, error) {
	docType, err := directionDocType(strings.TrimSpace(direction))
	if err != nil {
		return nil, 0, err
	}
	tid := contextTenantID(ctx)
	page, size = normalizePage(page, size)
	q := s.db.WithContext(ctx).Table("biz_stock_doc").
		Where("tenant_id = ? AND deleted_at IS NULL AND doc_type = ? AND status IN ? AND total_amount_cent > invoiced_cent",
			int64(tid), docType, docflow.EffectiveStatuses)
	if partnerID != 0 {
		q = q.Where("partner_id = ?", int64(partnerID))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("code LIKE ?", "%"+kw+"%")
	}
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []stockDocLite
	if err := q.Select("id, code, doc_type, doc_date, status, partner_id, warehouse_id, total_amount_cent, invoiced_cent, estimated").
		Order("doc_date DESC, id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	names := s.partnerNames(ctx, tid, partnerIDsOf(rows))
	out := make([]AvailableDocView, 0, len(rows))
	for _, r := range rows {
		out = append(out, AvailableDocView{
			ID: idgen.ID(r.ID), Code: r.Code, DocType: r.DocType, DocDate: r.DocDate,
			PartnerID: idgen.ID(r.PartnerID), PartnerName: names[r.PartnerID],
			TotalAmountCent: r.TotalAmountCent, InvoicedCent: r.InvoicedCent,
			RemainingCent: r.TotalAmountCent - r.InvoicedCent, Estimated: r.Estimated,
		})
	}
	return out, total, nil
}

// ---- 勾稽关系 ----

// AddLink 新增一条勾稽关系。期间、方向、主体、单据状态与双向金额上限都在这里校验。
func (s *Service) AddLink(ctx context.Context, invoiceID idgen.ID, f LinkForm, sc *datascope.Scope) (*View, error) {
	if f.AmountCent <= 0 {
		return nil, badReq("勾稽金额必须大于 0")
	}
	if f.DocID == 0 {
		return nil, badReq("请选择要勾稽的出入库单")
	}
	tid := tenantIDOf(ctx, Actor{})
	if tid == 0 {
		return nil, badReq("缺少租户上下文")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inv, e := s.lockInvoice(ctx, tx, invoiceID, tid, sc)
		if e != nil {
			return e
		}
		if !editableStatus[inv.Status] {
			return conflict("只有草稿/已驳回的发票能增删勾稽，当前状态 " + inv.Status)
		}
		if e := s.guard.EnsureOpen(ctx, tid, inv.DocDate); e != nil {
			return e
		}
		expected, e := directionDocType(inv.Direction)
		if e != nil {
			return e
		}
		docType := strings.TrimSpace(f.DocType)
		if docType == "" {
			docType = expected
		}
		if docType != expected {
			return badReq("发票方向与勾稽单据类型不匹配：本发票只能勾 " + expected)
		}
		doc, e := s.lockStockDoc(ctx, tx, tid, f.DocID)
		if e != nil {
			return e
		}
		if e := s.checkLinkable(ctx, tid, inv, doc, expected, f.AmountCent, f.Settle); e != nil {
			return e
		}
		// 同一张发票不重复勾同一张单：重复行会让「本次调整」与反冲分成两笔，没有业务意义。
		var dup int64
		if e := tx.Model(&Link{}).Where("invoice_id = ? AND doc_type = ? AND doc_id = ?",
			int64(inv.ID), docType, int64(doc.ID)).Count(&dup).Error; e != nil {
			return e
		}
		if dup > 0 {
			return conflict("该发票已经勾过这张单据，请直接修改原勾稽金额")
		}
		linked, _, e := s.linkSum(ctx, tx, inv.ID)
		if e != nil {
			return e
		}
		if linked+f.AmountCent > inv.AmountCent {
			return badReq(fmt.Sprintf("勾稽合计 %d 分将超过发票金额 %d 分", linked+f.AmountCent, inv.AmountCent))
		}
		row := Link{
			InvoiceID: inv.ID, DocType: docType, DocID: idgen.ID(doc.ID), DocCode: doc.Code, AmountCent: f.AmountCent,
			Settle: f.Settle,
		}
		row.TenantID = idgen.ID(tid)
		return tx.Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, invoiceID, sc)
}

// RemoveLink 删除一条勾稽关系；已生效发票的勾稽由反审核/红冲释放，这里只允许草稿/驳回。
func (s *Service) RemoveLink(ctx context.Context, invoiceID, linkID idgen.ID, sc *datascope.Scope) (*View, error) {
	tid := tenantIDOf(ctx, Actor{})
	if tid == 0 {
		return nil, badReq("缺少租户上下文")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inv, e := s.lockInvoice(ctx, tx, invoiceID, tid, sc)
		if e != nil {
			return e
		}
		if !editableStatus[inv.Status] {
			return conflict("只有草稿/已驳回的发票能增删勾稽，当前状态 " + inv.Status)
		}
		if e := s.guard.EnsureOpen(ctx, tid, inv.DocDate); e != nil {
			return e
		}
		var row Link
		if e := tx.Where("id = ? AND invoice_id = ?", int64(linkID), int64(inv.ID)).First(&row).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return response.NotFound("error.not_found")
			}
			return e
		}
		return tx.Where("id = ?", int64(row.ID)).Delete(&Link{}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, invoiceID, sc)
}

// checkLinkable 校验一张库存单据能否被本发票勾稽，以及本次金额是否在剩余额度内。
func (s *Service) checkLinkable(ctx context.Context, tid int64, inv *Invoice, doc *stockDocLite, wantType string, amount int64, settle bool) error {
	if doc.DocType != wantType {
		return badReq("勾稽单据类型应为 " + wantType)
	}
	if !docflow.IsEffective(doc.Status) {
		return conflict("单据 " + doc.Code + " 尚未生效（当前 " + doc.Status + "），不能勾稽")
	}
	if doc.PartnerID != int64(inv.PartnerID) {
		return conflict("单据 " + doc.Code + " 的往来单位与发票不一致")
	}
	if err := s.guard.EnsureOpen(ctx, tid, doc.DocDate); err != nil {
		return err
	}
	// 到票结清：只有暂估单且显式勾选才允许金额与暂估价不同。
	// 普通勾稽（含暂估单的部分勾稽）仍受未开票余额约束。
	if settle {
		if !doc.Estimated {
			return conflict("只有暂估入库单可以标记「到票结清」")
		}
		return nil
	}
	remaining := doc.TotalAmountCent - doc.InvoicedCent
	if amount > remaining {
		return conflict(fmt.Sprintf("勾稽金额 %d 分超过单据 %s 的未开票余额 %d 分", amount, doc.Code, remaining))
	}
	return nil
}

// ---- 状态动作 ----

// Act 执行状态动作。审核与反审核/红冲带库存侧写，必须在同一事务里完成。
func (s *Service) Act(ctx context.Context, id idgen.ID, action docflow.Action, sc *datascope.Scope) (*View, error) {
	switch action {
	case docflow.ActionApprove:
		return s.approve(ctx, id, sc)
	case docflow.ActionUnapprove, docflow.ActionReverse:
		return s.release(ctx, id, action, sc)
	default:
		return s.simpleAct(ctx, id, action, sc)
	}
}

func (s *Service) simpleAct(ctx context.Context, id idgen.ID, action docflow.Action, sc *datascope.Scope) (*View, error) {
	tid := contextTenantID(ctx)
	var doc Invoice
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedInvoices(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if !actionAllowed(doc.Status, action) {
		return nil, conflict("当前状态 " + doc.Status + " 不能执行 " + string(action))
	}
	if _, err := docflow.Apply(ctx, s.db, s.guard, &Invoice{}, int64(id), doc.Status, action,
		docflow.Options{TenantID: int64(tid), DocDate: doc.DocDate}); err != nil {
		return nil, err
	}
	return s.Get(ctx, id, sc)
}

// approve 审核：逐条勾稽累加已开票金额，暂估单据在结清时清 estimated（并处理成本差额）。
// 任何一条失败整笔回滚，状态不会先变成 approved。
func (s *Service) approve(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*View, error) {
	tid := tenantIDOf(ctx, Actor{})
	if tid == 0 {
		return nil, badReq("缺少租户上下文")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inv, e := s.lockInvoice(ctx, tx, id, tid, sc)
		if e != nil {
			return e
		}
		if !actionAllowed(inv.Status, docflow.ActionApprove) {
			return conflict("当前状态 " + inv.Status + " 不能审核")
		}
		links, e := s.linksOfTx(ctx, tx, inv.ID)
		if e != nil {
			return e
		}
		var sum int64
		for _, l := range links {
			sum += l.AmountCent
		}
		if sum > inv.AmountCent {
			return conflict("勾稽合计超过发票金额，请先调整勾稽")
		}
		for i := range links {
			if e := s.approveLink(ctx, tx, tid, inv, &links[i]); e != nil {
				return e
			}
		}
		if _, e := docflow.ApplyInTx(tx, ctx, s.guard, &Invoice{}, int64(inv.ID), inv.Status, docflow.ActionApprove,
			docflow.Options{TenantID: tid, DocDate: inv.DocDate}); e != nil {
			return e
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id, sc)
}

// approveLink 对一条勾稽做库存侧写：
//  1. 锁定单据并复核状态/主体/期间；
//  2. 原子累加 invoiced_cent，条件保证不超额；
//  3. 暂估且本次结清时，清 estimated 并按差额重估库存成本。
func (s *Service) approveLink(ctx context.Context, tx *gorm.DB, tid int64, inv *Invoice, link *Link) error {
	if link.AmountCent <= 0 {
		return conflict("勾稽金额必须大于 0")
	}
	doc, err := s.lockStockDoc(ctx, tx, tid, link.DocID)
	if err != nil {
		return err
	}
	expected, err := directionDocType(inv.Direction)
	if err != nil {
		return err
	}
	if err := s.checkLinkable(ctx, tid, inv, doc, expected, link.AmountCent, link.Settle); err != nil {
		return err
	}
	// 到票结清：只有显式勾选「结清暂估」的勾稽才走这条路，允许金额与暂估价不同。
	// 原子条件用 invoiced_cent = 旧值 AND estimated = TRUE 保证同一张暂估单只结清一次。
	var newInvoiced, adjustSum, cogsSum int64
	wasEstimated := false
	if link.Settle && doc.Estimated {
		wasEstimated = true
		res := tx.WithContext(ctx).Exec(
			"UPDATE biz_stock_doc SET invoiced_cent = ?, estimated = FALSE, updated_at = CURRENT_TIMESTAMP "+
				"WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL AND invoiced_cent = ? AND estimated = TRUE",
			doc.InvoicedCent+link.AmountCent, tid, doc.ID, doc.InvoicedCent)
		if res.Error != nil {
			return fmt.Errorf("invoice: 结清暂估单失败: %w", res.Error)
		}
		if res.RowsAffected != 1 {
			return conflict(fmt.Sprintf("单据 %s 已被其它发票结清，审核已回滚", doc.Code))
		}
		newInvoiced = doc.InvoicedCent + link.AmountCent
		diff := newInvoiced - doc.TotalAmountCent
		if diff != 0 {
			adjustSum, cogsSum, err = s.applyCostAdjustments(ctx, tx, tid, inv, link, doc, diff)
			if err != nil {
				return err
			}
		}
	} else {
		res := tx.WithContext(ctx).Exec(
			"UPDATE biz_stock_doc SET invoiced_cent = invoiced_cent + ?, updated_at = CURRENT_TIMESTAMP "+
				"WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL AND invoiced_cent + ? <= total_amount_cent",
			link.AmountCent, tid, doc.ID, link.AmountCent)
		if res.Error != nil {
			return fmt.Errorf("invoice: 更新已开票金额失败: %w", res.Error)
		}
		if res.RowsAffected != 1 {
			return conflict(fmt.Sprintf("单据 %s 的未开票余额不足，审核已回滚", doc.Code))
		}
		newInvoiced = doc.InvoicedCent + link.AmountCent
		// 历史数据里可能有「未标暂估但金额刚好结清」的单据，保持原有清标记行为。
		if doc.Estimated && newInvoiced == doc.TotalAmountCent {
			wasEstimated = true
			if err := tx.WithContext(ctx).Exec(
				"UPDATE biz_stock_doc SET estimated = FALSE, updated_at = CURRENT_TIMESTAMP WHERE tenant_id = ? AND id = ?",
				tid, doc.ID).Error; err != nil {
				return fmt.Errorf("invoice: 清除暂估标记失败: %w", err)
			}
		}
	}

	return tx.WithContext(ctx).Model(&Link{}).Where("id = ?", int64(link.ID)).Updates(map[string]any{
		"adjust_cent": adjustSum, "cogs_cent": cogsSum, "was_estimated": wasEstimated, "updated_at": time.Now().UTC(),
	}).Error
}

// applyCostAdjustments 把 diff 按明细金额占比分摊，再按「在库/已售」拆成两段：
//   - 在库部分走 bizcost.AdjustBy，改库存价值并写调价流水；
//   - 已售部分写 cogs_cent，不进库存流水（货已经出库），留给凭证导出记销售成本。
//
// 这样暂估单即使库存已经为 0，发票也能正常结清，不再被 409 卡住。
func (s *Service) applyCostAdjustments(ctx context.Context, tx *gorm.DB, tid int64, inv *Invoice, link *Link, doc *stockDocLite, diff int64) (invSum, cogsSum int64, err error) {
	var items []stockItemLite
	if err := tx.WithContext(ctx).Raw(
		"SELECT id, goods_id, batch_id, amount_cent, qty_milli FROM biz_stock_doc_item WHERE tenant_id = ? AND doc_id = ? ORDER BY line_no ASC",
		tid, doc.ID).Scan(&items).Error; err != nil {
		return 0, 0, fmt.Errorf("invoice: 查单据明细失败: %w", err)
	}
	weights := make([]int64, len(items))
	for i := range items {
		weights[i] = absCent(items[i].AmountCent)
	}
	allocs := allocateByWeight(diff, weights)
	for i := range items {
		if allocs[i] == 0 {
			continue
		}
		itemQty := items[i].QtyMilli
		if itemQty < 0 {
			itemQty = -itemQty
		}
		key := bizcost.Key{
			TenantID: tid, GoodsID: idgen.ID(items[i].GoodsID),
			WarehouseID: idgen.ID(doc.WarehouseID), BatchID: idgen.ID(items[i].BatchID),
		}
		// 在库数量取「当前库存」与「本行数量」的较小值：库存里可能混有其它入库。
		inStock := int64(0)
		if itemQty > 0 {
			st, e := bizcost.Load(ctx, tx, key)
			if e != nil {
				return 0, 0, e
			}
			inStock = st.QtyMilli
			if inStock < 0 {
				inStock = 0
			}
			if inStock > itemQty {
				inStock = itemQty
			}
		}
		invPart := int64(0)
		if itemQty > 0 {
			invPart = mulDivRoundHalfUp(allocs[i], inStock, itemQty)
		}
		cogsPart := allocs[i] - invPart
		newID, e := idgen.Next()
		if e != nil {
			return 0, 0, fmt.Errorf("invoice: 取调整行主键失败: %w", e)
		}
		row := Adjust{
			InvoiceID: inv.ID, LinkID: link.ID, GoodsID: idgen.ID(items[i].GoodsID),
			WarehouseID: idgen.ID(doc.WarehouseID), BatchID: idgen.ID(items[i].BatchID),
			AmountCent: invPart, CogsCent: cogsPart,
		}
		row.ID = newID
		row.TenantID = idgen.ID(tid)
		if err := tx.Create(&row).Error; err != nil {
			return 0, 0, fmt.Errorf("invoice: 写成本调整行失败: %w", err)
		}
		actual := int64(0)
		if invPart != 0 {
			idemKey := fmt.Sprintf("invoice-adjust-%d", int64(row.ID))
			meta := bizcost.Meta{
				DocType: "cost_adjust", DocID: inv.ID, DocCode: inv.Code, LineID: row.ID,
				OriginDocType: "invoice", OriginDocID: inv.ID,
				OwnerID: inv.OwnerID, DeptID: inv.DeptID, IdemKey: &idemKey,
			}
			_, actual, e = bizcost.AdjustBy(ctx, tx, key, invPart, meta)
			if e != nil {
				return 0, 0, wrapCostAdjustError(e)
			}
			// 取整导致实际调价额与传入值有 1 分以内差异时，差额归到已售段，保证合计不变。
			cogsPart += invPart - actual
		}
		if actual != row.AmountCent || cogsPart != row.CogsCent {
			if e := tx.Model(&row).Updates(map[string]any{"amount_cent": actual, "cogs_cent": cogsPart}).Error; e != nil {
				return 0, 0, e
			}
		}
		invSum += actual
		cogsSum += cogsPart
	}
	return invSum, cogsSum, nil
}

// release 反审核 / 红冲：按调整行逐条反向重估成本，再退回已开票金额与暂估标记。
// 成功一次后状态机不再允许第二次（发票已离开 approved），因此不会重复冲。
func (s *Service) release(ctx context.Context, id idgen.ID, action docflow.Action, sc *datascope.Scope) (*View, error) {
	tid := tenantIDOf(ctx, Actor{})
	if tid == 0 {
		return nil, badReq("缺少租户上下文")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inv, e := s.lockInvoice(ctx, tx, id, tid, sc)
		if e != nil {
			return e
		}
		if !actionAllowed(inv.Status, action) {
			return conflict("当前状态 " + inv.Status + " 不能执行 " + string(action))
		}
		if e := s.guard.EnsureOpen(ctx, tid, inv.DocDate); e != nil {
			return e
		}
		links, e := s.linksOfTx(ctx, tx, inv.ID)
		if e != nil {
			return e
		}
		for i := range links {
			if e := s.releaseLink(ctx, tx, tid, inv, &links[i]); e != nil {
				return e
			}
		}
		if _, e := docflow.ApplyInTx(tx, ctx, s.guard, &Invoice{}, int64(inv.ID), inv.Status, action,
			docflow.Options{TenantID: tid, DocDate: inv.DocDate}); e != nil {
			return e
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id, sc)
}

func (s *Service) releaseLink(ctx context.Context, tx *gorm.DB, tid int64, inv *Invoice, link *Link) error {
	doc, err := s.lockStockDoc(ctx, tx, tid, link.DocID)
	if err != nil {
		return err
	}
	if err := s.guard.EnsureOpen(ctx, tid, doc.DocDate); err != nil {
		return err
	}
	var adjusts []Adjust
	if err := tx.Where("invoice_id = ? AND link_id = ?", int64(inv.ID), int64(link.ID)).Find(&adjusts).Error; err != nil {
		return err
	}
	for i := range adjusts {
		a := &adjusts[i]
		idemKey := fmt.Sprintf("invoice-adjust-reverse-%d", int64(a.ID))
		key := bizcost.Key{
			TenantID: tid, GoodsID: a.GoodsID, WarehouseID: a.WarehouseID, BatchID: a.BatchID,
		}
		meta := bizcost.Meta{
			DocType: "cost_adjust", DocID: inv.ID, DocCode: inv.Code, LineID: a.ID,
			OriginDocType: "invoice", OriginDocID: inv.ID,
			OwnerID: inv.OwnerID, DeptID: inv.DeptID, IdemKey: &idemKey,
		}
		if _, _, err := bizcost.AdjustBy(ctx, tx, key, -a.AmountCent, meta); err != nil {
			return wrapCostAdjustError(err)
		}
		if err := tx.Where("id = ?", int64(a.ID)).Delete(&Adjust{}).Error; err != nil {
			return err
		}
	}
	res := tx.WithContext(ctx).Exec(
		"UPDATE biz_stock_doc SET invoiced_cent = invoiced_cent - ?, updated_at = CURRENT_TIMESTAMP "+
			"WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL AND invoiced_cent >= ?",
		link.AmountCent, tid, doc.ID, link.AmountCent)
	if res.Error != nil {
		return fmt.Errorf("invoice: 退回已开票金额失败: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return conflict(fmt.Sprintf("单据 %s 的已开票金额不足，反冲已回滚", doc.Code))
	}
	if link.WasEstimated {
		if err := tx.WithContext(ctx).Exec(
			"UPDATE biz_stock_doc SET estimated = TRUE, updated_at = CURRENT_TIMESTAMP WHERE tenant_id = ? AND id = ?",
			tid, doc.ID).Error; err != nil {
			return fmt.Errorf("invoice: 恢复暂估标记失败: %w", err)
		}
	}
	return tx.WithContext(ctx).Model(&Link{}).Where("id = ?", int64(link.ID)).Updates(map[string]any{
		"adjust_cent": 0, "cogs_cent": 0, "was_estimated": false, "updated_at": time.Now().UTC(),
	}).Error
}

func wrapCostAdjustError(err error) error {
	// bizcost 的错误已经是带文案的 response.Error（库存为 0、期间已结账等），
	// 不要再包一层固定话术，否则会把「期间已结账」误报成「库存为 0」。
	return err
}

// ---- 内部查询 / 组装 ----

func (s *Service) lockInvoice(ctx context.Context, tx *gorm.DB, id idgen.ID, tid int64, sc *datascope.Scope) (*Invoice, error) {
	var inv Invoice
	q := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND tenant_id = ?", int64(id), tid)
	q = scopedInvoices(q, sc)
	if err := q.First(&inv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	return &inv, nil
}

func (s *Service) lockStockDoc(ctx context.Context, tx *gorm.DB, tid int64, id idgen.ID) (*stockDocLite, error) {
	var d stockDocLite
	err := tx.WithContext(ctx).Raw(
		"SELECT id, code, doc_type, doc_date, status, partner_id, warehouse_id, total_amount_cent, invoiced_cent, estimated "+
			"FROM biz_stock_doc WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL FOR UPDATE",
		tid, int64(id)).Scan(&d).Error
	if err != nil {
		return nil, fmt.Errorf("invoice: 锁定出入库单失败: %w", err)
	}
	if d.ID == 0 {
		return nil, conflict("出入库单不存在或已删除")
	}
	return &d, nil
}

func (s *Service) linkSum(ctx context.Context, tx *gorm.DB, invoiceID idgen.ID) (int64, int, error) {
	var row struct {
		Total int64
		Cnt   int
	}
	err := tx.WithContext(ctx).Model(&Link{}).Select("COALESCE(SUM(amount_cent),0) AS total, COUNT(*) AS cnt").
		Where("invoice_id = ?", int64(invoiceID)).Scan(&row).Error
	if err != nil {
		return 0, 0, err
	}
	return row.Total, row.Cnt, nil
}

func (s *Service) linksOf(ctx context.Context, invoiceID idgen.ID) ([]Link, error) {
	return s.linksOfTx(ctx, s.db, invoiceID)
}

func (s *Service) linksOfTx(ctx context.Context, tx *gorm.DB, invoiceID idgen.ID) ([]Link, error) {
	var rows []Link
	err := tx.WithContext(ctx).Where("invoice_id = ?", int64(invoiceID)).Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) linkViews(ctx context.Context, links []Link) ([]LinkView, error) {
	out := make([]LinkView, 0, len(links))
	if len(links) == 0 {
		return out, nil
	}
	tid := contextTenantID(ctx)
	ids := make([]int64, 0, len(links))
	for _, l := range links {
		ids = append(ids, int64(l.DocID))
	}
	var docs []stockDocLite
	if err := s.db.WithContext(ctx).Table("biz_stock_doc").
		Select("id, code, doc_type, doc_date, status, partner_id, warehouse_id, total_amount_cent, invoiced_cent, estimated").
		Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", int64(tid), ids).Scan(&docs).Error; err != nil {
		return nil, err
	}
	byID := make(map[int64]stockDocLite, len(docs))
	for _, d := range docs {
		byID[d.ID] = d
	}
	for _, l := range links {
		v := LinkView{
			ID: l.ID, DocType: l.DocType, DocID: l.DocID, DocCode: l.DocCode,
			AmountCent: l.AmountCent, AdjustCent: l.AdjustCent, CogsCent: l.CogsCent,
			WasEstimated: l.WasEstimated, Settle: l.Settle,
		}
		if d, ok := byID[int64(l.DocID)]; ok {
			v.DocCode = d.Code
			v.DocDate = d.DocDate
			v.TotalAmountCent = d.TotalAmountCent
			v.InvoicedCent = d.InvoicedCent
			v.RemainingCent = d.TotalAmountCent - d.InvoicedCent
			v.Estimated = d.Estimated
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) adjustmentViews(ctx context.Context, invoiceID idgen.ID) ([]AdjustView, error) {
	var rows []Adjust
	if err := s.db.WithContext(ctx).Where("invoice_id = ?", int64(invoiceID)).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AdjustView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	tid := contextTenantID(ctx)
	goodsIDs := make([]int64, 0, len(rows))
	whIDs := make([]int64, 0, len(rows))
	batchIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		goodsIDs = append(goodsIDs, int64(r.GoodsID))
		whIDs = append(whIDs, int64(r.WarehouseID))
		if r.BatchID != 0 {
			batchIDs = append(batchIDs, int64(r.BatchID))
		}
	}
	goods := s.goodsNames(ctx, tid, goodsIDs)
	whs := s.warehouseNames(ctx, tid, whIDs)
	batches := s.batchNos(ctx, tid, batchIDs)
	for _, r := range rows {
		out = append(out, AdjustView{
			ID: r.ID, LinkID: r.LinkID, GoodsID: r.GoodsID, GoodsName: goods[int64(r.GoodsID)],
			WarehouseID: r.WarehouseID, WarehouseName: whs[int64(r.WarehouseID)],
			BatchID: r.BatchID, BatchNo: batches[int64(r.BatchID)], AmountCent: r.AmountCent, CogsCent: r.CogsCent,
		})
	}
	return out, nil
}

func (s *Service) goodsNames(ctx context.Context, tid int64, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_goods").Select("id, name").
		Where("tenant_id = ? AND id IN ?", tid, ids).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (s *Service) warehouseNames(ctx context.Context, tid int64, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_warehouse").Select("id, name").
		Where("tenant_id = ? AND id IN ?", tid, ids).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (s *Service) batchNos(ctx context.Context, tid int64, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID      int64
		BatchNo string
	}
	if err := s.db.WithContext(ctx).Table("biz_batch").Select("id, batch_no").
		Where("tenant_id = ? AND id IN ?", tid, ids).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.BatchNo
	}
	return out
}

func (s *Service) buildViews(ctx context.Context, docs []Invoice) ([]View, error) {
	out := make([]View, 0, len(docs))
	if len(docs) == 0 {
		return out, nil
	}
	tid := contextTenantID(ctx)
	pids := make([]int64, 0, len(docs))
	uids := make([]int64, 0, len(docs))
	seenP, seenU := map[int64]bool{}, map[int64]bool{}
	for _, d := range docs {
		if d.PartnerID != 0 && !seenP[int64(d.PartnerID)] {
			seenP[int64(d.PartnerID)] = true
			pids = append(pids, int64(d.PartnerID))
		}
		if d.OwnerID != 0 && !seenU[int64(d.OwnerID)] {
			seenU[int64(d.OwnerID)] = true
			uids = append(uids, int64(d.OwnerID))
		}
	}
	partners := s.partnerNames(ctx, tid, pids)
	users := s.userNames(ctx, tid, uids)
	for _, d := range docs {
		p := partners[int64(d.PartnerID)]
		out = append(out, View{
			ID: d.ID, Code: d.Code, InvoiceNo: d.InvoiceNo, Direction: d.Direction,
			PartnerID: d.PartnerID, PartnerName: p, DocDate: d.DocDate,
			AmountCent: d.AmountCent, TaxCent: d.TaxCent, Status: d.Status,
			OwnerID: d.OwnerID, OwnerName: users[int64(d.OwnerID)], Period: d.Period, Remark: d.Remark,
			IssueStatus: d.IssueStatus, IssuedNo: d.IssuedNo, IssuedAt: d.IssuedAt, IssueMessage: d.IssueMessage,
			Actions: actionsOf(d.Status), Editable: editableStatus[d.Status],
			CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		})
	}
	return out, nil
}

func (s *Service) partnerNames(ctx context.Context, tid int64, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_partner").Select("id, name").
		Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", tid, ids).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (s *Service) userNames(ctx context.Context, tid int64, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID       int64
		Nickname string
		Username string
	}
	if err := s.db.WithContext(ctx).Table("sys_user").Select("id, nickname, username").
		Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", tid, ids).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		name := strings.TrimSpace(r.Nickname)
		if name == "" {
			name = r.Username
		}
		out[r.ID] = name
	}
	return out
}

func partnerIDsOf(rows []stockDocLite) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.PartnerID != 0 && !seen[r.PartnerID] {
			seen[r.PartnerID] = true
			out = append(out, r.PartnerID)
		}
	}
	return out
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.UTC().Date()
	by, bm, bd := b.UTC().Date()
	return ay == by && am == bm && ad == bd
}

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func dedupeIDs(ids []idgen.ID) []idgen.ID {
	seen := make(map[idgen.ID]bool, len(ids))
	out := make([]idgen.ID, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
