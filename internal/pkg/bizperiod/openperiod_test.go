package bizperiod

import (
	"testing"
	"time"

	"nextorder--git/internal/pkg/dbtest"
)

// 本期没有期间行时，界面必须仍然看得到「当前开账期间」，并且能对它结账。
// 这条口径与 EnsureOpen「没有行 = 未结账」是同一条：否则新建账套的第一个月
// 后端允许写单据、页面却显示没有期间可用，第一期永远结不了账。

func TestOpenPeriodDefaultsToCurrentMonth(t *testing.T) {
	db := dbtest.Open(t)
	svc := New(db)
	ctx := t.Context()
	cur := Key(time.Now())

	got, err := svc.OpenPeriod(ctx, dbtest.TenantID)
	if err != nil {
		t.Fatalf("查开账期间失败: %v", err)
	}
	if got != cur {
		t.Errorf("空表时应回落到本期 %q，实际 %q", cur, got)
	}

	rows, err := svc.List(ctx, dbtest.TenantID)
	if err != nil {
		t.Fatalf("查期间列表失败: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("期间列表为空：界面没有任何可结账的行")
	}
	if rows[len(rows)-1].Period != cur || rows[len(rows)-1].Status != StatusOpen {
		t.Errorf("列表最后一行应是本期的未结账记录，实际 %+v（本期 %s）", rows[len(rows)-1], cur)
	}
}

func TestOpenPeriodStaysConsistentAfterClosingCurrent(t *testing.T) {
	db := dbtest.Open(t)
	svc := New(db)
	ctx := t.Context()
	cur := Key(time.Now())

	if err := svc.Close(ctx, dbtest.TenantID, cur, 7, "月结"); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	got, err := svc.OpenPeriod(ctx, dbtest.TenantID)
	if err != nil {
		t.Fatalf("查开账期间失败: %v", err)
	}
	if got != "" {
		t.Errorf("本期已结账且没有更早的未结账期间，开账期间应为空串，实际 %q", got)
	}

	rows, err := svc.List(ctx, dbtest.TenantID)
	if err != nil {
		t.Fatalf("查期间列表失败: %v", err)
	}
	open := 0
	for _, r := range rows {
		if r.Period == cur {
			if r.Status != StatusClosed {
				t.Errorf("本期应显示为已结账，实际 %s", r.Status)
			}
			open++
		}
	}
	if open != 1 {
		t.Errorf("本期在列表里出现了 %d 次（应恰好 1 次，不能既真实又补一条合成的）", open)
	}

	// 反结账后回到「本期开账」
	if err := svc.Reopen(ctx, dbtest.TenantID, cur); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	if got, _ := svc.OpenPeriod(ctx, dbtest.TenantID); got != cur {
		t.Errorf("反结账后开账期间应回到 %q，实际 %q", cur, got)
	}
}

func TestListMergesCurrentPeriodWithExistingRows(t *testing.T) {
	db := dbtest.Open(t)
	svc := New(db)
	ctx := t.Context()
	cur := Key(time.Now())
	prev := Key(time.Now().AddDate(0, -1, 0))

	if err := svc.Close(ctx, dbtest.TenantID, prev, 7, "上月月结"); err != nil {
		t.Fatalf("结账上月失败: %v", err)
	}
	rows, err := svc.List(ctx, dbtest.TenantID)
	if err != nil {
		t.Fatalf("查期间列表失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应有上月（已结账）+ 本期（未结账）两行，实际 %d 行: %+v", len(rows), rows)
	}
	if rows[0].Period != prev || rows[0].Status != StatusClosed {
		t.Errorf("第一行应是已结账的上月，实际 %+v", rows[0])
	}
	if rows[1].Period != cur || rows[1].Status != StatusOpen {
		t.Errorf("第二行应是未结账的本期，实际 %+v", rows[1])
	}
	if got, _ := svc.OpenPeriod(ctx, dbtest.TenantID); got != cur {
		t.Errorf("开账期间应是本期 %q，实际 %q", cur, got)
	}
}
