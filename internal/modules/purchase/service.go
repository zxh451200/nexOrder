package purchase

import (
	"context"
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

// Service 是采购单据链的业务层。
//
// 租户隔离两条来路：模型查询由 core/database 的 tenantScope 自动追加（所以所有读写都带 ctx）；
// Table() 裸表查询（主数据反查、明细累加）不经过那个回调，租户条件显式写。
// 只经 gorm 参数化查询，不拼字符串 SQL。
type Service struct {
	db    *gorm.DB
	seq   *bizdoc.Sequencer
	guard docflow.Guard
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, seq: bizdoc.New(db), guard: bizperiod.New(db)}
}

func conflict(msg string) error {
	return response.Conflict("error.conflict").WithMsg(msg)
}

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

// dedupeIDs 保序去重，供批量校验与批量删除用。
func dedupeIDs(ids []idgen.ID) []int64 {
	seen := make(map[idgen.ID]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, int64(id))
	}
	return out
}

// parseDocDate 解析业务日期；留空按今天。DATE 列不接受 Go 零值（0001-01-01 超出 MySQL 范围），
// 所以这里一定返回一个非零时间。
func parseDocDate(s *string) (time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return time.Now().UTC(), nil
	}
	t, err := parseTime(s)
	if err != nil || t == nil {
		return time.Time{}, badCalc("单据日期格式应为 YYYY-MM-DD")
	}
	return t.UTC(), nil
}

// ---------------------------------------------------------------- 组装视图

func toItemView(m *PurchaseItem) ItemView {
	return ItemView{
		ID: m.ID, DocID: m.DocID, LineNo: m.LineNo, GoodsID: m.GoodsID,
		SkuID: m.SkuID, BatchID: m.BatchID, UOM: m.UOM, QtyMilli: m.QtyMilli,
		UOM2: m.UOM2, Qty2Milli: m.Qty2Milli, UnitPriceMicro: m.UnitPriceMicro,
		AmountCent: m.AmountCent, DiscountCent: m.DiscountCent,
		TaxRateMicro: m.TaxRateMicro, TaxCent: m.TaxCent,
		TotalCent:     m.AmountCent - m.DiscountCent + m.TaxCent,
		CostMicro:     m.CostMicro,
		ReceivedMilli: m.ReceivedMilli, ReturnedMilli: m.ReturnedMilli,
		RemainingQtyMilli: m.QtyMilli - m.ReturnedMilli,
		OriginLineID:      m.OriginLineID, Remark: m.Remark,
	}
}

func toView(m *Purchase) View {
	return View{
		ID: m.ID, Code: m.Code, DocDate: m.DocDate, Status: m.Status, Period: m.Period,
		OwnerID: m.OwnerID, DeptID: m.DeptID, SupplierID: m.SupplierID, WarehouseID: m.WarehouseID,
		OriginDocType: m.OriginDocType, OriginDocID: m.OriginDocID,
		TotalQtyMilli: m.TotalQtyMilli, TotalAmountCent: m.TotalAmountCent,
		DiscountCent: m.DiscountCent, TaxCent: m.TaxCent, SettledCent: m.SettledCent,
		Estimated: m.Estimated,
		Remark:    m.Remark, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
		Actions:    actionsOf(m.Status),
		Editable:   editableStatus[m.Status],
		Returnable: returnableStatus[m.Status],
		LineCount:  len(m.Items),
	}
}

func toReturnView(m *PurchaseReturn) ReturnView {
	return ReturnView{
		ID: m.ID, Code: m.Code, DocDate: m.DocDate, Status: m.Status, Reason: m.Reason, ReasonCode: m.ReasonCode,
		OriginDocID: m.OriginDocID, TotalQtyMilli: m.TotalQtyMilli, TotalAmountCent: m.TotalAmountCent,
		SupplierID: m.SupplierID, WarehouseID: m.WarehouseID, Remark: m.Remark, CreatedAt: m.CreatedAt,
		Actions: actionsOf(m.Status),
	}
}

func toReturnItemView(m *PurchaseReturnItem) ReturnItemView {
	return ReturnItemView{
		ID: m.ID, DocID: m.DocID, LineNo: m.LineNo, GoodsID: m.GoodsID, UOM: m.UOM, QtyMilli: m.QtyMilli,
		UnitPriceMicro: m.UnitPriceMicro, AmountCent: m.AmountCent, DiscountCent: m.DiscountCent,
		TaxRateMicro: m.TaxRateMicro, TaxCent: m.TaxCent, OriginLineID: m.OriginLineID, Remark: m.Remark,
	}
}

// actionsOf 把状态转换成可用动作名，前端只渲染能点的按钮。
func actionsOf(status string) []string {
	list := docflow.Allowed(status)
	out := make([]string, 0, len(list))
	for _, a := range list {
		out = append(out, string(a))
	}
	return out
}

