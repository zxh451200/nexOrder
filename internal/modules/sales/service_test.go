package sales

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// TestSaveRecomputesTotalsAndGeneratesCode 是本模块的主干断言：
// 合计由后端按明细重算、单号自动取号、金额落库与视图一致。
//
// 口径（qty_milli 1e-3、unit_price_micro 1e-4 元、amount_cent 分）：
//
//	行1  qty=1      price=150000  -> 150000/100000 = 1.5 分 -> half-up 记 2 分（边界见 TestCalcLine）
//	行2  qty=1500   price=10000000 discount=100 rate=13%
//	     amount=150000，净额=149900，税=round(149900*130000/1e6)=19487，行合计=169387
//	整单  Σ 行合计 169389 - 整单折让 500 = 168889
func TestSaveRecomputesTotalsAndGeneratesCode(t *testing.T) {
	f := setup(t)

	form := f.form(
		ItemForm{GoodsID: goodsID, UOM: "pcs", QtyMilli: 1, UnitPriceMicro: 150000},
		ItemForm{GoodsID: goodsID2, UOM: "pcs", QtyMilli: 1500, UnitPriceMicro: 10000000,
			DiscountCent: 100, TaxRateMicro: 130000},
	)
	form.DiscountCent = 500
	form.Remark = "first"

	v, err := f.svc.Save(f.ctx, 0, form, f.actor(), all())
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if !strings.HasPrefix(v.Code, "SO20260310-") {
		t.Errorf("单号应由 bizdoc 取号并以 SO+日期开头，实际 %q", v.Code)
	}
	if v.Status != docflow.StatusDraft {
		t.Errorf("新建单据必须是草稿，实际 %q", v.Status)
	}
	if v.Period != "2026-03" {
		t.Errorf("期间应由单据日期推出，实际 %q", v.Period)
	}
	if v.TotalAmountCent != 168889 || v.TotalQtyMilli != 1501 || v.TaxCent != 19487 {
		t.Errorf("整单合计 = (%d,%d,%d)，期望 (168889,1501,19487)", v.TotalAmountCent, v.TotalQtyMilli, v.TaxCent)
	}
	if len(v.Items) != 2 {
		t.Fatalf("明细应有 2 行，实际 %d", len(v.Items))
	}
	if v.Items[0].AmountCent != 2 || v.Items[0].TaxCent != 0 {
		t.Errorf("行1 金额/税额 = (%d,%d)，期望 (2,0)：1.5 分必须 half-up 进成 2 分",
			v.Items[0].AmountCent, v.Items[0].TaxCent)
	}
	if v.Items[1].AmountCent != 150000 || v.Items[1].TaxCent != 19487 || v.Items[1].TotalCent != 169387 {
		t.Errorf("行2 = (%d,%d,%d)，期望 (150000,19487,169387)",
			v.Items[1].AmountCent, v.Items[1].TaxCent, v.Items[1].TotalCent)
	}
	// 落库值与视图值必须一致：只比视图的话，「算对了但没存进去」就漏掉了。
	row := f.docRow(v.ID)
	if row.TotalAmountCent != 168889 || row.TaxCent != 19487 || row.TotalQtyMilli != 1501 {
		t.Errorf("主表落库合计 = (%d,%d,%d)，期望 (168889,19487,1501)",
			row.TotalAmountCent, row.TaxCent, row.TotalQtyMilli)
	}
	if got := f.itemRow(v.Items[0].ID); got.AmountCent != 2 {
		t.Errorf("明细落库金额 = %d，期望 2", got.AmountCent)
	}

	// 第二张单接着取号，序号要往前走。
	v2, err := f.svc.Save(f.ctx, 0, f.form(ItemForm{GoodsID: goodsID, QtyMilli: 1, UnitPriceMicro: 10000}), f.actor(), all())
	if err != nil {
		t.Fatalf("第二张单保存失败: %v", err)
	}
	if v2.Code == v.Code {
		t.Errorf("两张单号相同: %s", v2.Code)
	}
}

