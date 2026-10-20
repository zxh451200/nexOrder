package bizalerts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// sys_notice 是框架表，migrations/business 里没有它；提醒写的就是这张表，
// 所以夹具必须先跑框架的 notice 迁移，否则测的只是「表不存在」。
func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := dbtest.Open(t)
	path := filepath.Join(dbtest.RepoRoot(t), "migrations", "framework", dbtest.Engine(), "notice_001_init.sql")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读框架 notice 迁移失败: %v", err)
	}
	for _, stmt := range splitSQL(string(raw)) {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("执行框架 notice 迁移失败: %v\n%s", err, stmt)
		}
	}
	return db
}

func splitSQL(text string) []string {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	var out []string
	for _, s := range strings.Split(strings.Join(kept, "\n"), ";") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func mustID(t *testing.T) int64 {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	return int64(id)
}

func mkBatch(t *testing.T, db *gorm.DB, tenant int64, no string, qty int64, expire time.Time) {
	t.Helper()
	now := time.Now().UTC()
	row := map[string]any{
		"id": mustID(t), "tenant_id": tenant, "goods_id": 1, "batch_no": no,
		"prod_date":   expire.AddDate(0, -6, 0).Format("2006-01-02"),
		"expire_date": expire.Format("2006-01-02"), "qty_milli": qty,
		"src_doc_type": "", "src_doc_id": 0, "remark": "",
		"created_at": now, "updated_at": now,
	}
	if err := db.Table("biz_batch").Create(row).Error; err != nil {
		t.Fatalf("插入批次失败: %v", err)
	}
}

func mkBill(t *testing.T, db *gorm.DB, tenant int64, code, due string, amount, settled int64, status string) {
	t.Helper()
	now := time.Now().UTC()
	row := map[string]any{
		"id": mustID(t), "tenant_id": tenant, "code": code, "doc_date": "2026-01-10", "status": status,
		"owner_id": 0, "dept_id": 0, "period": "2026-01", "origin_doc_type": "", "origin_doc_id": 0,
		"total_qty_milli": 0, "total_amount_cent": amount, "partner_id": 0, "direction": "receivable",
		"due_date": due, "currency": "CNY", "amount_cent": amount, "settled_cent": settled,
		"is_opening": false, "remark": "", "created_at": now, "updated_at": now, "deleted_at": nil,
	}
	if err := db.Table("biz_bill").Create(row).Error; err != nil {
		t.Fatalf("插入账单失败: %v", err)
	}
}

func noticeCount(t *testing.T, db *gorm.DB, tenant int64) int64 {
	t.Helper()
	var n int64
	if err := db.Raw("SELECT COUNT(*) FROM sys_notice WHERE tenant_id = ?", tenant).Scan(&n).Error; err != nil {
		t.Fatalf("查通知失败: %v", err)
	}
	return n
}

// 临期扫描：只算「有库存 + 30 天内到期」的批次；同一天重复扫描只留一条通知。
func TestScanExpiryDedupesWithinTheDay(t *testing.T) {
	db := openDB(t)
	svc := NewService(db)
	ctx := context.Background()
	tid := int64(dbtest.TenantID)
	now := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)

	mkBatch(t, db, tid, "B-SOON", 5000, now.AddDate(0, 0, 10))
	mkBatch(t, db, tid, "B-FAR", 5000, now.AddDate(0, 0, 90))
	mkBatch(t, db, tid, "B-EMPTY", 0, now.AddDate(0, 0, 3)) // 零库存不算临期

	created, err := svc.scanExpiry(ctx, tid, now)
	if err != nil || !created {
		t.Fatalf("第一次扫描应写入通知: created=%v err=%v", created, err)
	}
	var content string
	if err := db.Raw("SELECT content FROM sys_notice WHERE tenant_id = ?", tid).Scan(&content).Error; err != nil {
		t.Fatalf("读通知失败: %v", err)
	}
	if !strings.Contains(content, "共 1 个批次") {
		t.Errorf("通知内容应只统计 1 个临期批次，实际: %s", content)
	}

	created, err = svc.scanExpiry(ctx, tid, now.Add(2*time.Hour))
	if err != nil || created {
		t.Fatalf("同一天第二次扫描不应重复写通知: created=%v err=%v", created, err)
	}
	if n := noticeCount(t, db, tid); n != 1 {
		t.Errorf("通知数=%d，期望 1", n)
	}

	// 第二天是新的提醒；标题带日期，历史通知保留
	if created, err = svc.scanExpiry(ctx, tid, now.AddDate(0, 0, 1)); err != nil || !created {
		t.Fatalf("次日应写新通知: created=%v err=%v", created, err)
	}
	if n := noticeCount(t, db, tid); n != 2 {
		t.Errorf("跨天通知数=%d，期望 2", n)
	}
}