// fill 给一批视图带出关联名称。一页一次（四类主数据各一次 IN），不逐行查。
// 上下文里没有租户（异步任务、平台级调用）时名称留空：这是显示层，不该因此让整页失败。
func (s *Service) fill(ctx context.Context, views ...*View) error {
	tid, ok := tenant.From(ctx)
	if !ok {
		return nil
	}
	pool := newIDPool()
	for _, v := range views {
		pool.addPartner(v.SupplierID)
		pool.addWarehouse(v.WarehouseID)
		pool.addUser(v.OwnerID)
		for i := range v.Items {
			pool.addGoods(v.Items[i].GoodsID)
			pool.addSku(v.Items[i].SkuID)
		}
		for i := range v.Returns {
			pool.addWarehouse(v.Returns[i].WarehouseID)
			for j := range v.Returns[i].Items {
				pool.addGoods(v.Returns[i].Items[j].GoodsID)
			}
		}
	}
	book, err := s.loadNames(ctx, int64(tid), pool)
	if err != nil {
		return err
	}
	for _, v := range views {
		if p := book.partner(v.SupplierID); p.Name != "" {
			v.SupplierCode, v.SupplierName = p.Code, p.Name
		}
		v.WarehouseName = book.warehouse(v.WarehouseID)
		v.OwnerName = book.user(v.OwnerID)
		for i := range v.Items {
			if sk := book.sku(v.Items[i].SkuID); sk.Code != "" {
				v.Items[i].SkuCode, v.Items[i].SkuSpec = sk.Code, sk.Spec
			}
			if g := book.good(v.Items[i].GoodsID); g.Name != "" {
				v.Items[i].GoodsCode, v.Items[i].GoodsName = g.Code, g.Name
			}
		}
		for i := range v.Returns {
			v.Returns[i].WarehouseName = book.warehouse(v.Returns[i].WarehouseID)
			for j := range v.Returns[i].Items {
				if g := book.good(v.Returns[i].Items[j].GoodsID); g.Name != "" {
					v.Returns[i].Items[j].GoodsCode, v.Returns[i].Items[j].GoodsName = g.Code, g.Name
				}
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------- 读

// List 分页列表：关键字打单号/备注，筛选项是固定列名，再按操作者数据范围裁剪。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Purchase{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(code LIKE ? OR remark LIKE ?)", like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = scopedDocs(base, q.Scope, "owner_id", "dept_id").Session(&gorm.Session{})

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Purchase
	err := base.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	views := make([]View, len(rows))
	ptrs := make([]*View, len(rows))
	for i := range rows {
		views[i] = toView(&rows[i])
		ptrs[i] = &views[i]
	}
	if err := s.fillLines(ctx, ptrs); err != nil {
		return nil, 0, err
	}
	if err := s.fill(ctx, ptrs...); err != nil {
		return nil, 0, err
	}
	return views, total, nil
}

// fillLines 给列表补行「条数」这一个数字。
// 逐单查一次是 N+1，整页查明细再把每行都塞进响应又太大，所以一次 GROUP BY 只取计数。
func (s *Service) fillLines(ctx context.Context, views []*View) error {
	if len(views) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(views))
	at := make(map[int64]int, len(views))
	for _, v := range views {
		ids = append(ids, int64(v.ID))
		at[int64(v.ID)] = 0
	}
	var rows []struct {
		DocID int64
		Cnt   int
	}
	err := s.db.WithContext(ctx).Table(tableDocItem).
		Select("doc_id, COUNT(1) AS cnt").Where("doc_id IN ?", ids).Group("doc_id").Scan(&rows).Error
	if err != nil {
		return fmt.Errorf("purchase: 统计单据行数失败: %w", err)
	}
	// 明细表没有 deleted_at，行随主单生死，所以这里不需要过滤软删。
	seen := make(map[int64]int, len(rows))
	for _, r := range rows {
		seen[r.DocID] = r.Cnt
	}
	for _, v := range views {
		if c, ok := seen[int64(v.ID)]; ok {
			v.LineCount = c
		} else {
			v.LineCount = at[int64(v.ID)]
		}
	}
	return nil
}

// Get 详情：主表 + 明细 + 由这张单生成的退货单（含退货明细）。
func (s *Service) Get(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.doc(ctx, id)
	if err != nil {
		return nil, err
	}
	items, err := s.itemsOf(ctx, id)
	if err != nil {
		return nil, err
	}
	returns, err := s.returnsOf(ctx, id)
	if err != nil {
		return nil, err
	}
	v := toView(m)
	v.Items = items
	v.LineCount = len(items)
	v.Returns = returns
	view := &v
	if err := s.fill(ctx, view); err != nil {
		return nil, err
	}
	return view, nil
}

func (s *Service) doc(ctx context.Context, id idgen.ID) (*Purchase, error) {
	var m Purchase
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Service) itemsOf(ctx context.Context, docID idgen.ID) ([]ItemView, error) {
	var rows []PurchaseItem
	err := s.db.WithContext(ctx).Where("doc_id = ?", int64(docID)).Order("line_no ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]ItemView, len(rows))
	for i := range rows {
		out[i] = toItemView(&rows[i])
	}
	return out, nil
}

func (s *Service) returnsOf(ctx context.Context, docID idgen.ID) ([]ReturnView, error) {
	var rows []PurchaseReturn
	err := s.db.WithContext(ctx).
		Where("origin_doc_id = ? AND origin_doc_type = ?", int64(docID), originDocType).
		Order("id DESC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]ReturnView, len(rows))
	for i := range rows {
		out[i] = toReturnView(&rows[i])
	}
	if len(out) == 0 {
		return out, nil
	}
	// 退货明细同样一次 IN 取回，再按单分组，避免逐单查。
	ids := make([]int64, 0, len(out))
	for _, r := range out {
		ids = append(ids, int64(r.ID))
	}
	var items []PurchaseReturnItem
	err = s.db.WithContext(ctx).Where("doc_id IN ?", ids).Order("line_no ASC").Find(&items).Error
	if err != nil {
		return nil, err
	}
	byDoc := make(map[int64][]ReturnItemView, len(out))
	for i := range items {
		k := int64(items[i].DocID)
		byDoc[k] = append(byDoc[k], toReturnItemView(&items[i]))
	}
	for i := range out {
		out[i].Items = byDoc[int64(out[i].ID)]
	}
	return out, nil
}

// ---------------------------------------------------------------- 写

// preparedLine 是一行明细的重算结果：请求原值 + 后端算出来的金额三件套。
type preparedLine struct {
	f      ItemForm
	amount lineAmount
}

// totals 是整单合计。
type totals struct {
	qtyMilli   int64
	amountCent int64
	taxCent    int64
}

// prepareLines 逐行重算金额并汇总。合计一律在这里由明细算出，请求体里的金额字段不参与。
func prepareLines(items []ItemForm, headerDiscountCent int64) ([]preparedLine, totals, error) {
	if len(items) == 0 {
		return nil, totals{}, badCalc("采购单至少要有 1 行明细")
	}
	if len(items) > maxItems {
		return nil, totals{}, badCalc(fmt.Sprintf("单张单据最多 %d 行明细", maxItems))
	}
	if headerDiscountCent < 0 {
		return nil, totals{}, badCalc("整单折让不能为负")
	}
	prepared := make([]preparedLine, 0, len(items))
	var t totals
	for i, it := range items {
		if it.GoodsID == 0 {
			return nil, t, badCalc(fmt.Sprintf("第 %d 行未选择商品", i+1))
		}
		a, err := calcLine(it.QtyMilli, it.UnitPriceMicro, it.DiscountCent, it.TaxRateMicro)
		if err != nil {
			return nil, t, err
		}
		prepared = append(prepared, preparedLine{f: it, amount: a})
		t.qtyMilli += it.QtyMilli
		t.amountCent += a.TotalCent
		t.taxCent += a.TaxCent
	}
	t.amountCent -= headerDiscountCent
	if t.amountCent < 0 {
		return nil, totals{}, badCalc("整单折让不能超过各行合计")
	}
	if t.qtyMilli <= 0 {
		return nil, totals{}, badCalc("合计数量必须大于 0")
	}
	return prepared, t, nil
}

// canOwn 判断受限操作者能否把单据负责人设成某个用户：只能是自己或自己可见部门的人。
// 不拦这一步的话，「仅本人」范围的业务员就能把单挂给部门外的人，绕开刚做出来的裁剪。
func (s *Service) canOwn(ctx context.Context, tx *gorm.DB, sc *datascope.Scope, tenantID int64, owner idgen.ID) error {
	if sc == nil || !sc.Limited() {
		return nil
	}
	if owner == sc.UserID {
		return nil
	}
	var u struct{ DeptID int64 }
	err := tx.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", int64(owner), tenantID).Scan(&u).Error
	if err != nil {
		return err
	}
	if u.DeptID != 0 && sc.HasDept(u.DeptID) {
		return nil
	}
	return response.Forbidden("error.forbidden").WithMsg("负责人超出你的数据范围")
}

// deptOf 取某用户当前所属部门，作为单据的 dept_id 快照。查不到就留 0（无部门归属），
// 裁剪条件里 owner_id 那条支路仍然覆盖得到这张单。
func (s *Service) deptOf(ctx context.Context, tx *gorm.DB, tenantID int64, owner idgen.ID) (int64, error) {
	if owner == 0 {
		return 0, nil
	}
	var u struct{ DeptID int64 }
	err := tx.WithContext(ctx).Table("sys_user").Select("dept_id").
		Where("id = ? AND tenant_id = ?", int64(owner), tenantID).Scan(&u).Error
	if err != nil {
		return 0, err
	}
	// Scan 查不到行时不报错也不赋值，DeptID 保持 0，正是我们要的「无部门归属」。
	return u.DeptID, nil
}

// Save 新建（id 为 0）或修改一张采购订单：取号、主表 upsert、明细差异同步、合计重算，全在一个事务里。
//
// 三件刻意的约定：
//   - 单号：新建时请求留空就由 bizdoc.NextInTx 在同一事务里取号，插单失败连号一起回滚，号段不留空洞；
//     修改时单号不可变——单号是打印件和往来台账的引用键，改了就没有对账锚点。
//   - 状态：不接受供应商端传 status。新建固定 draft，其余状态只能走动作路由，
//     否则任何人 POST 一个 status=approved 就能伪造审核。
//   - 可改性：只有草稿/已驳回能改，已审核要先反审核退回草稿，避免改完单据与库存、往来不一致。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form, actor Actor, sc *datascope.Scope) (*View, error) {
	docDate, err := parseDocDate(f.DocDate)
	if err != nil {
		return nil, err
	}
	prepared, t, err := prepareLines(f.Items, f.DiscountCent)
	if err != nil {
		return nil, err
	}
	tenantID := int64(actor.TenantID)
	if tenantID == 0 {
		if tid, ok := tenant.From(ctx); ok {
			tenantID = int64(tid)
		}
	}
	if tenantID == 0 {
		return nil, badCalc("缺少租户上下文，无法建单")
	}

	var docID = id
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var (
			doc     Purchase
			created = id == 0
		)
		if created {
			doc = Purchase{Code: strings.TrimSpace(f.Code), DocDate: docDate, Status: docflow.StatusDraft}
			doc.TenantID = idgen.ID(tenantID)
		} else {
			var cur Purchase
			err := tx.WithContext(ctx).First(&cur, "id = ?", int64(id)).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return response.NotFound("error.not_found")
			}
			if err != nil {
				return err
			}
			if !editableStatus[cur.Status] {
				return conflict("单据状态为 " + cur.Status + "，不能修改；请先反审核退回草稿")
			}
			doc = cur
			doc.DocDate = docDate
		}

		// 负责人：请求没给就沿用单据原值（新建时是自己），部门跟着负责人走。
		ownerID := f.OwnerID
		if ownerID == 0 {
			if created {
				ownerID = actor.UserID
			} else {
				ownerID = doc.OwnerID
			}
		}
		if err := s.canOwn(ctx, tx, sc, tenantID, ownerID); err != nil {
			return err
		}
		deptID, err := s.deptOf(ctx, tx, tenantID, ownerID)
		if err != nil {
			return err
		}

		doc.SupplierID = f.SupplierID
		doc.WarehouseID = f.WarehouseID
		doc.OwnerID = ownerID
		doc.DeptID = idgen.ID(deptID)
		doc.Period = bizperiod.Key(docDate)
		doc.DiscountCent = f.DiscountCent
		doc.Remark = strings.TrimSpace(f.Remark)
		doc.TotalQtyMilli = t.qtyMilli
		doc.TotalAmountCent = t.amountCent
		doc.TaxCent = t.taxCent
		// 暂估：新建默认非暂估；编辑只在请求显式带了 estimated 时才改，
		// nil 表示本次提交没表态，保持库里的原值（旧前端不传这个字段）。
		if created {
			doc.Estimated = f.Estimated != nil && *f.Estimated
		} else if f.Estimated != nil {
			doc.Estimated = *f.Estimated
		}
		if doc.OriginDocType == "" {
			doc.OriginDocType = "" // 主表单据没有来源单，保留列原值（由红冲等后续动作写入）
		}

		// 单号唯一性：软删表在库层没有唯一索引，所以在这里拦；排除自身 id，
		// 已软删的单由 GORM 的 deleted_at 条件自动排除在计数之外。
		if doc.Code == "" {
			if created {
				code, err := s.seq.NextInTx(tx, ctx, tenantID, docTypeOrder, docDate)
				if err != nil {
					return err
				}
				doc.Code = code
			} else {
				return badCalc("单号不能为空")
			}
		}
		var dup int64
		if err := tx.WithContext(ctx).Model(&Purchase{}).
			Where("code = ? AND id <> ?", doc.Code, int64(doc.ID)).Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return conflict("单号已存在：" + doc.Code)
		}

		if created {
			if err := tx.WithContext(ctx).Create(&doc).Error; err != nil {
				return err
			}
		} else if err := tx.WithContext(ctx).Save(&doc).Error; err != nil {
			return err
		}
		docID = doc.ID

		return s.syncItems(ctx, tx, &doc, prepared)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, docID)
}

