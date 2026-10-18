package bizdoc

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/internal/pkg/dbtest"
)

func TestPrefixCoversEveryDocType(t *testing.T) {
	// 这些类型都要出号；漏一个就会在运行时报「未知的单据类型」，
	// 而那通常是仓管在月台上点「确认入库」的时候。
	for _, dt := range []string{
		"sales_order", "sales_return", "purchase_order", "purchase_return",
		"purchase_in", "sales_out", "transfer", "other_in", "other_out",
		"loss", "gain", "opening", "stocktake", "bill", "payment",
	} {
		if _, ok := Prefix[dt]; !ok {
			t.Errorf("Prefix 少了 %s", dt)
		}
	}
}

func TestParseDay(t *testing.T) {
	day, err := ParseDay("SO20261019-0007")
	if err != nil {
		t.Fatalf("解析正常单号却报错: %v", err)
	}
	if day != "20261019" {
		t.Errorf("期望 20261019，实际 %s", day)
	}
	for _, bad := range []string{"", "SO-0001", "short"} {
		if _, err := ParseDay(bad); err == nil {
			t.Errorf("%q 应当解析失败却成功了", bad)
		}
	}
}

func TestNextRejectsUnknownDocType(t *testing.T) {
	s := New(nil) // 类型校验在碰数据库之前，所以 nil db 是安全的
	if _, err := s.Next(t.Context(), 1, "no_such_doc", time.Now()); err == nil {
		t.Fatal("未知单据类型必须报错")
	}
}

// TestNextIsConcurrentSafe 是真库并发闸：30 个 goroutine 同时取同一号段，
// 必须拿到 30 个互不相同的号，且表里 seq 正好走到 30。
// 这条断言直接对应方案里「多实例撞号」的风险，sqlmock 证不了它。
func TestNextIsConcurrentSafe(t *testing.T) {
	db := dbtest.Open(t)
	s := New(db)
	day := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)

	const n = 30
	codes := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], errs[i] = s.Next(t.Context(), dbtest.TenantID, "sales_order", day)
		}(i)
	}
	wg.Wait()

	seen := map[string]bool{}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 次取号失败: %v", i, err)
		}
		if seen[codes[i]] {
			t.Fatalf("并发取号撞了重复单号 %s（CAS 没起作用）", codes[i])
		}
		seen[codes[i]] = true
	}
	if len(seen) != n {
		t.Fatalf("期望 %d 个不同单号，实际 %d", n, len(seen))
	}

	var seq int64
	if err := db.Table("biz_doc_seq").
		Where("tenant_id = ? AND doc_type = ? AND day = ?", dbtest.TenantID, "sales_order", "20261103").
		Select("seq").Scan(&seq).Error; err != nil {
		t.Fatalf("查 seq 失败: %v", err)
	}
	if seq != n {
		t.Fatalf("取完 %d 个号后 seq 应为 %d，实际 %d（有号被跳过或重复计数）", n, n, seq)
	}

	// 号段按日期分段：换一天要从 0001 重新开始，否则日结单数不对
	other, err := s.Next(t.Context(), dbtest.TenantID, "sales_order", day.AddDate(0, 0, 1))
	if err != nil {
		t.Fatalf("跨天取号失败: %v", err)
	}
	if !strings.HasSuffix(other, "-0001") {
		t.Errorf("跨天应重新从 0001 开始，实际拿到 %s", other)
	}

	// 不同单据类型互不干扰
	first, err := s.Next(t.Context(), dbtest.TenantID, "purchase_order", day)
	if err != nil {
		t.Fatalf("采购单取号失败: %v", err)
	}
	if !strings.HasPrefix(first, "PO") {
		t.Errorf("采购单前缀应为 PO，实际 %s", first)
	}

	// 跨租户不能共享号段：另一个租户同一天取号应从 0001 开始
	otherTenant, err := s.Next(t.Context(), dbtest.TenantID+1, "sales_order", day)
	if err != nil {
		t.Fatalf("另一租户取号失败: %v", err)
	}
	if !strings.HasSuffix(otherTenant, "-0001") {
		t.Errorf("租户隔离失效：另一租户拿到了 %s（应从 0001 开始）", otherTenant)
	}
	t.Logf("样本单号: %s / %s / %s", codes[0], other, first)
}

// TestNextInTxRollbackKeepsSequenceDense 证明 NextInTx 的卖点是真的：
// 取号后回滚，号段不该被吃掉一格。业务上这对应「插单失败不留断号」，
// 也是财务要求当期单据号连续时唯一正确的用法。
func TestNextInTxRollbackKeepsSequenceDense(t *testing.T) {
	db := dbtest.Open(t)
	s := New(db)
	ctx := t.Context()
	day := time.Date(2026, 11, 7, 1, 0, 0, 0, time.UTC)

	// 先正常取一个
	first, err := s.NextInTx(db, ctx, dbtest.TenantID, "sales_out", day)
	if err != nil {
		t.Fatalf("取号失败: %v", err)
	}
	if !strings.HasSuffix(first, "-0001") {
		t.Fatalf("首个出库单号应以 -0001 结尾，实际 %s", first)
	}

	// 事务里取号后回滚。注意前缀来自 docType：sales_out 是 OUT，别照着 SO 断言。
	const rolled = "OUT20261107-0002"
	err = db.Transaction(func(tx *gorm.DB) error {
		code, e := s.NextInTx(tx, ctx, dbtest.TenantID, "sales_out", day)
		if e != nil {
			return e
		}
		if !strings.HasSuffix(code, "-0002") {
			t.Errorf("事务内取号期望 -0002，实际 %s", code)
		}
		return errors.New("故意回滚")
	})
	if err == nil {
		t.Fatal("事务应当因故意错误回滚")
	}

	// 回滚后重新取号，应当仍然拿到 -0002，说明那一格没被吃掉
	next, err := s.NextInTx(db, ctx, dbtest.TenantID, "sales_out", day)
	if err != nil {
		t.Fatalf("回滚后取号失败: %v", err)
	}
	if next != rolled {
		t.Errorf("回滚后应重新拿到 %s（号段不该留空洞），实际 %s", rolled, next)
	}

	// 对照：Next（自带事务）取号后即使后续失败，号也已经消耗掉了。
	// 这条断言把两种用法的差别钉在测试里，避免有人拿 Next 去满足「单据号连续」的要求。
	consumed, err := s.Next(ctx, dbtest.TenantID, "sales_out", day)
	if err != nil {
		t.Fatalf("Next 取号失败: %v", err)
	}
	if !strings.HasSuffix(consumed, "-0003") {
		t.Errorf("Next 应紧接 -0003，实际 %s", consumed)
	}
}
