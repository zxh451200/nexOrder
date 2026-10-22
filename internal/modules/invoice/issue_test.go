package invoice

import (
	"testing"

	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/internal/pkg/port"
)

// 销项发票开票：走 port 层、落开票状态、重复调用幂等；进项发票必须拒绝。
func TestIssueOutputInvoice(t *testing.T) {
	port.ResetMocks()
	f := newFixture(t)
	if err := f.db.Exec("UPDATE biz_partner SET tax_no = ? WHERE id = ?", "91310000TEST0001X", int64(f.partner)).Error; err != nil {
		t.Fatalf("补税号失败: %v", err)
	}
	docID := f.mkDoc(t, docTypeSalesOut, f.partner, 10000, docflow.StatusApproved, false)
	inv := f.mkInvoice(t, DirectionOutput, f.partner, 10000, "2026-10-24")
	f.link(t, inv.ID, docID, 10000)
	f.act(t, inv.ID, docflow.ActionSubmit)
	f.act(t, inv.ID, docflow.ActionApprove)

	v, err := f.svc.Issue(f.ctx, inv.ID, f.sc)
	if err != nil {
		t.Fatalf("开票失败: %v", err)
	}
	if v.IssueStatus != "issued" || v.IssuedNo == "" || v.IssuedAt == nil {
		t.Fatalf("开票结果未落库: %+v", v)
	}
	first := v.IssuedNo
	v2, err := f.svc.Issue(f.ctx, inv.ID, f.sc)
	if err != nil {
		t.Fatalf("重复开票失败: %v", err)
	}
	if v2.IssuedNo != first {
		t.Fatalf("重复开票应幂等，第一次 %s，第二次 %s", first, v2.IssuedNo)
	}

	in := f.mkInvoice(t, DirectionInput, f.partner, 100, "2026-10-24")
	f.act(t, in.ID, docflow.ActionSubmit)
	f.act(t, in.ID, docflow.ActionApprove)
	if _, err := f.svc.Issue(f.ctx, in.ID, f.sc); err == nil {
		t.Fatal("进项发票不应允许开票")
	}
}