// syncItems 按行差异同步明细：新增 / 更新 / 删除各走各的，不做「先全删再全插」。
//
// 为什么不整表重建：删了重建会让明细主键每次都变，退货行上的 origin_line_id
// 指的就是这个主键，一次编辑就把历史退货的出处抹掉了；
// 而且 received_milli / returned_milli 是下游（入库、退货）累加出来的，重建会清零。
//
// 行号为什么要平移一次：库上有唯一索引 (doc_id, line_no)，而最终行号由提交顺序决定，
// 「原第 3 行改成第 2 行、原第 2 行改成第 1 行」这种交叉赋值一定会撞。
// 所以先把保留下来的行整体加一个大于任何合法行号的偏移，落到最终行号够不着的区间，
// 再按提交顺序落回 1..n。maxItems 就是那个上界，两条上限一起才成立。
// MySQL 没有 DEFERRABLE 唯一约束，PostgreSQL 的 DEFERRABLE 又要建在迁移里（迁移不许动），
// 所以用这个两边通用、多一条 UPDATE 的写法。
func (s *Service) syncItems(ctx context.Context, tx *gorm.DB, doc *Purchase, prepared []preparedLine) error {
	var existing []PurchaseItem
	err := tx.WithContext(ctx).Where("doc_id = ?", int64(doc.ID)).Order("line_no ASC").Find(&existing).Error
	if err != nil {
		return err
	}
	byID := make(map[int64]*PurchaseItem, len(existing))
	for i := range existing {
		byID[int64(existing[i].ID)] = &existing[i]
	}

	// 第一遍只校验不落笔：外来行、以及「改小到容不下已收货/已退货」这类错误必须在删行之前挡掉，
	// 否则失败回滚前已经删了半套行。
	keep := make(map[int64]bool, len(prepared))
	for _, p := range prepared {
		if p.f.ID == 0 {
			continue
		}
		cur, ok := byID[int64(p.f.ID)]
		if !ok {
			return badCalc("明细行不存在或不属于该单据")
		}
		// 已经发出去/退回去的数量不能因为改单被抹掉：新数量必须还容得下它们。
		if p.f.QtyMilli < cur.ReceivedMilli {
			return conflict(fmt.Sprintf("第 %d 行已收货 %d，新数量不能小于已收货数量", cur.LineNo, cur.ReceivedMilli))
		}
		if p.f.QtyMilli < cur.ReturnedMilli {
			return conflict(fmt.Sprintf("第 %d 行已退货 %d，新数量不能小于已退货数量", cur.LineNo, cur.ReturnedMilli))
		}
		keep[int64(cur.ID)] = true
	}

	// 请求里没带的行是真被删掉了。明细不软删，这里物理删除；
	// 但已经被入库或退货引用的行不许删——删了下游的数量就悬在空中没有出处。
	var drop []int64
	for _, it := range existing {
		if keep[int64(it.ID)] {
			continue
		}
		if it.ReceivedMilli != 0 || it.ReturnedMilli != 0 {
			return conflict(fmt.Sprintf("第 %d 行已发生入库或退货，不能删除；请改数量或走红冲", it.LineNo))
		}
		drop = append(drop, int64(it.ID))
	}
	if len(drop) > 0 {
		res := tx.WithContext(ctx).Where("doc_id = ? AND id IN ?", int64(doc.ID), drop).Delete(&PurchaseItem{})
		if res.Error != nil {
			return res.Error
		}
	}
	if len(keep) == 0 {
		for i, p := range prepared {
			if err := s.insertItem(ctx, tx, doc, p, i+1); err != nil {
				return err
			}
		}
		return nil
	}

	kept := make([]int64, 0, len(keep))
	for id := range keep {
		kept = append(kept, id)
	}
	res := tx.WithContext(ctx).Table(tableDocItem).
		Where("doc_id = ? AND id IN ?", int64(doc.ID), kept).
		UpdateColumn("line_no", gorm.Expr("line_no + ?", lineNoOffset))
	if res.Error != nil {
		return res.Error
	}

	for i, p := range prepared {
		if p.f.ID == 0 {
			if err := s.insertItem(ctx, tx, doc, p, i+1); err != nil {
				return err
			}
			continue
		}
		cur := byID[int64(p.f.ID)]
		cur.LineNo = i + 1
		cur.GoodsID = p.f.GoodsID
		cur.SkuID = p.f.SkuID
		cur.BatchID = p.f.BatchID
		cur.UOM = strings.TrimSpace(p.f.UOM)
		cur.QtyMilli = p.f.QtyMilli
		cur.UOM2 = strings.TrimSpace(p.f.UOM2)
		cur.Qty2Milli = p.f.Qty2Milli
		cur.UnitPriceMicro = p.f.UnitPriceMicro
		cur.AmountCent = p.amount.AmountCent
		cur.DiscountCent = p.f.DiscountCent
		cur.TaxRateMicro = p.f.TaxRateMicro
		cur.TaxCent = p.amount.TaxCent
		cur.CostMicro = p.f.CostMicro
		cur.Remark = strings.TrimSpace(p.f.Remark)
		if err := tx.WithContext(ctx).Save(cur).Error; err != nil {
			return err
		}
	}
	return nil
}