// 账期扫描：只算「已生效 + 未结清 + 已过到期日」的账单，金额按分汇总成元。
func TestScanAgingOnlyCountsOpenOverdue(t *testing.T) {
	db := openDB(t)
	svc := NewService(db)
	ctx := context.Background()
	tid := int64(dbtest.TenantID)
	now := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)

	mkBill(t, db, tid, "B-OVERDUE", "2026-10-01", 12345, 0, "approved")
	mkBill(t, db, tid, "B-SETTLED", "2026-10-01", 50000, 50000, "approved") // 已结清，不算
	mkBill(t, db, tid, "B-FUTURE", "2026-12-01", 9900, 0, "approved")       // 未到期，不算
	mkBill(t, db, tid, "B-DRAFT", "2026-10-01", 7700, 0, "draft")           // 未生效，不算

	created, err := svc.scanAging(ctx, tid, now)
	if err != nil || !created {
		t.Fatalf("应写逾期通知: created=%v err=%v", created, err)
	}
	var content string
	if err := db.Raw("SELECT content FROM sys_notice WHERE tenant_id = ?", tid).Scan(&content).Error; err != nil {
		t.Fatalf("读通知失败: %v", err)
	}
	if !strings.Contains(content, "共 1 张账单") || !strings.Contains(content, "123.45") {
		t.Errorf("逾期通知应只统计 1 张、余额 123.45 元，实际: %s", content)
	}
	if created, err = svc.scanAging(ctx, tid, now); err != nil || created {
		t.Fatalf("同日重复扫描不应再写: created=%v err=%v", created, err)
	}
}

func TestScanWritesNothingWithoutData(t *testing.T) {
	db := openDB(t)
	svc := NewService(db)
	now := time.Now().UTC()
	for _, scan := range []func(context.Context, int64, time.Time) (bool, error){svc.scanExpiry, svc.scanAging, svc.scanStock} {
		created, err := scan(context.Background(), int64(dbtest.TenantID), now)
		if err != nil || created {
			t.Fatalf("空库不应写通知: created=%v err=%v", created, err)
		}
	}
	if n := noticeCount(t, db, int64(dbtest.TenantID)); n != 0 {
		t.Errorf("空库通知数=%d，期望 0", n)
	}
}

func TestTenantsListsBusinessTenants(t *testing.T) {
	db := openDB(t)
	svc := NewService(db)
	now := time.Now().UTC()
	mkBatch(t, db, int64(dbtest.TenantID), "B-T", 1000, now.AddDate(0, 0, 5))

	got, err := svc.Tenants(context.Background())
	if err != nil {
		t.Fatalf("取租户失败: %v", err)
	}
	found := false
	for _, id := range got {
		if id == int64(dbtest.TenantID) {
			found = true
		}
	}
	if !found {
		t.Errorf("租户列表应包含有库存数据的租户，实际 %v", got)
	}
}

func TestScanRejectsPayloadWithoutTenant(t *testing.T) {
	svc := NewService(nil)
	if err := svc.ScanExpiry(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("缺少 tenantId 的载荷应被拒绝")
	}
	if err := svc.ScanAging(context.Background(), []byte(`not-json`)); err == nil {
		t.Fatal("非法 JSON 应被拒绝")
	}
}

func mkGoods(t *testing.T, db *gorm.DB, tenant int64, code string, safety int64) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": tenant, "code": code, "name": code, "unit": "pcs",
		"cost_method": "fifo", "shelf_life_days": 0, "safety_stock_milli": safety, "status": "1",
		"created_at": now, "updated_at": now,
	}
	if err := db.Table("biz_goods").Create(row).Error; err != nil {
		t.Fatalf("插入商品失败: %v", err)
	}
	return id
}

func mkStockRow(t *testing.T, db *gorm.DB, tenant int64, goods idgen.ID, qty int64) {
	t.Helper()
	now := time.Now().UTC()
	row := map[string]any{
		"id": mustID(t), "tenant_id": tenant, "goods_id": int64(goods), "warehouse_id": 1,
		"batch_id": 0, "qty_milli": qty, "avg_unit_cost_micro": 0,
		"created_at": now, "updated_at": now,
	}
	if err := db.Table("biz_stock").Create(row).Error; err != nil {
		t.Fatalf("插入库存失败: %v", err)
	}
}

// 安全库存：低于下限（含完全没有库存行）的商品要报警，达到下限的、阈值为 0 的不报；
// 同一天只留一条通知。
func TestScanStockCountsGoodsBelowSafety(t *testing.T) {
	db := openDB(t)
	svc := NewService(db)
	ctx := context.Background()
	tid := int64(dbtest.TenantID)
	now := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)

	mkGoods(t, db, tid, "G-LOW", 5000) // 没有任何库存行 → 低于下限
	okGoods := mkGoods(t, db, tid, "G-OK", 1000)
	mkStockRow(t, db, tid, okGoods, 2000) // 2.000 >= 1.000 → 不报
	mkGoods(t, db, tid, "G-NO-SAFETY", 0)

	created, err := svc.scanStock(ctx, tid, now)
	if err != nil || !created {
		t.Fatalf("应写安全库存通知: created=%v err=%v", created, err)
	}
	var content string
	if err := db.Raw("SELECT content FROM sys_notice WHERE tenant_id = ?", tid).Scan(&content).Error; err != nil {
		t.Fatalf("读通知失败: %v", err)
	}
	if !strings.Contains(content, "有 1 个商品") {
		t.Errorf("应只统计 1 个低于下限的商品，实际: %s", content)
	}
	if created, err = svc.scanStock(ctx, tid, now); err != nil || created {
		t.Fatalf("同日重复扫描不应再写: created=%v err=%v", created, err)
	}
	if n := noticeCount(t, db, tid); n != 1 {
		t.Errorf("通知数=%d，期望 1", n)
	}
}