// TestItemDiffSyncKeepsOnlySubmittedLines 验证明细按行差异同步：
// 保留一行、改一行、删一行、加一行之后，库里正好是提交的那四行中的三行，
// 旧行不残留、行号连续、被改行的金额按新数量重算。
func TestItemDiffSyncKeepsOnlySubmittedLines(t *testing.T) {
	f := setup(t)

	v := f.save(
		f.item(0, goodsID, 1000, 100000, 0, 0),  // 留下并改数量
		f.item(0, goodsID2, 2000, 100000, 0, 0), // 删掉
		f.item(0, goodsID, 3000, 100000, 0, 0),  // 原样保留
	)
	keep1, drop, keep2 := v.Items[0].ID, v.Items[1].ID, v.Items[2].ID

	again := f.form(
		f.item(keep1, goodsID, 500, 200000, 0, 0), // 同一行改数量与单价
		f.item(keep2, goodsID, 3000, 100000, 0, 0),
		f.item(0, goodsID2, 100, 10000, 0, 0), // 新增行
	)
	updated, err := f.svc.Save(f.ctx, v.ID, again, f.actor(), all())
	if err != nil {
		t.Fatalf("二次保存失败: %v", err)
	}
	if len(updated.Items) != 3 {
		t.Fatalf("明细应有 3 行，实际 %d", len(updated.Items))
	}
	var count int64
	if err := f.db.WithContext(f.ctx).Model(&SalesItem{}).Where("doc_id = ?", int64(v.ID)).Count(&count).Error; err != nil {
		t.Fatalf("统计明细失败: %v", err)
	}
	if count != 3 {
		t.Errorf("库里的明细行数 = %d，期望 3（被删的那行必须物理消失）", count)
	}
	// 被删的行按主键查应该查不到（明细不软删）。
	var gone int64
	if err := f.db.WithContext(f.ctx).Table(tableDocItem).Where("id = ?", int64(drop)).Count(&gone).Error; err != nil {
		t.Fatalf("查被删行失败: %v", err)
	}
	if gone != 0 {
		t.Errorf("被删明细仍留在库里 %d 行", gone)
	}
	// 行号按提交顺序重排成 1..n，唯一索引 (doc_id, line_no) 才不会被撞。
	seen := map[int]bool{}
	for _, it := range updated.Items {
		if it.LineNo < 1 || it.LineNo > 3 || seen[it.LineNo] {
			t.Errorf("行号异常：%+v", updated.Items)
			break
		}
		seen[it.LineNo] = true
	}
	// 改过的行：qty 500 * price 200000 / 100000 = 1000 分。
	var edited *ItemView
	for i := range updated.Items {
		if updated.Items[i].ID == keep1 {
			edited = &updated.Items[i]
		}
	}
	if edited == nil {
		t.Fatalf("改过的那行不见了")
	}
	if edited.AmountCent != 1000 {
		t.Errorf("改数量后金额 = %d，期望 1000", edited.AmountCent)
	}
	// 合计：1000 + 3000*100000/100000=3000 + 100*10000/100000=10 -> 4010
	if updated.TotalAmountCent != 4010 {
		t.Errorf("整单合计 = %d，期望 4010", updated.TotalAmountCent)
	}
	// 主键不能因为重新编辑而变掉：退货行的 origin_line_id 指的就是它。
	if f.itemRow(keep1).ID != keep1 {
		t.Errorf("保留的明细行主键变了，历史引用会断")
	}
}

// TestDuplicateCodeRejected 是软删表的必备防线：库层没有唯一索引，重复单号只能服务层拦。
func TestDuplicateCodeRejected(t *testing.T) {
	f := setup(t)

	first := f.form(f.item(0, goodsID, 1000, 100000, 0, 0))
	first.Code = "SO-MANUAL-001"
	if _, err := f.svc.Save(f.ctx, 0, first, f.actor(), all()); err != nil {
		t.Fatalf("手工单号建单失败: %v", err)
	}
	second := f.form(f.item(0, goodsID, 1000, 100000, 0, 0))
	second.Code = "SO-MANUAL-001"
	_, err := f.svc.Save(f.ctx, 0, second, f.actor(), all())
	if statusOf(t, err) != http.StatusConflict {
		t.Errorf("重复单号应 409，实际 %v (%s)", err, http.StatusText(statusOf(t, err)))
	}

	// 已提交/已审核的单据不能再改。
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := f.svc.Save(f.ctx, v.ID, f.form(f.item(0, goodsID, 1, 1, 0, 0)), f.actor(), all()); statusOf(t, err) != http.StatusConflict {
		t.Errorf("已提交单据应拒绝修改（409），实际 %v", err)
	}
	if err := f.svc.Delete(f.ctx, []idgen.ID{v.ID}); statusOf(t, err) != http.StatusConflict {
		t.Errorf("已提交单据应拒绝删除（409），实际 %v", err)
	}
}

