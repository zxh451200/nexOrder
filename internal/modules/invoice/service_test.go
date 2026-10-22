package invoice

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 纯函数测试：金额分摊与方向映射不依赖数据库，先证清楚「Σ分摊 == 差额」。

func TestAllocateByWeight(t *testing.T) {
	cases := []struct {
		name    string
		total   int64
		weights []int64
		want    []int64
	}{
		{"三等分残差落最后一行", 100, []int64{1, 1, 1}, []int64{33, 33, 34}},
		{"负数同样保合计", -100, []int64{1, 1, 1}, []int64{-33, -33, -34}},
		{"权重全零落最后一行", 10, []int64{0, 0, 0}, []int64{0, 0, 10}},
		{"部分零权重不参与", 10, []int64{0, 3, 7}, []int64{0, 3, 7}},
		{"单行全吃", 777, []int64{5}, []int64{777}},
		{"空明细不丢差额", 0, nil, []int64{}},
		{"按金额占比", 100, []int64{6000, 4000}, []int64{60, 40}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := allocateByWeight(c.total, c.weights)
			if len(got) != len(c.want) {
				t.Fatalf("长度 %d，期望 %d", len(got), len(c.want))
			}
			var sum int64
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("第 %d 行 %d，期望 %d（全部 %v）", i, got[i], c.want[i], got)
				}
				sum += got[i]
			}
			if sum != c.total {
				t.Fatalf("分摊合计 %d 不等于差额 %d", sum, c.total)
			}
		})
	}
}

func TestDirectionDocType(t *testing.T) {
	if dt, err := directionDocType(DirectionInput); err != nil || dt != docTypePurchaseIn {
		t.Fatalf("进项应勾采购入库，实际 %s / %v", dt, err)
	}
	if dt, err := directionDocType(DirectionOutput); err != nil || dt != docTypeSalesOut {
		t.Fatalf("销项应勾销售出库，实际 %s / %v", dt, err)
	}
	if _, err := directionDocType("other"); err == nil {
		t.Fatal("未知方向必须拒绝")
	}
}

func TestValidateForm(t *testing.T) {
	date := "2026-10-20"
	base := Form{Direction: DirectionInput, InvoiceNo: "FP-1", PartnerID: 9, DocDate: &date, AmountCent: 100, TaxCent: 13}
	if _, err := validateForm(base); err != nil {
		t.Fatalf("合法表单被拒: %v", err)
	}
	cases := []struct {
		name string
		mod  func(*Form)
	}{
		{"方向非法", func(f *Form) { f.Direction = "in" }},
		{"往来单位为空", func(f *Form) { f.PartnerID = 0 }},
		{"金额为零", func(f *Form) { f.AmountCent = 0 }},
		{"金额为负", func(f *Form) { f.AmountCent = -1 }},
		{"税额为负", func(f *Form) { f.TaxCent = -1 }},
		{"日期为空", func(f *Form) { f.DocDate = nil }},
		{"日期格式错", func(f *Form) { s := "2026/10/20"; f.DocDate = &s }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := base
			c.mod(&f)
			if _, err := validateForm(f); err == nil {
				t.Fatal("非法表单必须拒绝")
			}
		})
	}
}

// ---- 真库测试：dbtest.Open 没有 DSN 会自动 skip，skip 不等于通过 ----

type fixture struct {
	svc      *Service
	db       *gorm.DB
	ctx      context.Context
	ac       Actor
	sc       *datascope.Scope
	owner    idgen.ID
	outsider idgen.ID
	partner  idgen.ID
	other    idgen.ID
	docSeq   int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS sys_user (
		id BIGINT PRIMARY KEY,
		tenant_id BIGINT NOT NULL DEFAULT 0,
		dept_id BIGINT NOT NULL DEFAULT 0,
		nickname VARCHAR(64) NOT NULL DEFAULT '',
		username VARCHAR(64) NOT NULL DEFAULT '',
		deleted_at TIMESTAMP NULL)`).Error; err != nil {
		t.Fatalf("建 sys_user 脚手架失败: %v", err)
	}
	next := func() idgen.ID {
		id, err := idgen.Next()
		if err != nil {
			t.Fatalf("取主键失败: %v", err)
		}
		return id
	}
	f := &fixture{
		svc: NewService(db), db: db, ctx: ctx,
		owner: next(), outsider: next(), partner: next(), other: next(),
	}
	for _, u := range []struct {
		id   idgen.ID
		dept int64
		name string
	}{
		{f.owner, 100, "发票会计"},
		{f.outsider, 200, "别的部门"},
	} {
		if err := db.Exec("INSERT INTO sys_user (id, tenant_id, dept_id, nickname, username) VALUES (?,?,?,?,?)",
			int64(u.id), dbtest.TenantID, u.dept, u.name, u.name).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	for _, p := range []struct {
		id   idgen.ID
		code string
		name string
	}{
		{f.partner, "P-INV", "发票供应商"},
		{f.other, "P-OTH", "别家供应商"},
	} {
		if err := db.Exec(`INSERT INTO biz_partner (id, tenant_id, code, name, roles, contact, phone, tax_no, credit_code, term_days, status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			int64(p.id), dbtest.TenantID, p.code, p.name, "both", "", "", "", "", 30, "1", now, now).Error; err != nil {
			t.Fatalf("夹具写入失败: %v", err)
		}
	}
	f.ac = Actor{UserID: f.owner, TenantID: dbtest.TenantID}
	f.sc = &datascope.Scope{All: true, UserID: f.owner}
	return f
}

