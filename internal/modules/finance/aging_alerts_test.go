package finance

import (
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// TestAgingAlerts 报警簿只列「逾期超过阈值且未结清」的账单，排序按逾期天数。
func TestAgingAlerts(t *testing.T) {
	f := newFixture(t)
	p := f.mkPartner(t, "报警客户", 30)
	today := time.Now().UTC()
	old := today.AddDate(0, 0, -100)
	recent := today.AddDate(0, 0, -10)

	bOld := f.mkBill(t, p, "receivable", 10000, today)
	bRecent := f.mkBill(t, p, "receivable", 5000, today)
	bPaid := f.mkBill(t, p, "receivable", 8000, today)
	bOther := f.mkBill(t, p, "receivable", 9000, today)
	upd := func(id idgen.ID, fields map[string]any) {
		t.Helper()
		if err := f.db.WithContext(f.ctx).Model(&Bill{}).Where("id = ?", int64(id)).Updates(fields).Error; err != nil {
			t.Fatalf("更新账单失败: %v", err)
		}
	}
	upd(bOld, map[string]any{"due_date": old, "settled_cent": 2000})
	upd(bRecent, map[string]any{"due_date": recent})
	upd(bPaid, map[string]any{"due_date": old, "settled_cent": 8000})
	upd(bOther, map[string]any{"due_date": old, "owner_id": 424242})

	v, err := f.svc.AgingAlerts(f.ctx, ListQuery{}, 30, &datascope.Scope{All: true, UserID: idgen.ID(testUser)})
	if err != nil {
		t.Fatalf("报警簿查询失败: %v", err)
	}
	if v.Count != 2 || len(v.Rows) != 2 {
		t.Fatalf("应命中 2 张逾期账单，实际 %+v", v.Rows)
	}
	if v.Rows[0].OverdueDays < 99 || v.Rows[0].OverdueDays > 101 {
		t.Fatalf("首行应是最老的逾期单（约 100 天），实际 %d", v.Rows[0].OverdueDays)
	}
	var oldRow *AgingAlertRow
	for i := range v.Rows {
		if v.Rows[i].ID == bOld {
			oldRow = &v.Rows[i]
		}
	}
	if oldRow == nil || oldRow.BalanceCent != 8000 {
		t.Fatalf("未结清余额 8000 的账单应出现，实际 %+v", v.Rows)
	}
	if v.TotalCent != 8000+9000 {
		t.Fatalf("合计应为 17000，实际 %d", v.TotalCent)
	}
	if v.OldestDays < 99 {
		t.Fatalf("最老逾期天数不对: %d", v.OldestDays)
	}
	// 阈值提高到 200 天：全部不命中
	if v2, _ := f.svc.AgingAlerts(f.ctx, ListQuery{}, 200, &datascope.Scope{All: true, UserID: idgen.ID(testUser)}); v2.Count != 0 {
		t.Fatalf("200 天阈值不应命中，实际 %d", v2.Count)
	}
	// 受限范围看不到别人的单
	sc := &datascope.Scope{UserID: idgen.ID(testUser)}
	if v3, _ := f.svc.AgingAlerts(f.ctx, ListQuery{}, 30, sc); v3.Count != 1 || v3.Rows[0].ID != bOld {
		t.Fatalf("仅本人范围应只看到自己的 1 张，实际 %+v", v3.Rows)
	}
	// 已结清/未逾期/非生效状态都不进报警簿
	for _, r := range v.Rows {
		if r.ID == bPaid || r.ID == bRecent {
			t.Fatalf("不应出现已结清或未逾期的单: %+v", r)
		}
	}
	_ = docflow.StatusApproved
}
