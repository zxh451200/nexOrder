package quotation

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizamount"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

const docType = "quotation"

// Actor 是操作者身份；数据范围由 handler 解析后传入。
type Actor struct {
	UserID   idgen.ID
	TenantID int64
}

// Service 是报价单业务层。报价不产生库存/往来变动，只维护价格承诺与状态。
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

// actionsOf 只暴露本模块注册了路由的动作；docflow 矩阵里还有 finish/reverse，
// 报价单没有这两个动作的路由，不能渲染成按钮。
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

// scopedQuotes 与销售单同一口径：自己负责 / 本部门 / 负责人属于可见部门。
func scopedQuotes(tx *gorm.DB, sc *datascope.Scope) *gorm.DB {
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

func parseOptDate(s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*s))
	if err != nil {
		return nil, badReq("有效期格式应为 YYYY-MM-DD")
	}
	u := t.UTC()
	return &u, nil
}

type preparedLine struct {
	f   ItemForm
	amt bizamount.Line
}

func prepareLines(items []ItemForm, discount int64) ([]preparedLine, int64, int64, int64, error) {
	if len(items) == 0 {
		return nil, 0, 0, 0, badReq("明细不能为空")
	}
	if len(items) > 1000 {
		return nil, 0, 0, 0, badReq("单张报价单最多 1000 行")
	}
	if discount < 0 {
		return nil, 0, 0, 0, badReq("整单折让不能为负")
	}
	out := make([]preparedLine, 0, len(items))
	var qty, total, tax int64
	for i := range items {
		it := items[i]
		if it.GoodsID == 0 {
			return nil, 0, 0, 0, badReq("明细第 " + strconv.Itoa(i+1) + " 行缺少商品")
		}
		amt, err := bizamount.CalcLine(it.QtyMilli, it.UnitPriceMicro, it.DiscountCent, it.TaxRateMicro)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		qty += it.QtyMilli
		total += amt.TotalCent
		tax += amt.TaxCent
		out = append(out, preparedLine{f: it, amt: amt})
	}
	total -= discount
	if total < 0 {
		return nil, 0, 0, 0, badReq("整单折让不能超过明细合计")
	}
	return out, qty, total, tax, nil
}

// Save 新建或修改报价单。只有草稿/已驳回能改；状态只能走动作路由。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form, ac Actor, sc *datascope.Scope) (*View, error) {
	docDate, err := parseDocDate(f.DocDate)
	if err != nil {
		return nil, err
	}
	validUntil, err := parseOptDate(f.ValidUntil)
	if err != nil {
		return nil, err
	}
	if validUntil != nil && validUntil.Before(docDate) {
		return nil, badReq("有效期不能早于单据日期")
	}
	if f.CustomerID == 0 {
		return nil, badReq("请选择客户")
	}
	prep, qty, total, tax, err := prepareLines(f.Items, f.DiscountCent)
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
	owner := f.OwnerID
	if owner == 0 {
		owner = ac.UserID
	}
	if err := s.canOwn(ctx, s.db, sc, tid, owner); err != nil {
		return nil, err
	}
	period := docDate.Format("2006-01")
	remark := strings.TrimSpace(f.Remark)
	var savedID idgen.ID

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var doc Quotation
		if id == 0 {
			code := strings.TrimSpace(f.Code)
			if code == "" {
				c, e := s.seq.NextInTx(tx, ctx, tid, docType, docDate)
				if e != nil {
					return e
				}
				code = c
			}
			dept, e := s.deptOf(ctx, tx, tid, owner)
			if e != nil {
				return e
			}
			doc = Quotation{
				Code: code, CustomerID: f.CustomerID, WarehouseID: f.WarehouseID,
				DocDate: docDate, ValidUntil: validUntil, Status: docflow.StatusDraft,
				OwnerID: owner, DeptID: idgen.ID(dept), Period: period,
				DiscountCent: f.DiscountCent, Remark: remark,
			}
			doc.TenantID = idgen.ID(tid)
			if e := tx.Create(&doc).Error; e != nil {
				return e
			}
			savedID = doc.ID
		} else {
			q := tx.Where("id = ? AND tenant_id = ?", int64(id), tid)
			q = scopedQuotes(q, sc)
			if e := q.First(&doc).Error; e != nil {
				if errors.Is(e, gorm.ErrRecordNotFound) {
					return response.NotFound("error.not_found")
				}
				return e
			}
			if !editableStatus[doc.Status] {
				return conflict("只有草稿/已驳回的报价单能修改，当前状态 " + doc.Status)
			}
			dept, e := s.deptOf(ctx, tx, tid, owner)
			if e != nil {
				return e
			}
			if e := tx.Model(&doc).Updates(map[string]any{
				"customer_id": f.CustomerID, "warehouse_id": f.WarehouseID,
				"doc_date": docDate, "valid_until": validUntil, "owner_id": int64(owner),
				"dept_id": dept, "period": period, "discount_cent": f.DiscountCent, "remark": remark,
			}).Error; e != nil {
				return e
			}
			if e := tx.Where("doc_id = ?", int64(doc.ID)).Delete(&QuotationItem{}).Error; e != nil {
				return e
			}
			savedID = doc.ID
		}

		rows := make([]QuotationItem, 0, len(prep))
		for i, p := range prep {
			it := QuotationItem{
				DocID: doc.ID, LineNo: i + 1, GoodsID: p.f.GoodsID, SkuID: p.f.SkuID, BatchID: p.f.BatchID,
				UOM: strings.TrimSpace(p.f.UOM), QtyMilli: p.f.QtyMilli,
				UOM2: strings.TrimSpace(p.f.UOM2), Qty2Milli: p.f.Qty2Milli,
				UnitPriceMicro: p.f.UnitPriceMicro, AmountCent: p.amt.AmountCent,
				DiscountCent: p.f.DiscountCent, TaxRateMicro: p.f.TaxRateMicro, TaxCent: p.amt.TaxCent,
				Remark: strings.TrimSpace(p.f.Remark),
			}
			it.TenantID = idgen.ID(tid)
			rows = append(rows, it)
		}
		if len(rows) > 0 {
			if e := tx.Create(&rows).Error; e != nil {
				return e
			}
		}
		return tx.Model(&Quotation{}).Where("id = ?", int64(doc.ID)).Updates(map[string]any{
			"total_qty_milli": qty, "total_amount_cent": total, "tax_cent": tax,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, savedID, sc)
}