// mkDoc 直插一张库存单据 + 两行明细（另一条泳道的 stock 模块不 import，只依赖表结构）。
func (f *fixture) mkDoc(t *testing.T, docType string, partner idgen.ID, total int64, status string, estimated bool) idgen.ID {
	t.Helper()
	f.docSeq++
	docID, err := idgen.Next()
	if err != nil {
		t.Fatal(err)
	}
	code := "DOC-" + docType + "-" + string(rune('A'+f.docSeq))
	day := "2026-10-10"
	if err := f.db.Exec(`INSERT INTO biz_stock_doc
		(id, tenant_id, code, doc_date, status, owner_id, dept_id, period, total_qty_milli, total_amount_cent,
		 doc_type, warehouse_id, partner_id, estimated, invoiced_cent, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(docID), dbtest.TenantID, code, day, status, int64(f.owner), 100, "2026-10",
		2000, total, docType, 501, int64(partner), estimated, 0, time.Now().UTC(), time.Now().UTC()).Error; err != nil {
		t.Fatalf("插入库存单据失败: %v", err)
	}
	first := total / 2
	second := total - first
	for i, amount := range []int64{first, second} {
		itemID, e := idgen.Next()
		if e != nil {
			t.Fatal(e)
		}
		if err := f.db.Exec(`INSERT INTO biz_stock_doc_item
			(id, tenant_id, doc_id, line_no, goods_id, batch_id, uom, qty_milli, amount_cent, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			int64(itemID), dbtest.TenantID, int64(docID), i+1, 900+i, 0, "件", 1000,
			amount, time.Now().UTC(), time.Now().UTC()).Error; err != nil {
			t.Fatalf("插入库存明细失败: %v", err)
		}
	}
	return docID
}

func (f *fixture) docState(t *testing.T, id idgen.ID) (invoiced int64, estimated bool, status string) {
	t.Helper()
	var row struct {
		InvoicedCent int64
		Estimated    bool
		Status       string
	}
	if err := f.db.Table("biz_stock_doc").Select("invoiced_cent, estimated, status").
		Where("tenant_id = ? AND id = ?", dbtest.TenantID, int64(id)).Scan(&row).Error; err != nil {
		t.Fatalf("读库存单据状态失败: %v", err)
	}
	return row.InvoicedCent, row.Estimated, row.Status
}

func (f *fixture) mkInvoice(t *testing.T, direction string, partner idgen.ID, amount int64, date string) *View {
	t.Helper()
	v, err := f.svc.Save(f.ctx, 0, Form{
		Direction: direction, InvoiceNo: "NO-" + date, PartnerID: partner, DocDate: &date,
		AmountCent: amount, TaxCent: amount / 10, Remark: "测试发票",
	}, f.ac, f.sc)
	if err != nil {
		t.Fatalf("建发票失败: %v", err)
	}
	return v
}

func (f *fixture) link(t *testing.T, invoiceID, docID idgen.ID, amount int64) *View {
	t.Helper()
	v, err := f.svc.AddLink(f.ctx, invoiceID, LinkForm{DocID: docID, AmountCent: amount}, f.sc)
	if err != nil {
		t.Fatalf("勾稽失败: %v", err)
	}
	return v
}

func (f *fixture) act(t *testing.T, id idgen.ID, action docflow.Action) *View {
	t.Helper()
	v, err := f.svc.Act(f.ctx, id, action, f.sc)
	if err != nil {
		t.Fatalf("%s 失败: %v", action, err)
	}
	return v
}