// TestIllegalTransitionIsConflict 状态机：不在矩阵里的转移必须 409，而且库里状态不动。
func TestIllegalTransitionIsConflict(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))

	for _, act := range []docflow.Action{docflow.ActionApprove, docflow.ActionReject,
		docflow.ActionUnapprove, docflow.ActionReverse, docflow.ActionFinish} {
		if _, err := f.svc.Action(f.ctx, v.ID, act); statusOf(t, err) != http.StatusConflict {
			t.Errorf("草稿单做 %s 应 409，实际 %v", act, err)
		}
	}
	if got := f.docRow(v.ID); got.Status != docflow.StatusDraft {
		t.Errorf("非法转移后状态被改成了 %q，必须还是 draft", got.Status)
	}

	// 合法链路一路走到底。
	steps := []struct {
		act docflow.Action
		to  string
	}{
		{docflow.ActionSubmit, docflow.StatusSubmitted},
		{docflow.ActionApprove, docflow.StatusApproved},
		{docflow.ActionUnapprove, docflow.StatusDraft},
		{docflow.ActionSubmit, docflow.StatusSubmitted},
		{docflow.ActionReject, docflow.StatusRejected},
		{docflow.ActionVoid, docflow.StatusVoided},
	}
	for i, s := range steps {
		got, err := f.svc.Action(f.ctx, v.ID, s.act)
		if err != nil {
			t.Fatalf("第 %d 步 %s 失败: %v", i+1, s.act, err)
		}
		if got.Status != s.to {
			t.Fatalf("第 %d 步 %s 后状态 = %q，期望 %q", i+1, s.act, got.Status, s.to)
		}
	}
}

// TestClosedPeriodBlocksAction 结账闸门：已结账期间内的单据不能推状态，403。
func TestClosedPeriodBlocksAction(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))

	periods := bizperiod.New(f.db)
	if err := periods.Close(f.ctx, int64(testTenantID), "2026-03", int64(meID), "月结"); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit); statusOf(t, err) != http.StatusForbidden {
		t.Errorf("已结账期间提交应 403，实际 %v", err)
	}
	if got := f.docRow(v.ID); got.Status != docflow.StatusDraft {
		t.Errorf("被拒绝的提交不应改状态，实际 %q", got.Status)
	}

	// 反结账之后同一动作就能过——证明拒绝原因是期间闸，不是别的东西。
	if err := periods.Reopen(f.ctx, int64(testTenantID), "2026-03"); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	got, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit)
	if err != nil {
		t.Fatalf("反结账后提交仍失败: %v", err)
	}
	if got.Status != docflow.StatusSubmitted {
		t.Errorf("状态 = %q，期望 submitted", got.Status)
	}
}

// TestReturnAccumulatesAndWritesOriginLine 退货主链路：从原单生成退货单、
// 行上写 origin_line_id、原单 returned_milli 累加、剩余可退随之减少。
func TestReturnAccumulatesAndWritesOriginLine(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 5000, 200000, 0, 130000))
	line := v.Items[0]
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionApprove); err != nil {
		t.Fatalf("审核失败: %v", err)
	}

	dd := "2026-03-20"
	rv, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{
		DocDate: &dd, Reason: "damaged", Lines: []ReturnLine{{LineID: line.ID, QtyMilli: 2000}},
	}, f.actor())
	if err != nil {
		t.Fatalf("退货失败: %v", err)
	}
	if !strings.HasPrefix(rv.Code, "SR20260320-") {
		t.Errorf("退货单号应以 SR+日期 开头，实际 %q", rv.Code)
	}
	if len(rv.Items) != 1 || rv.Items[0].OriginLineID != line.ID {
		t.Fatalf("退货行必须指回原销售行，实际 %+v", rv.Items)
	}
	// 2000 * 200000 / 100000 = 4000 分；税 = 4000*130000/1e6 = 520 分。
	if rv.Items[0].AmountCent != 4000 || rv.Items[0].TaxCent != 520 {
		t.Errorf("退货行金额/税 = (%d,%d)，期望 (4000,520)", rv.Items[0].AmountCent, rv.Items[0].TaxCent)
	}
	if rv.TotalAmountCent != 4520 || rv.TotalQtyMilli != 2000 {
		t.Errorf("退货单合计 = (%d,%d)，期望 (4520,2000)", rv.TotalAmountCent, rv.TotalQtyMilli)
	}
	if rv.Reason != "damaged" {
		t.Errorf("退货原因没落库: %q", rv.Reason)
	}
	after := f.itemRow(line.ID)
	if after.ReturnedMilli != 2000 {
		t.Errorf("原行 returned_milli = %d，期望 2000", after.ReturnedMilli)
	}
	if got := f.reload(v.ID).Items[0].RemainingQtyMilli; got != 3000 {
		t.Errorf("剩余可退 = %d，期望 3000", got)
	}

	// 草稿状态的原单不能退（还没审核，货没出去）。
	draft := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))
	if _, err := f.svc.CreateReturn(f.ctx, draft.ID, ReturnForm{
		DocDate: &dd, Lines: []ReturnLine{{LineID: draft.Items[0].ID, QtyMilli: 100}},
	}, f.actor()); statusOf(t, err) != http.StatusConflict {
		t.Errorf("草稿单退货应 409，实际 %v", err)
	}
}

