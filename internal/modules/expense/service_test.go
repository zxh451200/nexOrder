package expense

import (
	"context"
	"strings"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

type fixtureData struct {
	svc      *Service
	ctx      context.Context
	ac       Actor
	sc       *datascope.Scope
	owner    idgen.ID
	peer     idgen.ID
	peerIn   idgen.ID
	outsider idgen.ID
	partner  idgen.ID
}

func fixture(t *testing.T) fixtureData {
	t.Helper()
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	now := time.Now().UTC()
	// 业务迁移只建 biz_* 表；sys_user 由框架迁移创建，这里补一张最小脚手架。
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS sys_user (
		id BIGINT PRIMARY KEY,
		tenant_id BIGINT NOT NULL DEFAULT 0,
		dept_id BIGINT NOT NULL DEFAULT 0,
		nickname VARCHAR(64) NOT NULL DEFAULT '',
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
	owner, peer, peerIn, outsider, partner := next(), next(), next(), next(), next()
	for _, u := range []struct {
		id   idgen.ID
		dept int64
		name string
	}{
		{owner, 100, "费用会计"},
		{peer, 100, "同部门同事"},
		{peerIn, 100, "同部门另一人"},
		{outsider, 200, "别的部门"},
	} {
		if err := db.Exec("INSERT INTO sys_user (id, tenant_id, dept_id, nickname) VALUES (?,?,?,?)",
			int64(u.id), dbtest.TenantID, u.dept, u.name).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`INSERT INTO biz_partner (id, tenant_id, code, name, roles, contact, phone, tax_no, credit_code, term_days, status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(partner), dbtest.TenantID, "P-EX", "费用供应商", "supplier", "", "", "", "", 30, "1", now, now).Error; err != nil {
		t.Fatalf("夹具写入失败: %v", err)
	}
	return fixtureData{
		svc: NewService(db), ctx: ctx,
		ac:    Actor{UserID: owner, TenantID: dbtest.TenantID},
		sc:    &datascope.Scope{All: true, UserID: owner},
		owner: owner, peer: peer, peerIn: peerIn, outsider: outsider, partner: partner,
	}
}

func baseForm(f fixtureData, date string) Form {
	return Form{
		Kind: KindExpense, Category: "差旅费", PartnerID: f.partner, DocDate: &date,
		AmountCent: 12345, Method: "cash", Account: "备用金", Remark: "高铁票",
	}
}

func TestExpenseLifecycle(t *testing.T) {
	f := fixture(t)
	date := "2026-10-21"
	v, err := f.svc.Save(f.ctx, 0, baseForm(f, date), f.ac, f.sc)
	if err != nil {
		t.Fatalf("保存费用单失败: %v", err)
	}
	if v.Status != docflow.StatusDraft || !strings.HasPrefix(v.Code, "EX") {
		t.Fatalf("新建应为 EX 开头的草稿，实际 %+v", v)
	}
	if v.AmountCent != 12345 || v.Kind != KindExpense || v.Period != "2026-10" {
		t.Fatalf("金额/类型/期间不对: %+v", v)
	}
	if v.PartnerName != "费用供应商" || v.OwnerName != "费用会计" {
		t.Fatalf("往来单位/负责人未回带名称: %+v", v)
	}
	if !v.Editable || len(v.Actions) != 2 || v.Actions[0] != string(docflow.ActionSubmit) {
		t.Fatalf("草稿应可编辑且只允许提交/作废: %+v", v)
	}
	if _, err := f.svc.Act(f.ctx, v.ID, docflow.ActionApprove, f.sc); err == nil {
		t.Fatal("草稿不能直接审核")
	}

	if list, total, err := f.svc.List(f.ctx, ListQuery{Keyword: "EX", Page: 1, PageSize: 10}, f.sc); err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("列表应命中 1 条: total=%d err=%v", total, err)
	}
	if _, total, err := f.svc.List(f.ctx, ListQuery{Kind: KindIncome, Page: 1, PageSize: 10}, f.sc); err != nil || total != 0 {
		t.Fatalf("按收入筛选不应命中费用单: total=%d err=%v", total, err)
	}

	if v2, err := f.svc.Act(f.ctx, v.ID, docflow.ActionSubmit, f.sc); err != nil || v2.Status != docflow.StatusSubmitted {
		t.Fatalf("提交失败: %+v %v", v2, err)
	}
	if _, err := f.svc.Save(f.ctx, v.ID, baseForm(f, date), f.ac, f.sc); err == nil {
		t.Fatal("已提交的费用单不应允许修改")
	}
	if v3, err := f.svc.Act(f.ctx, v.ID, docflow.ActionApprove, f.sc); err != nil || v3.Status != docflow.StatusApproved {
		t.Fatalf("审核失败: %+v %v", v3, err)
	}
	if _, err := f.svc.Save(f.ctx, v.ID, baseForm(f, date), f.ac, f.sc); err == nil {
		t.Fatal("已审核的费用单不应允许修改")
	}
	if err := f.svc.Delete(f.ctx, v.ID, f.sc); err == nil {
		t.Fatal("已审核的费用单不应允许删除")
	}

	if v4, err := f.svc.Act(f.ctx, v.ID, docflow.ActionUnapprove, f.sc); err != nil || v4.Status != docflow.StatusDraft {
		t.Fatalf("反审核失败: %+v %v", v4, err)
	}
	updated := baseForm(f, date)
	updated.AmountCent = 20000
	updated.Category = "交通费"
	v5, err := f.svc.Save(f.ctx, v.ID, updated, f.ac, f.sc)
	if err != nil {
		t.Fatalf("反审核后修改失败: %v", err)
	}
	if v5.AmountCent != 20000 || v5.Category != "交通费" {
		t.Fatalf("修改未生效: %+v", v5)
	}
	if v5.OwnerID != f.owner {
		t.Fatalf("前端未传负责人时应保留原负责人，实际 %s", v5.OwnerID)
	}

	if v6, err := f.svc.Act(f.ctx, v.ID, docflow.ActionVoid, f.sc); err != nil || v6.Status != docflow.StatusVoided {
		t.Fatalf("作废失败: %+v %v", v6, err)
	}
	if err := f.svc.Delete(f.ctx, v.ID, f.sc); err == nil {
		t.Fatal("已作废的费用单不应允许删除")
	}

	// 草稿删除后查不到
	draft, err := f.svc.Save(f.ctx, 0, baseForm(f, date), f.ac, f.sc)
	if err != nil {
		t.Fatalf("新建待删除草稿失败: %v", err)
	}
	if err := f.svc.Delete(f.ctx, draft.ID, f.sc); err != nil {
		t.Fatalf("删除草稿失败: %v", err)
	}
	if _, err := f.svc.Get(f.ctx, draft.ID, f.sc); err == nil {
		t.Fatal("删除后应查不到")
	}
}

func TestExpenseRejectThenEdit(t *testing.T) {
	f := fixture(t)
	date := "2026-10-22"
	v, err := f.svc.Save(f.ctx, 0, baseForm(f, date), f.ac, f.sc)
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if _, err := f.svc.Act(f.ctx, v.ID, docflow.ActionSubmit, f.sc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	v2, err := f.svc.Act(f.ctx, v.ID, docflow.ActionReject, f.sc)
	if err != nil || v2.Status != docflow.StatusRejected {
		t.Fatalf("驳回失败: %+v %v", v2, err)
	}
	if !v2.Editable {
		t.Fatal("已驳回的费用单应允许修改")
	}
	if _, err := f.svc.Save(f.ctx, v.ID, baseForm(f, date), f.ac, f.sc); err != nil {
		t.Fatalf("已驳回后修改失败: %v", err)
	}
}

func TestExpenseValidation(t *testing.T) {
	f := fixture(t)
	date := "2026-10-23"
	cases := []struct {
		name string
		mod  func(*Form)
	}{
		{"金额为 0", func(x *Form) { x.AmountCent = 0 }},
		{"金额为负", func(x *Form) { x.AmountCent = -1 }},
		{"类型非法", func(x *Form) { x.Kind = "transfer" }},
		{"类型为空", func(x *Form) { x.Kind = "" }},
		{"类别为空", func(x *Form) { x.Category = "   " }},
		{"类别超长", func(x *Form) { x.Category = strings.Repeat("类", maxCategoryLen+1) }},
		{"日期非法", func(x *Form) { x.DocDate = ptr("2026-13-40") }},
		{"备注超长", func(x *Form) { x.Remark = strings.Repeat("备", maxRemarkRunes+1) }},
	}
	for _, c := range cases {
		fm := baseForm(f, date)
		c.mod(&fm)
		if _, err := f.svc.Save(f.ctx, 0, fm, f.ac, f.sc); err == nil {
			t.Errorf("%s：应被拒绝却保存成功", c.name)
		}
	}
}

func TestExpenseDataScope(t *testing.T) {
	f := fixture(t)
	date := "2026-10-24"
	v, err := f.svc.Save(f.ctx, 0, baseForm(f, date), f.ac, f.sc)
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}

	// 别的部门且未参与：列表不可见，详情与动作按不存在处理
	other := &datascope.Scope{UserID: f.outsider, Depts: []int64{200}}
	if list, total, err := f.svc.List(f.ctx, ListQuery{Page: 1, PageSize: 10}, other); err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("范围外不应看到费用单: total=%d err=%v", total, err)
	}
	if _, err := f.svc.Get(f.ctx, v.ID, other); err == nil {
		t.Fatal("范围外详情应 404")
	}
	if _, err := f.svc.Act(f.ctx, v.ID, docflow.ActionSubmit, other); err == nil {
		t.Fatal("范围外不应能提交")
	}

	// 同部门可见
	sameDept := &datascope.Scope{UserID: f.peer, Depts: []int64{100}}
	if _, total, err := f.svc.List(f.ctx, ListQuery{Page: 1, PageSize: 10}, sameDept); err != nil || total != 1 {
		t.Fatalf("同部门应看到 1 条: total=%d err=%v", total, err)
	}

	// 仅本人范围：同事看不到，本人看得到
	self := &datascope.Scope{UserID: f.peer}
	if _, total, err := f.svc.List(f.ctx, ListQuery{Page: 1, PageSize: 10}, self); err != nil || total != 0 {
		t.Fatalf("仅本人范围不应看到他人单据: total=%d err=%v", total, err)
	}
	mine := &datascope.Scope{UserID: f.owner}
	if _, total, err := f.svc.List(f.ctx, ListQuery{Page: 1, PageSize: 10}, mine); err != nil || total != 1 {
		t.Fatalf("本人范围应看到自己的单据: total=%d err=%v", total, err)
	}

	// 给范围外的用户代录：负责人超出数据范围，保存应被拒绝
	bad := baseForm(f, date)
	bad.OwnerID = f.outsider
	if _, err := f.svc.Save(f.ctx, 0, bad, Actor{UserID: f.peer, TenantID: dbtest.TenantID}, sameDept); err == nil {
		t.Fatal("负责人超出数据范围时应拒绝保存")
	}
}

func ptr(s string) *string { return &s }