func errStatus(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望 %d，实际放行", want)
	}
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("期望 response.Error(%d)，实际 %T: %v", want, err, err)
	}
	if re.Status != want {
		t.Fatalf("期望状态 %d，实际 %d: %v", want, re.Status, err)
	}
}

func TestInvoiceLifecycle(t *testing.T) {
	f := newFixture(t)
	date := "2026-10-21"
	docID := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, false)
	inv := f.mkInvoice(t, DirectionInput, f.partner, 12000, date)
	if inv.Status != docflow.StatusDraft || inv.Code == "" || inv.Code[:2] != "IV" {
		t.Fatalf("新建应为 IV 开头的草稿: %+v", inv)
	}
	if inv.Period != "2026-10" || inv.PartnerName != "发票供应商" || inv.OwnerName != "发票会计" {
		t.Fatalf("期间/名称回带不对: %+v", inv)
	}

	v := f.link(t, inv.ID, docID, 6000)
	if v.LinkedCent != 6000 || v.LinkCount != 1 || len(v.Links) != 1 {
		t.Fatalf("勾稽合计/笔数不对: %+v", v)
	}
	if v.Links[0].DocCode == "" || v.Links[0].TotalAmountCent != 10000 || v.Links[0].RemainingCent != 10000 {
		t.Fatalf("勾稽行回带单据信息不对: %+v", v.Links[0])
	}

	low := Form{Direction: DirectionInput, InvoiceNo: "NO-LOW", PartnerID: f.partner, DocDate: &date, AmountCent: 5000}
	if _, err := f.svc.Save(f.ctx, inv.ID, low, f.ac, f.sc); err == nil {
		t.Fatal("发票金额低于已勾稽合计必须拒绝")
	}
	ok := Form{Direction: DirectionInput, InvoiceNo: "NO-OK", PartnerID: f.partner, DocDate: &date, AmountCent: 12000}
	if _, err := f.svc.Save(f.ctx, inv.ID, ok, f.ac, f.sc); err != nil {
		t.Fatalf("调整发票金额失败: %v", err)
	}

	f.act(t, inv.ID, docflow.ActionSubmit)
	if _, err := f.svc.Save(f.ctx, inv.ID, ok, f.ac, f.sc); err == nil {
		t.Fatal("已提交发票必须不能修改")
	}
	approved := f.act(t, inv.ID, docflow.ActionApprove)
	if approved.Status != docflow.StatusApproved {
		t.Fatalf("审核后状态 %s", approved.Status)
	}
	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 6000 || estimated {
		t.Fatalf("审核后单据 invoiced_cent=%d estimated=%v，期望 6000/false", invoiced, estimated)
	}
	if _, err := f.svc.Act(f.ctx, inv.ID, docflow.ActionApprove, f.sc); err == nil {
		t.Fatal("重复审核必须拒绝")
	}
	if err := f.svc.Delete(f.ctx, []idgen.ID{inv.ID}, f.sc); err == nil {
		t.Fatal("已审核发票不能删除")
	}

	draft := f.act(t, inv.ID, docflow.ActionUnapprove)
	if draft.Status != docflow.StatusDraft {
		t.Fatalf("反审核后状态 %s", draft.Status)
	}
	if invoiced, _, _ := f.docState(t, docID); invoiced != 0 {
		t.Fatalf("反审核后 invoiced_cent=%d，期望 0", invoiced)
	}
	// 反审核后勾稽行还在，可删可改；删掉再加一次验证可编辑态。
	if len(draft.Links) != 1 {
		t.Fatalf("反审核后应保留 1 条勾稽，实际 %+v", draft.Links)
	}
	if _, err := f.svc.RemoveLink(f.ctx, inv.ID, draft.Links[0].ID, f.sc); err != nil {
		t.Fatalf("反审核后删除勾稽失败: %v", err)
	}
	v = f.link(t, inv.ID, docID, 6000)
	if v.LinkedCent != 6000 {
		t.Fatalf("反审核后重新勾稽失败: %+v", v)
	}
	f.act(t, inv.ID, docflow.ActionSubmit)
	f.act(t, inv.ID, docflow.ActionApprove)
	rev := f.act(t, inv.ID, docflow.ActionReverse)
	if rev.Status != docflow.StatusReversed || len(rev.Actions) != 0 {
		t.Fatalf("红冲后状态/动作不对: %+v", rev)
	}
	if invoiced, _, _ := f.docState(t, docID); invoiced != 0 {
		t.Fatalf("红冲后 invoiced_cent=%d，期望 0", invoiced)
	}
	if _, err := f.svc.Act(f.ctx, inv.ID, docflow.ActionReverse, f.sc); err == nil {
		t.Fatal("红冲只能成功一次")
	}
}