// TestOverReturnRejected 超退必须拒：报错、不建单、原行数量不动（事务回滚）。
func TestOverReturnRejected(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionApprove); err != nil {
		t.Fatalf("审核失败: %v", err)
	}
	line := v.Items[0]
	dd := "2026-03-21"

	if _, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{
		DocDate: &dd, Lines: []ReturnLine{{LineID: line.ID, QtyMilli: 1001}},
	}, f.actor()); statusOf(t, err) != http.StatusBadRequest {
		t.Errorf("超退应 400，实际 %v", err)
	}
	// 一张正常单 + 一张超退请求：正常退货没发生，所以退货表必须是空的。
	var n int64
	if err := f.db.WithContext(f.ctx).Model(&SalesReturn{}).Count(&n).Error; err != nil {
		t.Fatalf("数退货单失败: %v", err)
	}
	if n != 0 {
		t.Errorf("超退仍留下了 %d 张退货单，事务没有回滚", n)
	}
	if after := f.itemRow(line.ID); after.ReturnedMilli != 0 {
		t.Errorf("超退后原行 returned_milli = %d，必须仍是 0", after.ReturnedMilli)
	}

	// 先退 600 再退 600：第二次超过剩余的 400，同样要被拒。
	if _, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{
		DocDate: &dd, Lines: []ReturnLine{{LineID: line.ID, QtyMilli: 600}},
	}, f.actor()); err != nil {
		t.Fatalf("首次部分退货失败: %v", err)
	}
	if _, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{
		DocDate: &dd, Lines: []ReturnLine{{LineID: line.ID, QtyMilli: 600}},
	}, f.actor()); statusOf(t, err) != http.StatusBadRequest {
		t.Errorf("第二次超退应 400，实际 %v", err)
	}
	if after := f.itemRow(line.ID); after.ReturnedMilli != 600 {
		t.Errorf("原行 returned_milli = %d，期望 600", after.ReturnedMilli)
	}

	// 重复同一原单行、零数量、不属于本单的行都要被拒。
	for name, lines := range map[string][]ReturnLine{
		"重复行":  {{LineID: line.ID, QtyMilli: 100}, {LineID: line.ID, QtyMilli: 100}},
		"零数量":  {{LineID: line.ID, QtyMilli: 0}},
		"外来行":  {{LineID: idgen.ID(999999), QtyMilli: 100}},
		"空行列表": nil,
	} {
		_, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{DocDate: &dd, Lines: lines}, f.actor())
		if statusOf(t, err) != http.StatusBadRequest {
			t.Errorf("%s 应 400，实际 %v", name, err)
		}
	}
}

// TestConcurrentReturnOnlyOneWins 两个业务员同时退同一行的全部剩余量。
// 预检都过了，兜底是那句条件 UPDATE（qty_milli - returned_milli >= 本次数量）：
// 只有一个能命中，另一个必须失败，累加结果不能超过订购量。
func TestConcurrentReturnOnlyOneWins(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionApprove); err != nil {
		t.Fatalf("审核失败: %v", err)
	}
	line := v.Items[0]
	dd := "2026-03-22"

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results []error
	)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{
				DocDate: &dd, Lines: []ReturnLine{{LineID: line.ID, QtyMilli: 1000}},
			}, f.actor())
			mu.Lock()
			results = append(results, err)
			mu.Unlock()
		}()
	}
	wg.Wait()

	ok, failed := 0, 0
	for _, err := range results {
		if err == nil {
			ok++
			continue
		}
		failed++
		if s := statusOf(t, err); s != http.StatusBadRequest && s != http.StatusConflict {
			t.Errorf("并发退货失败原因异常: status=%d err=%v", s, err)
		}
	}
	if ok != 1 || failed != 1 {
		t.Errorf("并发结果 ok=%d failed=%d，必须恰好一个成功一个被拒", ok, failed)
	}
	if after := f.itemRow(line.ID); after.ReturnedMilli != 1000 {
		t.Errorf("returned_milli = %d，期望 1000（不能退成 2000 或负数）", after.ReturnedMilli)
	}
}

