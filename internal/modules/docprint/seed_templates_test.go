package docprint

import (
	"testing"

	"nextorder--git/internal/pkg/dbtest"
)

func TestDefaultTemplatesValid(t *testing.T) {
	seen := map[string]bool{}
	for _, tpl := range defaultTemplates(1) {
		if seen[tpl.Code] {
			t.Fatalf("出厂模板 code 重复: %s", tpl.Code)
		}
		seen[tpl.Code] = true
		if _, err := tpl.Spec(); err != nil {
			t.Errorf("出厂模板 %s 不合法: %v", tpl.Code, err)
		}
	}
}

// TestSeedDefaultTemplatesIdempotent 每个启用租户各一份出厂模板；
// 重复启动不重复插，用户软删掉的也不会被重启复活。
func TestSeedDefaultTemplatesIdempotent(t *testing.T) {
	db := dbtest.Open(t)
	if err := db.Exec("CREATE TABLE IF NOT EXISTS sys_tenant (id BIGINT PRIMARY KEY, status VARCHAR(16) NOT NULL DEFAULT '1')").Error; err != nil {
		t.Fatalf("建 sys_tenant 脚手架失败: %v", err)
	}
	if err := db.Exec("INSERT INTO sys_tenant (id, status) VALUES (?, 'active')", dbtest.TenantID).Error; err != nil {
		t.Fatalf("插入租户失败: %v", err)
	}
	count := func() int64 {
		var n int64
		if err := db.Model(&PrintTemplate{}).Where("tenant_id = ?", dbtest.TenantID).Count(&n).Error; err != nil {
			t.Fatalf("数模板失败: %v", err)
		}
		return n
	}
	if err := seedDefaultTemplates(db); err != nil {
		t.Fatalf("首次种入失败: %v", err)
	}
	want := int64(len(defaultTemplates(int64(dbtest.TenantID))))
	if got := count(); got != want {
		t.Fatalf("首次种入应为 %d 条，实际 %d", want, got)
	}
	if err := seedDefaultTemplates(db); err != nil {
		t.Fatalf("重复种入失败: %v", err)
	}
	if got := count(); got != want {
		t.Fatalf("重复种入不应新增，实际 %d", got)
	}
	if err := db.Where("tenant_id = ? AND code = ?", dbtest.TenantID, "default-sales-order").Delete(&PrintTemplate{}).Error; err != nil {
		t.Fatalf("软删模板失败: %v", err)
	}
	if err := seedDefaultTemplates(db); err != nil {
		t.Fatalf("软删后再种入失败: %v", err)
	}
	if got := count(); got != want-1 {
		t.Fatalf("用户删掉的模板被复活了：实际可见 %d", got)
	}
	var all int64
	if err := db.Unscoped().Model(&PrintTemplate{}).Where("tenant_id = ?", dbtest.TenantID).Count(&all).Error; err != nil {
		t.Fatal(err)
	}
	if all != want {
		t.Fatalf("软删行应保留（不重复插），实际总行 %d", all)
	}
}

// TestSeedDefaultTemplatesIncludesPrimaryTenant 初始化出来的主租户只在 sys_user 里，
// 不在 sys_tenant；种子必须把它也算进来，否则主租户永远没有出厂模板。
func TestSeedDefaultTemplatesIncludesPrimaryTenant(t *testing.T) {
	db := dbtest.Open(t)
	if err := db.Exec("CREATE TABLE IF NOT EXISTS sys_user (id BIGINT PRIMARY KEY, tenant_id BIGINT NOT NULL DEFAULT 0)").Error; err != nil {
		t.Fatalf("建 sys_user 脚手架失败: %v", err)
	}
	if err := db.Exec("INSERT INTO sys_user (id, tenant_id) VALUES (1, 1)").Error; err != nil {
		t.Fatalf("插入主租户用户失败: %v", err)
	}
	if err := seedDefaultTemplates(db); err != nil {
		t.Fatalf("种入失败: %v", err)
	}
	var n int64
	if err := db.Model(&PrintTemplate{}).Where("tenant_id = ?", 1).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if want := int64(len(defaultTemplates(1))); n != want {
		t.Fatalf("主租户应种入 %d 条模板，实际 %d", want, n)
	}
}