func TestInvoiceLinkRules(t *testing.T) {
	f := newFixture(t)
	date := "2026-10-22"
	draftDoc := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusDraft, false)
	approvedDoc := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, false)
	otherPartnerDoc := f.mkDoc(t, docTypePurchaseIn, f.other, 10000, docflow.StatusApproved, false)
	salesDoc := f.mkDoc(t, docTypeSalesOut, f.partner, 10000, docflow.StatusApproved, false)

	inv := f.mkInvoice(t, DirectionInput, f.partner, 4000, date)
	_, err := f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: draftDoc, AmountCent: 100}, f.sc)
	errStatus(t, err, 409)
	_, err = f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: approvedDoc, AmountCent: 5000}, f.sc)
	errStatus(t, err, 400)
	_, err = f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: otherPartnerDoc, AmountCent: 100}, f.sc)
	errStatus(t, err, 409)
	_, err = f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: salesDoc, AmountCent: 100}, f.sc)
	errStatus(t, err, 400)
	_, err = f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: approvedDoc, AmountCent: 0}, f.sc)
	errStatus(t, err, 400)

	v := f.link(t, inv.ID, approvedDoc, 4000)
	if v.LinkedCent != 4000 {
		t.Fatalf("首次勾稽失败: %+v", v)
	}
	_, err = f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: approvedDoc, AmountCent: 1}, f.sc)
	errStatus(t, err, 409) // 同一发票重复勾同一张单

	// 发票金额 4000 已全部勾完，再加任何金额都超发票。
	doc2 := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, false)
	_, err = f.svc.AddLink(f.ctx, inv.ID, LinkForm{DocID: doc2, AmountCent: 1}, f.sc)
	errStatus(t, err, 400)

	f.act(t, inv.ID, docflow.ActionSubmit)
	f.act(t, inv.ID, docflow.ActionApprove)

	// 第二张发票只能勾剩余 6000；超过单据余额由审核时的条件更新兜底。
	inv2 := f.mkInvoice(t, DirectionInput, f.partner, 10000, date)
	_, err = f.svc.AddLink(f.ctx, inv2.ID, LinkForm{DocID: approvedDoc, AmountCent: 7000}, f.sc)
	errStatus(t, err, 409)
	f.link(t, inv2.ID, approvedDoc, 6000)
	f.act(t, inv2.ID, docflow.ActionSubmit)
	f.act(t, inv2.ID, docflow.ActionApprove)
	if invoiced, _, _ := f.docState(t, approvedDoc); invoiced != 10000 {
		t.Fatalf("两张发票累计应 10000，实际 %d", invoiced)
	}

	inv3 := f.mkInvoice(t, DirectionInput, f.partner, 100, date)
	_, err = f.svc.AddLink(f.ctx, inv3.ID, LinkForm{DocID: approvedDoc, AmountCent: 1}, f.sc)
	errStatus(t, err, 409) // 单据已无未开票余额
}

func TestInvoiceEstimatedSettlement(t *testing.T) {
	f := newFixture(t)
	date := "2026-10-23"
	docID := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, true)
	inv := f.mkInvoice(t, DirectionInput, f.partner, 10000, date)
	f.link(t, inv.ID, docID, 10000)
	f.act(t, inv.ID, docflow.ActionSubmit)
	v := f.act(t, inv.ID, docflow.ActionApprove)

	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 10000 || estimated {
		t.Fatalf("结清后单据 invoiced=%d estimated=%v，期望 10000/false", invoiced, estimated)
	}
	lv := v.Links[0]
	if !lv.WasEstimated || lv.AdjustCent != 0 || len(v.Adjustments) != 0 {
		t.Fatalf("暂估结清应记 was_estimated、差额为 0 不写调整行: %+v / %+v", lv, v.Adjustments)
	}

	// 反审核把 estimated 置回，已开票金额退回。
	v = f.act(t, inv.ID, docflow.ActionUnapprove)
	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 0 || !estimated {
		t.Fatalf("反审核后单据 invoiced=%d estimated=%v，期望 0/true", invoiced, estimated)
	}
	if v.Links[0].WasEstimated || v.Links[0].AdjustCent != 0 {
		t.Fatalf("反审核后勾稽行应清空标记: %+v", v.Links[0])
	}

	// 再审核一次，红冲同样要恢复暂估。
	f.act(t, inv.ID, docflow.ActionSubmit)
	f.act(t, inv.ID, docflow.ActionApprove)
	f.act(t, inv.ID, docflow.ActionReverse)
	if invoiced, estimated, _ := f.docState(t, docID); invoiced != 0 || !estimated {
		t.Fatalf("红冲后单据 invoiced=%d estimated=%v，期望 0/true", invoiced, estimated)
	}
}

