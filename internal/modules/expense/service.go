package expense

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

const docType = "expense"

// 单据方向：expense 是费用支出，income 是其他收入。两者共用一张表，统计时按 kind 分组。
const (
	KindExpense = "expense"
	KindIncome  = "income"
)

// 列表与表单的长度上限，与 migrations/business/*/029_expense.sql 的列宽一致。
const (
	maxCategoryLen = 64
	maxMethodLen   = 64
	maxAccountLen  = 128
	maxRemarkRunes = 500
)

// Actor 是操作者身份；数据范围由 handler 解析后传入。
type Actor struct {
	UserID   idgen.ID
	TenantID int64
}

// Service 是费用单业务层。
type Service struct {
	db    *gorm.DB
	seq   *bizdoc.Sequencer
	guard *bizperiod.Service
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, seq: bizdoc.New(db), guard: bizperiod.New(db)}
}

func badReq(msg string) error   { return response.BadRequest("error.bad_request").WithMsg(msg) }
func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

var editableStatus = docflow.StatusSet(docflow.StatusDraft, docflow.StatusRejected)

// actionsOf 只暴露本模块注册了路由的动作：finish/reverse 属于库存与财务单据，
// 费用单没有这两个动作，不能渲染成按钮。
func actionsOf(status string) []string {
	switch status {
	case docflow.StatusDraft, docflow.StatusRejected:
		return []string{string(docflow.ActionSubmit), string(docflow.ActionVoid)}
	case docflow.StatusSubmitted:
		return []string{string(docflow.ActionApprove), string(docflow.ActionReject)}
	case docflow.StatusApproved:
		return []string{string(docflow.ActionUnapprove)}
	}
	return []string{}
}

// scopedExpenses 与报价单同一口径：自己负责 / 本部门 / 负责人属于可见部门。
func scopedExpenses(tx *gorm.DB, sc *datascope.Scope) *gorm.DB {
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

func (s *Service) deptOf(ctx context.Context, tx *gorm.DB, tenantID int64, owner idgen.ID) (int64, error) {
	if owner == 0 {
		return 0, nil
	}
	var u struct{ DeptID int64 }
	if err := tx.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND tenant_id = ?", int64(owner), tenantID).Scan(&u).Error; err != nil {
		return 0, err
	}
	return u.DeptID, nil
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

func parseDocDate(s *string) (time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return time.Now().UTC(), nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*s))
	if err != nil {
		return time.Time{}, badReq("单据日期格式应为 YYYY-MM-DD")
	}
	return t.UTC(), nil
}

func validKind(k string) bool {
	return k == KindExpense || k == KindIncome
}

// validate 只做与数据库无关的入参校验；写库前还要过期间闸与数据范围。
func validate(f Form) (kind, category, method, account, remark string, docDate time.Time, err error) {
	kind = strings.TrimSpace(f.Kind)
	if !validKind(kind) {
		return "", "", "", "", "", time.Time{}, badReq("单据类型只能是 expense 或 income")
	}
	category = strings.TrimSpace(f.Category)
	if category == "" {
		return "", "", "", "", "", time.Time{}, badReq("请填写费用类别")
	}
	if utf8.RuneCountInString(category) > maxCategoryLen {
		return "", "", "", "", "", time.Time{}, badReq("费用类别不能超过 64 个字符")
	}
	if f.AmountCent <= 0 {
		return "", "", "", "", "", time.Time{}, badReq("金额必须大于 0")
	}
	method = strings.TrimSpace(f.Method)
	if utf8.RuneCountInString(method) > maxMethodLen {
		return "", "", "", "", "", time.Time{}, badReq("收付方式不能超过 64 个字符")
	}
	account = strings.TrimSpace(f.Account)
	if utf8.RuneCountInString(account) > maxAccountLen {
		return "", "", "", "", "", time.Time{}, badReq("账户不能超过 128 个字符")
	}
	remark = strings.TrimSpace(f.Remark)
	if utf8.RuneCountInString(remark) > maxRemarkRunes {
		return "", "", "", "", "", time.Time{}, badReq("备注不能超过 500 个字符")
	}
	docDate, err = parseDocDate(f.DocDate)
	if err != nil {
		return "", "", "", "", "", time.Time{}, err
	}
	return kind, category, method, account, remark, docDate, nil
}