// insertItem 落一行新明细。逐行 Create 而不是整批：
// 每行都要走 TenantModel 的 BeforeCreate 填租户与雪花主键，且失败时报得出是哪一行。
func (s *Service) insertItem(ctx context.Context, tx *gorm.DB, doc *Purchase, p preparedLine, lineNo int) error {
	f := p.f
	it := PurchaseItem{
		DocID: doc.ID, LineNo: lineNo, GoodsID: f.GoodsID, SkuID: f.SkuID, BatchID: f.BatchID,
		UOM: strings.TrimSpace(f.UOM), QtyMilli: f.QtyMilli,
		UOM2: strings.TrimSpace(f.UOM2), Qty2Milli: f.Qty2Milli,
		UnitPriceMicro: f.UnitPriceMicro, AmountCent: p.amount.AmountCent,
		DiscountCent: f.DiscountCent, TaxRateMicro: f.TaxRateMicro, TaxCent: p.amount.TaxCent,
		CostMicro: f.CostMicro, Remark: strings.TrimSpace(f.Remark),
	}
	it.TenantID = doc.TenantID
	return tx.WithContext(ctx).Create(&it).Error
}

// Delete 软删除单据（不存在的 ID 忽略）。
//
// 只有草稿/已驳回可删：已审核的单删掉之后，库存流水与往来账还留着引用，账就断了，
// 那种场景要走红冲（reverse）留下冲销痕迹。
// 明细不跟着物理删：主单可以恢复，行也必须在恢复后还在。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID) error {
	uniq := dedupeIDs(ids)
	if len(uniq) == 0 {
		return nil
	}
	var docs []Purchase
	if err := s.db.WithContext(ctx).Where("id IN ?", uniq).Find(&docs).Error; err != nil {
		return err
	}
	for _, d := range docs {
		if !editableStatus[d.Status] {
			return conflict("单据 " + d.Code + " 状态为 " + d.Status + "，不能删除；请先反审核或走红冲")
		}
	}
	if len(docs) == 0 {
		return nil
	}
	give := make([]int64, 0, len(docs))
	for _, d := range docs {
		give = append(give, int64(d.ID))
	}
	return s.db.WithContext(ctx).Where("id IN ?", give).Delete(&Purchase{}).Error
}

