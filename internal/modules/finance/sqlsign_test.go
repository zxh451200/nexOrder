package finance

import (
	"testing"
	"time"

	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
)

// TestUnsettledSQLAgreesWithGoSigns 把「未核销余额」的两份实现钉在一起：
// SQL 侧用 CASE WHEN direction IN (预收, 预付) 取反，Go 侧（对账单的发生额与余额）用 billDelta 逐行累加。
//
// 为什么要专门比一次：这两个算法读的是同一份方向常量，但写在不同语言里。
// 一旦分叉（比如新增了第五个方向却只改了 Go 侧），界面上就会同时出现两个「未核销余额」，
// 而这种分叉只有在真库上跑出来才看得见。
func TestUnsettledSQLAgreesWithGoSigns(t *testing.T) {
	f := newFixture(t)
	partner := f.mkPartner(t, "P-SIGN", 0)

	for _, family := range []string{"recv", "pay"} {
		dirs := familyDirections(family)
		if len(dirs) == 0 {
			t.Fatalf("族 %s 没有方向，测试载体失效", family)
		}
		for i, d := range dirs {
			f.mkBill(t, partner, d, int64(70000+i*1000), day(2026, time.March, 3))
		}

		var rows []Bill
		err := f.db.WithContext(f.ctx).
			Where("tenant_id = ? AND partner_id = ? AND direction IN ? AND status IN ?",
				dbtest.TenantID, int64(partner), dirs, docflow.EffectiveStatuses).
			Find(&rows).Error
		if err != nil {
			t.Fatalf("读账单失败: %v", err)
		}
		if len(rows) == 0 {
			t.Fatalf("族 %s 一条账单都没落到库里：夹具没写入，后面的对账断言是空的", family)
		}

		want := int64(0)
		for _, r := range rows {
			want += billDelta(r.Direction, r.AmountCent-r.SettledCent)
		}
		got, err := f.svc.unsettledByPartner(f.ctx, partner, dirs, f.ac.Scope)
		if err != nil {
			t.Fatalf("SQL 侧未核销余额查询失败: %v", err)
		}
		if got != want {
			t.Errorf("族 %s：SQL 口径=%d，Go 口径=%d —— 两边对「反向占用」的判定分叉了", family, got, want)
		}
	}
}

// TestFamilyOfCoversEveryDirection 归侧函数必须给每个合法方向一个答案：
// 返回空串的方向不会进任何一张往来表，等于从报表里凭空消失。
func TestFamilyOfCoversEveryDirection(t *testing.T) {
	for d := range directions {
		if fam := familyOf(d); fam != "recv" && fam != "pay" {
			t.Errorf("方向 %q 归侧结果为空串（familyOf=%q），它会从账龄与对账单里消失", d, fam)
		}
	}
	if fam := familyOf("nonsense"); fam != "" {
		t.Errorf("非法方向竟然归到了 %q 侧", fam)
	}
}
