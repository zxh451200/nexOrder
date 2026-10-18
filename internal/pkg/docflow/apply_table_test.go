package docflow_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
)

// 这张表由泳道之外的我使用：只借用 biz_sales 这个**表**（结构已冻结），
// 不 import sales 模块的任何代码，所以不会和写 sales 包的泳道冲突。
const table = "biz_sales"

func seedRow(t *testing.T, exec func(string, ...any) error, id int64, status string) {
	t.Helper()
	if err := exec(
		"INSERT INTO biz_sales (id, tenant_id, code, doc_date, status, total_amount_cent, created_at, updated_at) VALUES (?,?,?,?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
		id, dbtest.TenantID, "SO-SEED", "2026-11-12", status, 1500000,
	); err != nil {
		t.Fatalf("预置单据失败: %v", err)
	}
}

// TestApplyOnTableTransitions 覆盖审批链唯一依赖的入口。
// 它是裸 SQL 路径：没有 TenantModel 帮忙过滤租户，也不经过任何模块的代码，
// 所以「租户条件是否真的带上」「并发下是否只有一个赢」这两件事必须在这一层证明。
func TestApplyOnTableTransitions(t *testing.T) {
	db := dbtest.Open(t)
	ctx := t.Context()
	tenant := int64(dbtest.TenantID)
	docDate := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)

	exec := func(sql string, args ...any) error { return db.Exec(sql, args...).Error }
	statusOf := func(id int64) string {
		var s string
		if err := db.Table(table).Where("id = ? AND tenant_id = ?", id, tenant).Select("status").Scan(&s).Error; err != nil {
			t.Fatalf("读状态失败: %v", err)
		}
		return s
	}

	// 1) 正常推进：draft --submit--> submitted
	seedRow(t, exec, 1, docflow.StatusDraft)
	to, err := docflow.ApplyOnTable(ctx, db, nil, table, 1, docflow.StatusDraft, docflow.ActionSubmit,
		docflow.Options{TenantID: tenant, DocDate: docDate})
	if err != nil {
		t.Fatalf("合法转移被拒: %v", err)
	}
	if to != docflow.StatusSubmitted {
		t.Fatalf("目标状态期望 %s，实际 %s", docflow.StatusSubmitted, to)
	}
	if got := statusOf(1); got != docflow.StatusSubmitted {
		t.Fatalf("库里状态期望 %s，实际 %s", docflow.StatusSubmitted, got)
	}

	// 2) 传入的 from 与库里不一致必须拒：这是「别人已经改过状态」的情形，
	//    不拦住的话，两个人各自审核会把结果互相覆盖。
	_, err = docflow.ApplyOnTable(ctx, db, nil, table, 1, docflow.StatusDraft, docflow.ActionApprove,
		docflow.Options{TenantID: tenant, DocDate: docDate})
	var re *response.Error
	if !errors.As(err, &re) || re.Status != 409 {
		t.Fatalf("from 不一致应 409，实际 %T %v", err, err)
	}

	// 3) 租户必须显式带上：TenantID=0 不允许静默跨租户改数据
	_, err = docflow.ApplyOnTable(ctx, db, nil, table, 1, docflow.StatusSubmitted, docflow.ActionApprove,
		docflow.Options{TenantID: 0, DocDate: docDate})
	if err == nil {
		t.Fatal("TenantID=0 竟被放行——裸 SQL 路径没有基座帮忙过滤租户，这里必须自己拦")
	}

	// 4) 别人的租户改不到这行：显式带一个不存在的租户，RowsAffected==0 要被当成冲突
	_, err = docflow.ApplyOnTable(ctx, db, nil, table, 1, docflow.StatusSubmitted, docflow.ActionApprove,
		docflow.Options{TenantID: tenant + 555, DocDate: docDate})
	if !errors.As(err, &re) || re.Status != 409 {
		t.Fatalf("跨租户应当拿不到这行（409），实际 %T %v", err, err)
	}
	if got := statusOf(1); got != docflow.StatusSubmitted {
		t.Fatalf("跨租户尝试不该改动数据，实际状态 %s", got)
	}

	// 5) 结账期间闸真的挂在这个入口上：先结账，再试合法转移
	period := bizperiod.New(db)
	if err := period.Close(ctx, tenant, bizperiod.Key(docDate), 9, "月结"); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	_, err = docflow.ApplyOnTable(ctx, db, period, table, 1, docflow.StatusSubmitted, docflow.ActionApprove,
		docflow.Options{TenantID: tenant, DocDate: docDate})
	if !errors.As(err, &re) || re.Status != 403 {
		t.Fatalf("已结账期间应 403，实际 %T %v", err, err)
	}
	if got := statusOf(1); got != docflow.StatusSubmitted {
		t.Fatalf("被结账闸拦下时不应改动状态，实际 %s", got)
	}
	if err := period.Reopen(ctx, tenant, bizperiod.Key(docDate)); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	if _, err := docflow.ApplyOnTable(ctx, db, period, table, 1, docflow.StatusSubmitted, docflow.ActionApprove,
		docflow.Options{TenantID: tenant, DocDate: docDate}); err != nil {
		t.Fatalf("反结账后应放行，实际 %v", err)
	}
	if got := statusOf(1); got != docflow.StatusApproved {
		t.Fatalf("反结账后推进应到 approved，实际 %s", got)
	}

	// 6) 并发控制。这里刻意让两个**不同**动作同时抢同一张单，而不是十个相同动作：
	//    相同动作下，MySQL 的 UPDATE 对「值没变」的行返回 RowsAffected=0，
	//    摘掉 status 守卫测试照样绿——那是数据库副作用替我兜住了，不是守卫在起作用（实测复现过）。
	//    approve→approved 与 reject→rejected 目标不同，两个都成功就一定说明守卫没了。
	seedRow(t, exec, 2, docflow.StatusSubmitted)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, conflict := 0, 0
	var winner string
	attempts := []struct {
		action docflow.Action
		want   string
	}{{docflow.ActionApprove, docflow.StatusApproved}, {docflow.ActionReject, docflow.StatusRejected}}
	for _, a := range attempts {
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func(act docflow.Action, want string) {
				defer wg.Done()
				to, e := docflow.ApplyOnTable(ctx, db, nil, table, 2, docflow.StatusSubmitted, act,
					docflow.Options{TenantID: tenant, DocDate: docDate})
				// 错误变量必须局部：并发里共享一个 *response.Error 做 errors.As 是数据竞争
				var ce *response.Error
				mu.Lock()
				defer mu.Unlock()
				switch {
				case e == nil:
					ok++
					if winner == "" {
						winner = to
					}
					if to != want {
						t.Errorf("%s 的目标状态期望 %s，实际 %s", act, want, to)
					}
				case errors.As(e, &ce) && ce.Status == 409:
					conflict++
				default:
					t.Errorf("并发审核出现预期外的错误: %T %v", e, e)
				}
			}(a.action, a.want)
		}
	}
	wg.Wait()
	if ok != 1 {
		t.Errorf("审核与驳回同时抢一张单，应恰好 1 个成功，实际 %d 个——status 守卫失效，两个审核人会互相覆盖", ok)
	}
	if ok+conflict != 10 {
		t.Errorf("10 次尝试应全部有明确结果，实际 成功%d + 冲突%d", ok, conflict)
	}
	if got := statusOf(2); got != winner {
		t.Fatalf("库里终态 %s 与成功者写下的 %s 不一致", got, winner)
	}
	if got := statusOf(2); got == docflow.StatusSubmitted {
		t.Fatal("抢赢的一方没把状态写进去")
	}

	// 7) 非法动作组合在碰库之前就该被拒
	seedRow(t, exec, 3, docflow.StatusVoided)
	if _, err := docflow.ApplyOnTable(ctx, db, nil, table, 3, docflow.StatusVoided, docflow.ActionApprove,
		docflow.Options{TenantID: tenant, DocDate: docDate}); err == nil {
		t.Fatal("已作废单据的审核动作应被矩阵拒绝")
	}
	if got := statusOf(3); got != docflow.StatusVoided {
		t.Fatalf("非法动作不应改动数据，实际 %s", got)
	}
}