// Action 按 docflow 的转移矩阵推进一步状态。
//
// 这里不重复实现任何校验：非法转移（409）与「已结账期间」（403）都由 docflow.Apply
// 调 guard 完成，把规则抄一遍就会出现「第二份状态机」。
func (s *Service) Action(ctx context.Context, id idgen.ID, action docflow.Action) (*View, error) {
	m, err := s.doc(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := docflow.Apply(ctx, s.db, s.guard, &Purchase{}, int64(id), m.Status, action,
		docflow.Options{TenantID: int64(m.TenantID), DocDate: m.DocDate}); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// ReturnListQuery 是退货单列表的筛选条件。
type ReturnListQuery struct {
	Keyword  string
	Status   string
	Partner  idgen.ID
	From, To *time.Time
	Page     int
	PageSize int
}

// ListReturns 列出采购退货单：按数据范围裁剪，可按单号/状态/供应商/日期过滤。
func (s *Service) ListReturns(ctx context.Context, q ReturnListQuery, sc *datascope.Scope) ([]ReturnView, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 20
	}
	tx := s.db.WithContext(ctx).Model(&PurchaseReturn{})
	tx = scopedDocs(tx, sc, "owner_id", "dept_id")
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		tx = tx.Where("code LIKE ?", "%"+kw+"%")
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		tx = tx.Where("status = ?", st)
	}
	if q.Partner != 0 {
		tx = tx.Where("supplier_id = ?", int64(q.Partner))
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
	var rows []PurchaseReturn
	if err := tx.Order("doc_date DESC, id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]ReturnView, len(rows))
	for i := range rows {
		out[i] = toReturnView(&rows[i])
	}
	if err := s.enrichReturns(ctx, out, rows); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// enrichReturns 批量补供应商名、仓库名与原单号。
func (s *Service) enrichReturns(ctx context.Context, views []ReturnView, rows []PurchaseReturn) error {
	supIDs := make([]int64, 0, len(rows))
	whIDs := make([]int64, 0, len(rows))
	originIDs := make([]int64, 0, len(rows))
	for i := range rows {
		if rows[i].SupplierID != 0 {
			supIDs = append(supIDs, int64(rows[i].SupplierID))
		}
		if rows[i].WarehouseID != 0 {
			whIDs = append(whIDs, int64(rows[i].WarehouseID))
		}
		if rows[i].OriginDocID != 0 {
			originIDs = append(originIDs, int64(rows[i].OriginDocID))
		}
	}
	names := func(table string, ids []int64) (map[int64]string, error) {
		out := map[int64]string{}
		if len(ids) == 0 {
			return out, nil
		}
		var rs []struct {
			ID   int64
			Name string
		}
		if err := s.db.WithContext(ctx).Table(table).Select("id, name").Where("id IN ?", ids).Scan(&rs).Error; err != nil {
			return nil, err
		}
		for _, r := range rs {
			out[r.ID] = r.Name
		}
		return out, nil
	}
	sup, err := names("biz_partner", supIDs)
	if err != nil {
		return err
	}
	wh, err := names("biz_warehouse", whIDs)
	if err != nil {
		return err
	}
	origin := map[int64]string{}
	if len(originIDs) > 0 {
		var rs []struct {
			ID   int64
			Code string
		}
		if err := s.db.WithContext(ctx).Table("biz_purchase").Select("id, code").Where("id IN ?", originIDs).Scan(&rs).Error; err != nil {
			return err
		}
		for _, r := range rs {
			origin[r.ID] = r.Code
		}
	}
	for i := range views {
		views[i].SupplierName = sup[int64(rows[i].SupplierID)]
		views[i].WarehouseName = wh[int64(rows[i].WarehouseID)]
		views[i].OriginDocCode = origin[int64(rows[i].OriginDocID)]
	}
	return nil
}

// ReturnAction 推进退货单自己的状态（提交/审核/驳回/反审核/作废/红冲）。
//
// 与销售侧同一个缺口：退货单建出来是 draft，而库存的「已生效」名单不认 draft，
// 「采购退货 → 退货出库」这条路由此走不通（internal/chain 全链路测试暴露）。
// 状态推进只走 docflow.Apply；可见范围用 scopedDocs 裁剪（两张表同构）。
func (s *Service) ReturnAction(ctx context.Context, sc *datascope.Scope, id idgen.ID, action docflow.Action) (*ReturnView, error) {
	var m PurchaseReturn
	tx := scopedDocs(s.db.WithContext(ctx).Model(&PurchaseReturn{}), sc, "owner_id", "dept_id")
	if err := tx.Where("id = ?", int64(id)).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if _, err := docflow.Apply(ctx, s.db, s.guard, &PurchaseReturn{}, int64(id), m.Status, action,
		docflow.Options{TenantID: int64(m.TenantID), DocDate: m.DocDate}); err != nil {
		return nil, err
	}
	var after PurchaseReturn
	if err := s.db.WithContext(ctx).First(&after, "id = ?", int64(id)).Error; err != nil {
		return nil, err
	}
	v := toReturnView(&after)
	return &v, nil
}

// CreateReturn 从原单按「剩余可退数量」生成一张采购退货单，并把数量累加回原单行。
//
// 四件事在同一个事务里：取退货单号、插退货主表与明细、按行 CAS 累加原单 returned_milli、
// 以及任何一步失败全部回滚（号也一起回滚，不留空洞）。
// 超退拦两道：先做一次可读的预检给出准确报错，真正的兜底是累加那条 UPDATE 的条件
// （qty_milli - returned_milli >= 本次数量）——两个业务员同时退同一行时，
// 后到的那个 RowsAffected=0，事务回滚，不会把数量退成负的。
func (s *Service) CreateReturn(ctx context.Context, id idgen.ID, f ReturnForm, actor Actor) (*ReturnView, error) {
	if len(f.Lines) == 0 {
		return nil, badCalc("退货至少要指定一行")
	}
	docDate, err := parseDocDate(f.DocDate)
	if err != nil {
		return nil, err
	}
	tenantID := int64(actor.TenantID)
	if tid, ok := tenant.From(ctx); ok && tenantID == 0 {
		tenantID = int64(tid)
	}
	if tenantID == 0 {
		return nil, badCalc("缺少租户上下文，无法建退货单")
	}

	origin, err := s.doc(ctx, id)
	if err != nil {
		return nil, err
	}
	if !returnableStatus[origin.Status] {
		return nil, conflict("只有已审核/已完成的采购单可以退货，当前状态是 " + origin.Status)
	}
	// 两张单的日期都要问一遍：退货单落在已结账期间不能建，
	// 而原单所属期间已结账时累加 returned_milli 同样是在改当期数据。
	if err := s.guard.EnsureOpen(ctx, tenantID, docDate); err != nil {
		return nil, err
	}
	if err := s.guard.EnsureOpen(ctx, tenantID, origin.DocDate); err != nil {
		return nil, err
	}

	want := make(map[int64]int64, len(f.Lines))
	for _, l := range f.Lines {
		if l.LineID == 0 {
			return nil, badCalc("退货行缺少原单明细 id")
		}
		if l.QtyMilli <= 0 {
			return nil, badCalc("退货数量必须大于 0")
		}
		if _, dup := want[int64(l.LineID)]; dup {
			return nil, badCalc("同一原单行重复提交")
		}
		want[int64(l.LineID)] = l.QtyMilli
	}

	ids := make([]int64, 0, len(want))
	for k := range want {
		ids = append(ids, k)
	}
	var lines []PurchaseItem
	err = s.db.WithContext(ctx).Where("doc_id = ? AND id IN ?", int64(id), ids).
		Order("line_no ASC").Find(&lines).Error
	if err != nil {
		return nil, err
	}
	if len(lines) != len(want) {
		return nil, badCalc("有退货行不属于这张采购单")
	}
	for i := range lines {
		l := &lines[i]
		qty := want[int64(l.ID)]
		if remain := l.QtyMilli - l.ReturnedMilli; qty > remain {
			return nil, badCalc(fmt.Sprintf("第 %d 行可退 %d，本次申请 %d，超退被拒绝", l.LineNo, remain, qty))
		}
	}

	var out *ReturnView
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		code, err := s.seq.NextInTx(tx, ctx, tenantID, docTypeReturn, docDate)
		if err != nil {
			return err
		}
		head := PurchaseReturn{
			Code: code, DocDate: docDate, Status: docflow.StatusDraft,
			OwnerID: origin.OwnerID, DeptID: origin.DeptID, Period: bizperiod.Key(docDate),
			OriginDocType: originDocType, OriginDocID: origin.ID,
			SupplierID:  firstNonZero(f.SupplierID, origin.SupplierID),
			WarehouseID: firstNonZero(f.WarehouseID, origin.WarehouseID),
			Reason:      strings.TrimSpace(f.Reason), ReasonCode: strings.TrimSpace(f.ReasonCode), Remark: strings.TrimSpace(f.Remark),
		}
		if actor.UserID != 0 {
			head.OwnerID = actor.UserID
			deptID, err := s.deptOf(ctx, tx, tenantID, actor.UserID)
			if err != nil {
				return err
			}
			head.DeptID = idgen.ID(deptID)
		}
		head.TenantID = idgen.ID(tenantID)

		var qty, amount int64
		items := make([]PurchaseReturnItem, 0, len(lines))
		for i := range lines {
			l := &lines[i]
			returnQty := want[int64(l.ID)]
			a, err := calcLine(returnQty, l.UnitPriceMicro, 0, l.TaxRateMicro)
			if err != nil {
				return err
			}
			qty += returnQty
			amount += a.TotalCent
			items = append(items, PurchaseReturnItem{
				DocID: head.ID, LineNo: i + 1, GoodsID: l.GoodsID, SkuID: l.SkuID, BatchID: l.BatchID,
				UOM: l.UOM, QtyMilli: returnQty, UOM2: l.UOM2,
				UnitPriceMicro: l.UnitPriceMicro, AmountCent: a.AmountCent, TaxRateMicro: l.TaxRateMicro,
				TaxCent: a.TaxCent, CostMicro: l.CostMicro, OriginLineID: l.ID,
			})
			// 原行数量累加：条件更新即 CAS，退超了就是 0 行命中。
			// 走 Table() 是为了带上显式租户（这条语句没有 Schema，自动租户过滤不生效）。
			res := tx.WithContext(ctx).Table(tableDocItem).
				Where("id = ? AND tenant_id = ? AND qty_milli - returned_milli >= ?", int64(l.ID), tenantID, returnQty).
				Updates(map[string]any{"returned_milli": gorm.Expr("returned_milli + ?", returnQty), "updated_at": time.Now().UTC()})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return conflict(fmt.Sprintf("第 %d 行剩余可退数量刚被改动，请刷新后重试", l.LineNo))
			}
		}
		head.TotalQtyMilli = qty
		head.TotalAmountCent = amount
		if err := tx.WithContext(ctx).Create(&head).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].DocID = head.ID
			items[i].TenantID = head.TenantID
			if err := tx.WithContext(ctx).Create(&items[i]).Error; err != nil {
				return err
			}
		}
		rv := toReturnView(&head)
		for i := range items {
			rv.Items = append(rv.Items, toReturnItemView(&items[i]))
		}
		out = &rv
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 名称在事务之外回读一次补齐：事务里只有 id，商品/仓库名要靠批量反查，
	// 把它塞进事务只会让锁持有时间变长。回读失败就返回不带名称的结果（数据已经落库）。
	if v, err := s.returnView(ctx, out.ID); err == nil {
		return v, nil
	}
	return out, nil
}