func TestInvoiceAvailableDocs(t *testing.T) {
	f := newFixture(t)
	date := "2026-10-24"
	inOK := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, true)
	f.mkDoc(t, docTypePurchaseIn, f.partner, 5000, docflow.StatusDraft, false)
	f.mkDoc(t, docTypePurchaseIn, f.other, 7000, docflow.StatusApproved, false)
	f.mkDoc(t, docTypeSalesOut, f.partner, 9000, docflow.StatusApproved, false)

	list, total, err := f.svc.AvailableDocs(f.ctx, DirectionInput, f.partner, "", 1, 10)
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("进项候选应只有 1 张: total=%d err=%v list=%+v", total, err, list)
	}
	if list[0].ID != inOK || list[0].RemainingCent != 10000 || !list[0].Estimated || list[0].DocType != docTypePurchaseIn {
		t.Fatalf("候选字段不对: %+v", list[0])
	}

	if _, total, err = f.svc.AvailableDocs(f.ctx, DirectionInput, 0, "", 1, 10); err != nil || total != 2 {
		t.Fatalf("不限往来单位应有 2 张已生效进项单: total=%d err=%v", total, err)
	}
	if _, total, err = f.svc.AvailableDocs(f.ctx, DirectionOutput, f.partner, "", 1, 10); err != nil || total != 1 {
		t.Fatalf("销项候选应有 1 张: total=%d err=%v", total, err)
	}
	if _, _, err = f.svc.AvailableDocs(f.ctx, "bad", 0, "", 1, 10); err == nil {
		t.Fatal("未知方向必须拒绝")
	}

	// 勾掉一半后剩余额度实时变化
	inv := f.mkInvoice(t, DirectionInput, f.partner, 4000, date)
	f.link(t, inv.ID, inOK, 4000)
	f.act(t, inv.ID, docflow.ActionSubmit)
	f.act(t, inv.ID, docflow.ActionApprove)
	list, _, err = f.svc.AvailableDocs(f.ctx, DirectionInput, f.partner, "", 1, 10)
	if err != nil || len(list) != 1 || list[0].RemainingCent != 6000 || list[0].InvoicedCent != 4000 {
		t.Fatalf("勾稽后剩余额度应 6000: %+v %v", list, err)
	}
}

func TestInvoiceDeleteAndScope(t *testing.T) {
	f := newFixture(t)
	date := "2026-10-25"
	docID := f.mkDoc(t, docTypePurchaseIn, f.partner, 10000, docflow.StatusApproved, false)
	inv := f.mkInvoice(t, DirectionInput, f.partner, 5000, date)
	f.link(t, inv.ID, docID, 3000)

	if err := f.svc.Delete(f.ctx, []idgen.ID{inv.ID}, f.sc); err != nil {
		t.Fatalf("删除草稿发票失败: %v", err)
	}
	if _, err := f.svc.Get(f.ctx, inv.ID, f.sc); err == nil {
		t.Fatal("删除后应查不到")
	}
	var links int64
	if err := f.db.Table("biz_invoice_link").Where("tenant_id = ? AND invoice_id = ?", dbtest.TenantID, int64(inv.ID)).Count(&links).Error; err != nil {
		t.Fatal(err)
	}
	if links != 0 {
		t.Fatalf("删除发票应连带删除勾稽关系，实际剩 %d 条", links)
	}

	// 数据范围：仅本人的范围看不到别人负责的发票
	other := f.mkInvoice(t, DirectionInput, f.partner, 1000, date)
	if err := f.db.Exec("UPDATE biz_invoice SET owner_id = ? WHERE id = ?", int64(f.outsider), int64(other.ID)).Error; err != nil {
		t.Fatal(err)
	}
	sc := &datascope.Scope{UserID: f.owner}
	if _, err := f.svc.Get(f.ctx, other.ID, sc); err == nil {
		t.Fatal("范围外发票应 404")
	}
	if _, _, err := f.svc.List(f.ctx, ListQuery{Page: 1, PageSize: 10}, sc); err != nil {
		t.Fatalf("按范围列发票失败: %v", err)
	}
}