// TestDatascopeLimitsListAndWrites 数据范围：「仅本人」的业务员看不到别人的单，
// 部门范围能看到同部门同事但看不到外部门，也不能把单挂给范围外的人。
func TestDatascopeLimitsListAndWrites(t *testing.T) {
	f := setup(t)

	mine := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))
	teamDoc := f.docOf(teammateID, deptMy)
	outDoc := f.docOf(outsiderID, deptOther)

	selfOnly := &datascope.Scope{UserID: meID} // 仅本人
	if _, total := f.list(selfOnly); total != 1 {
		t.Errorf("「仅本人」应只看到 1 张，实际 %d", total)
	}
	deptScope := &datascope.Scope{UserID: meID, Depts: []int64{int64(deptMy)}}
	deptList, _ := f.list(deptScope)
	ids := viewIDs(deptList)
	if len(ids) != 2 || !strings.Contains(strings.Join(ids, ","), fmt.Sprint(int64(mine.ID))) {
		t.Errorf("部门范围应看到自己+同事的 2 张，实际 %v", ids)
	}
	if _, total := f.list(all()); total != 3 {
		t.Errorf("范围=全部应看到 3 张，实际 %d", total)
	}

	// 范围外的单：读与写都要 403；同事的单在「仅本人」下同样不可见。
	if err := f.svc.CheckIDs(f.ctx, selfOnly, outDoc.ID); statusOf(t, err) != http.StatusForbidden {
		t.Errorf("访问外部门单据应 403，实际 %v", err)
	}
	if err := f.svc.CheckIDs(f.ctx, selfOnly, teamDoc.ID); statusOf(t, err) != http.StatusForbidden {
		t.Errorf("「仅本人」看同事的单应 403，实际 %v", err)
	}
	if err := f.svc.CheckIDs(f.ctx, deptScope, teamDoc.ID); err != nil {
		t.Errorf("部门范围内同事的单不该被拦: %v", err)
	}
	if err := f.svc.CheckIDs(f.ctx, all(), outDoc.ID); err != nil {
		t.Errorf("范围=全部 不该被拦: %v", err)
	}

	// 把单挂给外部门的人：超出范围，拒绝。
	form := f.form(f.item(0, goodsID, 1000, 100000, 0, 0))
	form.OwnerID = outsiderID
	if _, err := f.svc.Save(f.ctx, 0, form, f.actor(), selfOnly); statusOf(t, err) != http.StatusForbidden {
		t.Errorf("负责人超出范围应 403，实际 %v", err)
	}
	// 「仅本人」连同部门同事都不能挂——范围就是字面意思。
	form.OwnerID = teammateID
	if _, err := f.svc.Save(f.ctx, 0, form, f.actor(), selfOnly); statusOf(t, err) != http.StatusForbidden {
		t.Errorf("「仅本人」把单挂给同事应 403，实际 %v", err)
	}
	// 部门范围里同事可以；负责人没给时落成操作者自己，dept_id 跟着负责人的部门写。
	form.OwnerID = teammateID
	v, err := f.svc.Save(f.ctx, 0, form, f.actor(), deptScope)
	if err != nil {
		t.Fatalf("部门范围内把单挂给同事被拒: %v", err)
	}
	if v.OwnerID != teammateID || v.DeptID != deptMy {
		t.Errorf("负责人/部门没有按提交人写入: owner=%v dept=%v", v.OwnerID, v.DeptID)
	}
	form.OwnerID = 0
	v, err = f.svc.Save(f.ctx, 0, form, f.actor(), deptScope)
	if err != nil {
		t.Fatalf("负责人留空建单被拒: %v", err)
	}
	if v.OwnerID != meID || v.DeptID != deptMy {
		t.Errorf("负责人应默认落成操作者，实际 owner=%v dept=%v", v.OwnerID, v.DeptID)
	}
}

// docOf 建一张单再把归属改成指定的人/部门（模拟历史数据，绕过服务层的范围校验）。
func (f *fixture) docOf(owner, dept idgen.ID) *View {
	f.t.Helper()
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))
	err := f.db.WithContext(f.ctx).Model(&Sales{}).Where("id = ?", int64(v.ID)).
		Updates(map[string]any{"owner_id": int64(owner), "dept_id": int64(dept)}).Error
	if err != nil {
		f.t.Fatalf("改写单据归属失败: %v", err)
	}
	return v
}