// returnView 回读一张退货单（带主数据名称）。
func (s *Service) returnView(ctx context.Context, id idgen.ID) (*ReturnView, error) {
	var m PurchaseReturn
	if err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error; err != nil {
		return nil, err
	}
	var items []PurchaseReturnItem
	if err := s.db.WithContext(ctx).Where("doc_id = ?", int64(id)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	rv := toReturnView(&m)
	for i := range items {
		rv.Items = append(rv.Items, toReturnItemView(&items[i]))
	}
	// 借 View 的批量反查把名称带出来：退货单没有独立的 fill 路径，字段口径与主单一致。
	probe := &View{WarehouseID: m.WarehouseID, SupplierID: m.SupplierID}
	for i := range items {
		probe.Items = append(probe.Items, ItemView{GoodsID: items[i].GoodsID})
	}
	if err := s.fill(ctx, probe); err != nil {
		return nil, err
	}
	rv.WarehouseName = probe.WarehouseName
	for i := range rv.Items {
		rv.Items[i].GoodsCode = probe.Items[i].GoodsCode
		rv.Items[i].GoodsName = probe.Items[i].GoodsName
	}
	return &rv, nil
}

func firstNonZero(a, b idgen.ID) idgen.ID {
	if a != 0 {
		return a
	}
	return b
}