// Get 返回报价单详情；范围外与不存在同样 404。
func (s *Service) Get(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*View, error) {
	tid, _ := tenant.From(ctx)
	var doc Quotation
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedQuotes(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	var items []QuotationItem
	if err := s.db.WithContext(ctx).Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	views, err := s.buildViews(ctx, []Quotation{doc}, map[idgen.ID][]QuotationItem{doc.ID: items})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// List 分页列表，按数据范围裁剪。
func (s *Service) List(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]View, int64, error) {
	tid, _ := tenant.From(ctx)
	tx := s.db.WithContext(ctx).Model(&Quotation{}).Where("tenant_id = ?", int64(tid))
	tx = scopedQuotes(tx, sc)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("code LIKE ? OR remark LIKE ?", like, like)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		tx = tx.Where("status = ?", st)
	}
	var total int64
	if err := tx.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var docs []Quotation
	if err := tx.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&docs).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]int64, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, int64(d.ID))
	}
	byDoc := map[idgen.ID][]QuotationItem{}
	if len(ids) > 0 {
		var items []QuotationItem
		if err := s.db.WithContext(ctx).Where("doc_id IN ?", ids).Order("line_no ASC").Find(&items).Error; err != nil {
			return nil, 0, err
		}
		for _, it := range items {
			byDoc[it.DocID] = append(byDoc[it.DocID], it)
		}
	}
	views, err := s.buildViews(ctx, docs, byDoc)
	return views, total, err
}

// Delete 删除草稿/已驳回的报价单；明细硬删、主单软删。
func (s *Service) Delete(ctx context.Context, id idgen.ID, sc *datascope.Scope) error {
	tid, _ := tenant.From(ctx)
	var doc Quotation
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedQuotes(q, sc)
	if err := q.First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NotFound("error.not_found")
		}
		return err
	}
	if !editableStatus[doc.Status] {
		return conflict("只有草稿/已驳回的报价单能删除，当前状态 " + doc.Status)
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("doc_id = ?", int64(doc.ID)).Delete(&QuotationItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&doc).Error
	})
}