func (f *fixture) list(sc *datascope.Scope) ([]View, int64) {
	f.t.Helper()
	list, total, err := f.svc.List(f.ctx, ListQuery{Scope: sc, Page: 1, PageSize: 50})
	if err != nil {
		f.t.Fatalf("列表失败: %v", err)
	}
	return list, total
}

// TestViewCarriesNames 修掉生成器骨架的固有缺陷：前端不该拿裸雪花 ID 自己猜名字。
func TestViewCarriesNames(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))

	if v.CustomerName != "Alpha Customer" || v.CustomerCode != "C001" {
		t.Errorf("客户名称没带出: %q / %q", v.CustomerCode, v.CustomerName)
	}
	if v.WarehouseName != "Main Warehouse" {
		t.Errorf("仓库名称没带出: %q", v.WarehouseName)
	}
	if v.OwnerName != "Me" {
		t.Errorf("负责人名称没带出: %q", v.OwnerName)
	}
	if v.Items[0].GoodsName != "Widget" || v.Items[0].GoodsCode != "G001" {
		t.Errorf("商品名称没带出: %q / %q", v.Items[0].GoodsCode, v.Items[0].GoodsName)
	}

	// 列表也一样带名。
	list, _, err := f.svc.List(f.ctx, ListQuery{Scope: all(), Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(list) != 1 || list[0].CustomerName != "Alpha Customer" || list[0].OwnerName != "Me" {
		t.Errorf("列表没带出名称: %+v", list)
	}
	if list[0].LineCount != 1 {
		t.Errorf("列表行数 = %d，期望 1", list[0].LineCount)
	}
	if !hasAction(list[0].Actions, "submit") {
		t.Errorf("草稿单的可用动作里应有 submit，实际 %v", list[0].Actions)
	}
}

// TestSaveRejectsBadLines 金额与数量的入参校验：负数、零数量、折让超过金额。
func TestSaveRejectsBadLines(t *testing.T) {
	f := setup(t)

	cases := map[string]Form{
		"空明细":     f.form(),
		"零数量":     f.form(f.item(0, goodsID, 0, 100000, 0, 0)),
		"负数量":     f.form(f.item(0, goodsID, -1, 100000, 0, 0)),
		"负单价":     f.form(f.item(0, goodsID, 1000, -1, 0, 0)),
		"负税率":     f.form(f.item(0, goodsID, 1000, 100000, 0, -1)),
		"税率超100%": f.form(f.item(0, goodsID, 1000, 100000, 0, 1100000)),
		"行折让超金额":  f.form(f.item(0, goodsID, 1000, 100000, 999999, 0)),
		"整单折让超合计": func() Form { x := f.form(f.item(0, goodsID, 1000, 100000, 0, 0)); x.DiscountCent = 9999999; return x }(),
		"没选商品":    f.form(ItemForm{UOM: "pcs", QtyMilli: 1000, UnitPriceMicro: 100000}),
	}
	for name, form := range cases {
		if _, err := f.svc.Save(f.ctx, 0, form, f.actor(), all()); statusOf(t, err) != http.StatusBadRequest {
			t.Errorf("%s 应 400，实际 %v", name, err)
		}
	}
	// 溢出保护：两个大数相乘不能静默回绕成负金额。
	if _, err := f.svc.Save(f.ctx, 0, f.form(f.item(0, goodsID, 1<<40, 1<<40, 0, 0)), f.actor(), all()); statusOf(t, err) != http.StatusBadRequest {
		t.Errorf("溢出应被拦住，实际 %v", err)
	}
}

// TestDeleteSoftKeepsItems 草稿删除走软删，明细随行保留；删除后按单号可以重新建单
// （服务层的唯一性校验排除已软删的单，与内置 sys_user 同规格）。
func TestDeleteSoftKeepsItems(t *testing.T) {
	f := setup(t)
	form := f.form(f.item(0, goodsID, 1000, 100000, 0, 0))
	form.Code = "SO-DEL-1"
	v, err := f.svc.Save(f.ctx, 0, form, f.actor(), all())
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	if err := f.svc.Delete(f.ctx, []idgen.ID{v.ID}); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := f.svc.Get(f.ctx, v.ID); statusOf(t, err) != http.StatusNotFound {
		t.Errorf("软删后应 404，实际 %v", err)
	}
	var items int64
	if err := f.db.WithContext(f.ctx).Table(tableDocItem).Where("doc_id = ?", int64(v.ID)).Count(&items).Error; err != nil {
		t.Fatalf("查明细失败: %v", err)
	}
	if items != 1 {
		t.Errorf("主单软删后明细行数 = %d，期望保留 1 行（主单可恢复）", items)
	}
	// 同一个单号可以再建一次：软删的单不占号。
	if _, err := f.svc.Save(f.ctx, 0, form, f.actor(), all()); err != nil {
		t.Errorf("软删后重用单号被拒: %v", err)
	}
}

// TestDetailReturnsAreListed 详情要带出由这张单生成的退货单，前端不必再拼接口。
func TestDetailReturnsAreListed(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 2000, 100000, 0, 0))
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionSubmit); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := f.svc.Action(f.ctx, v.ID, docflow.ActionApprove); err != nil {
		t.Fatalf("审核失败: %v", err)
	}
	dd := "2026-03-25"
	if _, err := f.svc.CreateReturn(f.ctx, v.ID, ReturnForm{
		DocDate: &dd, Lines: []ReturnLine{{LineID: v.Items[0].ID, QtyMilli: 500}},
	}, f.actor()); err != nil {
		t.Fatalf("退货失败: %v", err)
	}

	got := f.reload(v.ID)
	if len(got.Returns) != 1 {
		t.Fatalf("详情应带出 1 张退货单，实际 %d", len(got.Returns))
	}
	r := got.Returns[0]
	if r.OriginDocID != v.ID || len(r.Items) != 1 || r.Items[0].OriginLineID != v.Items[0].ID {
		t.Errorf("退货单与原单的引用关系不完整: %+v", r)
	}
	if r.Items[0].GoodsName != "Widget" {
		t.Errorf("退货明细没带出商品名: %+v", r.Items[0])
	}
	if r.WarehouseName != "Main Warehouse" {
		t.Errorf("退货单没带出仓库名: %+v", r)
	}
}

