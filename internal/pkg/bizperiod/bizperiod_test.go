package bizperiod

import (
	"errors"
	"testing"
	"time"

	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
)

var docDate = time.Date(2026, 11, 5, 2, 0, 0, 0, time.UTC)

func TestKey(t *testing.T) {
	if got := Key(docDate); got != "2026-11" {
		t.Errorf("Key 期望 2026-11，实际 %s", got)
	}
}

func TestValidPeriodRejectsGarbage(t *testing.T) {
	s := New(nil)
	for _, bad := range []string{"", "2026-11-05", "112026", "2026/11"} {
		if err := s.Close(t.Context(), dbtest.TenantID, bad, 1, ""); err == nil {
			t.Errorf("期间 %q 应当被拒却放行", bad)
		}
	}
}

// TestClosedPeriodBlocksWrites 是方案点名的验收项：已关期间的单据写入必须被拒。
// 这里连 docflow 一起验，因为真正的拦截点是状态机入口，不是页面按钮——
// 只挡前端按钮的话，异步任务和一个 curl 就能改已封账的数据。
func TestClosedPeriodBlocksWrites(t *testing.T) {
	db := dbtest.Open(t)
	svc := New(db)
	ctx := t.Context()

	// 没有期间行时按未结账放行：新账套第一个月还没有任何 biz_period 记录，
	// 这时候拒绝会把系统锁死在自己门外。
	if err := svc.EnsureOpen(ctx, dbtest.TenantID, docDate); err != nil {
		t.Fatalf("期间不存在时应放行，实际被拒: %v", err)
	}

	if err := svc.Close(ctx, dbtest.TenantID, Key(docDate), 7, "月结"); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	err := svc.EnsureOpen(ctx, dbtest.TenantID, docDate)
	if err == nil {
		t.Fatal("已结账期间竟然放行写入")
	}
	var respErr *response.Error
	if !errors.As(err, &respErr) || respErr.Status != 403 {
		t.Fatalf("结账拦截应返回 403，实际 %T %v", err, err)
	}

	// 相邻未结账期间不受影响
	if err := svc.EnsureOpen(ctx, dbtest.TenantID, docDate.AddDate(0, 1, 0)); err != nil {
		t.Fatalf("下个月不该被这个期间拦住: %v", err)
	}

	// 反结账后放行
	if err := svc.Reopen(ctx, dbtest.TenantID, Key(docDate)); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	if err := svc.EnsureOpen(ctx, dbtest.TenantID, docDate); err != nil {
		t.Fatalf("反结账后应放行，实际 %v", err)
	}

	// 再反结账一次必须报冲突：已经开了，不该静默成功
	if err := svc.Reopen(ctx, dbtest.TenantID, Key(docDate)); err == nil {
		t.Fatal("对未结账期间反结账应报冲突")
	}

	// 幂等：重复结账不报错
	if err := svc.Close(ctx, dbtest.TenantID, Key(docDate), 7, ""); err != nil {
		t.Fatalf("重复结账应幂等，实际 %v", err)
	}
	if err := svc.Close(ctx, dbtest.TenantID, Key(docDate), 7, ""); err != nil {
		t.Fatalf("第三次结账仍应幂等，实际 %v", err)
	}
}

// TestDocflowRespectsPeriodGuard 验证结账闸确实挂在状态机入口上。
// 用一个嵌了 TenantModel 的假单据表做不到（表不存在），这里直接验 Guard 组合本身：
// Apply 传 bizperiod 作为 Guard 时，非法状态转移要在碰数据库之前就被拒。
func TestDocflowRespectsPeriodGuard(t *testing.T) {
	db := dbtest.Open(t)
	svc := New(db)
	ctx := t.Context()
	if err := svc.Close(ctx, dbtest.TenantID, "2026-12", 7, ""); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	// 状态不合法 -> 409，且在 Guard 之前就被挡下
	_, err := docflow.Apply(ctx, db, svc, &docStub{}, 1, "voided", docflow.ActionApprove,
		docflow.Options{TenantID: dbtest.TenantID, DocDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
	var respErr *response.Error
	if !errors.As(err, &respErr) || respErr.Status != 409 {
		t.Fatalf("非法转移应 409，实际 %T %v", err, err)
	}
	// 状态合法但期间已结 -> 403
	_, err = docflow.Apply(ctx, db, svc, &docStub{}, 1, "draft", docflow.ActionSubmit,
		docflow.Options{TenantID: dbtest.TenantID, DocDate: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
	if !errors.As(err, &respErr) || respErr.Status != 403 {
		t.Fatalf("已结账期间应 403，实际 %T %v", err, err)
	}
}

// docStub 只为借用基座的租户过滤；表本身用 biz_period 不存在的 id，
// 上面两条断言都不会走到 UPDATE，所以不需要真表。
type docStub struct{ ID int64 }

func (docStub) TableName() string { return "biz_period" }