// Save 新建或修改费用单。只有草稿/已驳回能改；状态只能走动作路由。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form, ac Actor, sc *datascope.Scope) (*View, error) {
	kind, category, method, account, remark, docDate, err := validate(f)
	if err != nil {
		return nil, err
	}
	tid := tenantIDOf(ctx, ac)
	if tid == 0 {
		return nil, badReq("缺少租户上下文")
	}
	if err := s.guard.EnsureOpen(ctx, tid, docDate); err != nil {
		return nil, err
	}
	period := docDate.Format("2006-01")
	var savedID idgen.ID

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var doc Expense
		owner := f.OwnerID
		if id == 0 {
			if owner == 0 {
				owner = ac.UserID
			}
		} else {
			q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
			q = scopedExpenses(q, sc)
			if e := q.First(&doc).Error; e != nil {
				if errors.Is(e, gorm.ErrRecordNotFound) {
					return response.NotFound("error.not_found")
				}
				return e
			}
			if !editableStatus[doc.Status] {
				return conflict("只有草稿/已驳回的费用单能修改，当前状态 " + doc.Status)
			}
			// 前端不编辑负责人：没传就沿用原负责人，避免被保存人悄悄改走。
			if owner == 0 {
				owner = doc.OwnerID
			}
		}
		if err := s.canOwn(ctx, tx, sc, tid, owner); err != nil {
			return err
		}
		dept, err := s.deptOf(ctx, tx, tid, owner)
		if err != nil {
			return err
		}

		if id == 0 {
			code := strings.TrimSpace(f.Code)
			if code == "" {
				c, e := s.seq.NextInTx(tx, ctx, tid, docType, docDate)
				if e != nil {
					return e
				}
				code = c
			}
			doc = Expense{
				Code: code, Kind: kind, Category: category, PartnerID: f.PartnerID,
				DocDate: docDate, AmountCent: f.AmountCent, Method: method, Account: account,
				Status: docflow.StatusDraft, OwnerID: owner, DeptID: idgen.ID(dept),
				Period: period, Remark: remark,
			}
			doc.TenantID = idgen.ID(tid)
			if e := tx.Create(&doc).Error; e != nil {
				return e
			}
			savedID = doc.ID
			return nil
		}

		if e := tx.Model(&doc).Updates(map[string]any{
			"kind": kind, "category": category, "partner_id": int64(f.PartnerID),
			"doc_date": docDate, "amount_cent": f.AmountCent, "method": method, "account": account,
			"owner_id": int64(owner), "dept_id": dept, "period": period, "remark": remark,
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

// Get 返回费用单详情；范围外与不存在同样 404。
func (s *Service) Get(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*View, error) {
	tid, _ := tenant.From(ctx)
	var doc Expense
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedExpenses(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	views, err := s.buildViews(ctx, []Expense{doc})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// List 分页列表，按数据范围裁剪。
func (s *Service) List(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]View, int64, error) {
	tid, _ := tenant.From(ctx)
	tx := s.db.WithContext(ctx).Model(&Expense{}).Where("tenant_id = ?", int64(tid))
	tx = scopedExpenses(tx, sc)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("code LIKE ? OR category LIKE ? OR remark LIKE ?", like, like, like)
	}
	if kind := strings.TrimSpace(q.Kind); kind != "" {
		tx = tx.Where("kind = ?", kind)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		tx = tx.Where("status = ?", st)
	}
	var total int64
	if err := tx.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var docs []Expense
	if err := tx.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&docs).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.buildViews(ctx, docs)
	return views, total, err
}

// Delete 删除草稿/已驳回的费用单（软删）。
func (s *Service) Delete(ctx context.Context, id idgen.ID, sc *datascope.Scope) error {
	tid, _ := tenant.From(ctx)
	var doc Expense
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedExpenses(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NotFound("error.not_found")
		}
		return err
	}
	if !editableStatus[doc.Status] {
		return conflict("只有草稿/已驳回的费用单能删除，当前状态 " + doc.Status)
	}
	return s.db.WithContext(ctx).Delete(&doc).Error
}

// Act 执行状态动作；矩阵与 CAS 仍由 docflow 一家负责，期间闸在这里补上。
func (s *Service) Act(ctx context.Context, id idgen.ID, action docflow.Action, sc *datascope.Scope) (*View, error) {
	tid, _ := tenant.From(ctx)
	var doc Expense
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedExpenses(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	allowed := false
	for _, a := range actionsOf(doc.Status) {
		if a == string(action) {
			allowed = true
		}
	}
	if !allowed {
		return nil, conflict("当前状态 " + doc.Status + " 不能执行 " + string(action))
	}
	if _, err := docflow.Apply(ctx, s.db, s.guard, &Expense{}, int64(id), doc.Status, action,
		docflow.Options{TenantID: int64(tid), DocDate: doc.DocDate}); err != nil {
		return nil, err
	}
	return s.Get(ctx, id, sc)
}

// buildViews 回带往来单位与负责人名称（一次一类，不逐行查）。
func (s *Service) buildViews(ctx context.Context, docs []Expense) ([]View, error) {
	out := make([]View, 0, len(docs))
	if len(docs) == 0 {
		return out, nil
	}
	tid, _ := tenant.From(ctx)
	partnerIDs, userIDs := map[int64]bool{}, map[int64]bool{}
	add := func(set map[int64]bool, id idgen.ID) {
		if id != 0 {
			set[int64(id)] = true
		}
	}
	for _, d := range docs {
		add(partnerIDs, d.PartnerID)
		add(userIDs, d.OwnerID)
	}
	partners := map[int64][2]string{}
	var prows []struct {
		ID         int64
		Code, Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_partner").Select("id, code, name").
		Where("tenant_id = ? AND id IN ?", int64(tid), keyList(partnerIDs)).Scan(&prows).Error; err != nil {
		return nil, err
	}
	for _, r := range prows {
		partners[r.ID] = [2]string{r.Code, r.Name}
	}
	users := map[int64]string{}
	var urows []struct {
		ID       int64
		Nickname string
	}
	if err := s.db.WithContext(ctx).Table("sys_user").Select("id, nickname").
		Where("tenant_id = ? AND id IN ?", int64(tid), keyList(userIDs)).Scan(&urows).Error; err != nil {
		return nil, err
	}
	for _, r := range urows {
		users[r.ID] = r.Nickname
	}

	for _, d := range docs {
		p := partners[int64(d.PartnerID)]
		out = append(out, View{
			ID: d.ID, Code: d.Code, Kind: d.Kind, Category: d.Category,
			PartnerID: d.PartnerID, PartnerCode: p[0], PartnerName: p[1],
			DocDate: d.DocDate, AmountCent: d.AmountCent, Method: d.Method, Account: d.Account,
			Status: d.Status, OwnerID: d.OwnerID, OwnerName: users[int64(d.OwnerID)],
			Period: d.Period, Remark: d.Remark,
			Actions: actionsOf(d.Status), Editable: editableStatus[d.Status],
		})
	}
	return out, nil
}

func keyList(set map[int64]bool) []int64 {
	out := make([]int64, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}