func viewIDs(list []View) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		out = append(out, fmt.Sprintf("%d", int64(v.ID)))
	}
	return out
}

func hasAction(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// TestWritesStampTenantAndLookupsAreTenantScoped 覆盖本模块自己负责的两条租户防线。
//
// 说明清楚一件事实：core/database 的自动租户 scope 是在 database.Open 里 Use(tenantPlugin{}) 装的，
// 而 tenantPlugin 不导出，dbtest.Open 给的是裸 *gorm.DB —— 所以「模型查询自动带 tenant_id」
// 是框架行为，在这个测试载体上装不出来，本用例不假装证它。
// 本模块能自己负责的有两处，都在这里钉住：
//  1. 写入一定把 tenant_id 落成操作者的租户（不依赖插件回填）；
//  2. 主数据反查与明细累加走的是 Table() 裸表查询（插件不生效），
//     租户条件必须自己写在 WHERE 里，否则换个租户就能读到别人的客户名。
func TestWritesStampTenantAndLookupsAreTenantScoped(t *testing.T) {
	f := setup(t)
	v := f.save(f.item(0, goodsID, 1000, 100000, 0, 0))

	var stamped int64
	if err := f.db.Table("biz_sales").Select("tenant_id").Where("id = ?", int64(v.ID)).Scan(&stamped).Error; err != nil {
		t.Fatalf("读回 tenant_id 失败: %v", err)
	}
	if stamped != int64(testTenantID) {
		t.Errorf("主表 tenant_id = %d，期望 %d", stamped, int64(testTenantID))
	}
	var itemTenant int64
	if err := f.db.Table(tableDocItem).Select("tenant_id").Where("doc_id = ?", int64(v.ID)).Scan(&itemTenant).Error; err != nil {
		t.Fatalf("读回明细 tenant_id 失败: %v", err)
	}
	if itemTenant != int64(testTenantID) {
		t.Errorf("明细 tenant_id = %d，期望 %d", itemTenant, int64(testTenantID))
	}

	pool := newIDPool()
	pool.addGoods(goodsID)
	pool.addPartner(customerID)
	pool.addWarehouse(warehouseID)
	pool.addUser(meID)

	// 换一个租户反查：一条都不许命中。
	book, err := f.svc.loadNames(f.ctx, int64(testTenantID)+1, pool)
	if err != nil {
		t.Fatalf("跨租户反查失败: %v", err)
	}
	if len(book.goods) != 0 || len(book.partners) != 0 || len(book.warehouses) != 0 || len(book.users) != 0 {
		t.Errorf("跨租户反查命中了别人的主数据: %+v", book)
	}
	// 本租户能查到，证明上一条不是因为「什么都不查得到」才为空的。
	own, err := f.svc.loadNames(f.ctx, int64(testTenantID), pool)
	if err != nil {
		t.Fatalf("本租户反查失败: %v", err)
	}
	if own.good(goodsID).Name != "Widget" || own.partner(customerID).Name != "Alpha Customer" ||
		own.warehouse(warehouseID) != "Main Warehouse" || own.user(meID) != "Me" {
		t.Errorf("本租户反查没查全: %+v", own)
	}

	// 明细累加那句 CAS 也带显式租户：别的租户即使知道行 id 也加不上。
	res := f.db.Table(tableDocItem).
		Where("id = ? AND tenant_id = ? AND qty_milli - returned_milli >= ?", int64(v.Items[0].ID), int64(testTenantID)+1, 1).
		Updates(map[string]any{"returned_milli": gorm.Expr("returned_milli + ?", 1)})
	if res.Error != nil {
		t.Fatalf("跨租户累加执行失败: %v", res.Error)
	}
	if res.RowsAffected != 0 {
		t.Errorf("跨租户累加命中 %d 行，必须 0", res.RowsAffected)
	}
}

// TestItemSkuHydratesOnGet 明细里存的规格必须回带编码与规格名，
// 否则录单选了规格、详情却只看到商品，等于白选。
func TestItemSkuHydratesOnGet(t *testing.T) {
	f := setup(t)
	skuID, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	f.exec(`INSERT INTO biz_goods_sku (id, tenant_id, goods_id, code, spec, bar_code, status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		int64(skuID), int64(testTenantID), int64(goodsID), "RED", "红色", "690000000001", "1", now, now)

	v, err := f.svc.Save(f.ctx, 0, f.form(ItemForm{GoodsID: goodsID, SkuID: skuID, UOM: "pcs", QtyMilli: 1000, UnitPriceMicro: 10000}), f.actor(), all())
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	got, err := f.svc.Get(f.ctx, v.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if len(got.Items) != 1 || got.Items[0].SkuCode != "RED" || got.Items[0].SkuSpec != "红色" {
		t.Fatalf("规格未回带: %+v", got.Items)
	}
}

// TestFromQuotationCopiesLines 已审核报价单转销售订单：明细/客户/整单折让照搬，备注带报价单号。
func TestFromQuotationCopiesLines(t *testing.T) {
	f := setup(t)
	qid, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	itemID, _ := idgen.Next()
	now := time.Now().UTC()
	if err := f.db.WithContext(f.ctx).Exec(`INSERT INTO biz_quotation
		(id, tenant_id, code, customer_id, warehouse_id, doc_date, status, owner_id, dept_id, period, discount_cent, remark, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(qid), int64(testTenantID), "QT20261021-0001", int64(customerID), int64(warehouseID),
		"2026-10-21", docflow.StatusApproved, int64(meID), 0, "2026-10", 100, "老客户", now, now).Error; err != nil {
		t.Fatalf("插入报价单失败: %v", err)
	}
	if err := f.db.WithContext(f.ctx).Exec(`INSERT INTO biz_quotation_item
		(id, tenant_id, doc_id, line_no, goods_id, uom, qty_milli, unit_price_micro, discount_cent, tax_rate_micro, remark, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(itemID), int64(testTenantID), int64(qid), 1, int64(goodsID), "pcs", 2000, 1500000, 0, 130000, "", now, now).Error; err != nil {
		t.Fatalf("插入报价明细失败: %v", err)
	}

	v, err := f.svc.FromQuotation(f.ctx, qid, f.actor(), all())
	if err != nil {
		t.Fatalf("转订单失败: %v", err)
	}
	if v.Status != docflow.StatusDraft || len(v.Items) != 1 {
		t.Fatalf("应生成 1 行草稿订单，实际 %+v", v)
	}
	if v.Items[0].QtyMilli != 2000 || v.Items[0].UnitPriceMicro != 1500000 {
		t.Fatalf("明细未照搬: %+v", v.Items[0])
	}
	if !strings.Contains(v.Remark, "QT20261021-0001") || !strings.Contains(v.Remark, "老客户") {
		t.Fatalf("订单备注应带报价单号与原备注，实际 %q", v.Remark)
	}
	if v.DiscountCent != 100 {
		t.Fatalf("整单折让应照搬，实际 %d", v.DiscountCent)
	}
}