// Act 执行状态动作；矩阵与 CAS 仍由 docflow 一家负责。
func (s *Service) Act(ctx context.Context, id idgen.ID, action docflow.Action, sc *datascope.Scope) (*View, error) {
	tid, _ := tenant.From(ctx)
	var doc Quotation
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedQuotes(q, sc)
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
	if _, err := docflow.Apply(ctx, s.db, nil, &Quotation{}, int64(id), doc.Status, action,
		docflow.Options{TenantID: int64(tid)}); err != nil {
		return nil, err
	}
	return s.Get(ctx, id, sc)
}

// buildViews 回带客户/仓库/负责人/商品/规格名称（一次一类，不逐行查）。
func (s *Service) buildViews(ctx context.Context, docs []Quotation, items map[idgen.ID][]QuotationItem) ([]View, error) {
	out := make([]View, 0, len(docs))
	if len(docs) == 0 {
		return out, nil
	}
	tid, _ := tenant.From(ctx)
	partnerIDs, whIDs, userIDs, goodsIDs, skuIDs := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	add := func(set map[int64]bool, id idgen.ID) {
		if id != 0 {
			set[int64(id)] = true
		}
	}
	for _, d := range docs {
		add(partnerIDs, d.CustomerID)
		add(whIDs, d.WarehouseID)
		add(userIDs, d.OwnerID)
		for _, it := range items[d.ID] {
			add(goodsIDs, it.GoodsID)
			add(skuIDs, it.SkuID)
		}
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
	whs := map[int64]string{}
	var wrows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_warehouse").Select("id, name").
		Where("tenant_id = ? AND id IN ?", int64(tid), keyList(whIDs)).Scan(&wrows).Error; err != nil {
		return nil, err
	}
	for _, r := range wrows {
		whs[r.ID] = r.Name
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
	goods := map[int64][2]string{}
	var grows []struct {
		ID         int64
		Code, Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_goods").Select("id, code, name").
		Where("tenant_id = ? AND id IN ?", int64(tid), keyList(goodsIDs)).Scan(&grows).Error; err != nil {
		return nil, err
	}
	for _, r := range grows {
		goods[r.ID] = [2]string{r.Code, r.Name}
	}
	skus := map[int64][2]string{}
	var srows []struct {
		ID         int64
		Code, Spec string
	}
	if err := s.db.WithContext(ctx).Table("biz_goods_sku").Select("id, code, spec").
		Where("tenant_id = ? AND id IN ?", int64(tid), keyList(skuIDs)).Scan(&srows).Error; err != nil {
		return nil, err
	}
	for _, r := range srows {
		skus[r.ID] = [2]string{r.Code, r.Spec}
	}

	for _, d := range docs {
		p := partners[int64(d.CustomerID)]
		v := View{
			ID: d.ID, Code: d.Code, CustomerID: d.CustomerID, CustomerCode: p[0], CustomerName: p[1],
			WarehouseID: d.WarehouseID, WarehouseName: whs[int64(d.WarehouseID)],
			DocDate: d.DocDate, Status: d.Status, OwnerID: d.OwnerID, OwnerName: users[int64(d.OwnerID)],
			Period: d.Period, TotalQtyMilli: d.TotalQtyMilli, TotalAmountCent: d.TotalAmountCent,
			DiscountCent: d.DiscountCent, TaxCent: d.TaxCent, Remark: d.Remark,
			Actions: actionsOf(d.Status), Editable: editableStatus[d.Status], Items: []ItemView{},
		}
		if d.ValidUntil != nil {
			str := d.ValidUntil.Format("2006-01-02")
			v.ValidUntil = &str
		}
		for _, it := range items[d.ID] {
			g := goods[int64(it.GoodsID)]
			sk := skus[int64(it.SkuID)]
			v.Items = append(v.Items, ItemView{
				ID: it.ID, LineNo: it.LineNo, GoodsID: it.GoodsID, GoodsCode: g[0], GoodsName: g[1],
				SkuID: it.SkuID, SkuCode: sk[0], SkuSpec: sk[1], BatchID: it.BatchID, UOM: it.UOM,
				QtyMilli: it.QtyMilli, UOM2: it.UOM2, Qty2Milli: it.Qty2Milli,
				UnitPriceMicro: it.UnitPriceMicro, AmountCent: it.AmountCent, DiscountCent: it.DiscountCent,
				TaxRateMicro: it.TaxRateMicro, TaxCent: it.TaxCent, TotalCent: it.AmountCent - it.DiscountCent + it.TaxCent,
				Remark: it.Remark,
			})
		}
		out = append(out, v)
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
