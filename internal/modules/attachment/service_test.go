package attachment

import (
	"context"
	"testing"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// TestAttachmentLifecycle 覆盖：建单归属快照、幂等挂载、列表、数据范围裁剪、软删除。
func TestAttachmentLifecycle(t *testing.T) {
	db := dbtest.Open(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	docID := idgen.ID(700001)
	const owner, dept = idgen.ID(8001), int64(9001)
	now := time.Now()
	dbtest.EnsureSysUser(t, db, int64(owner))
	if err := db.Exec(`INSERT INTO biz_sales (id, tenant_id, code, doc_date, status, owner_id, dept_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		int64(docID), dbtest.TenantID, "SO-ATT-1", "2026-10-21", "draft", int64(owner), dept, now, now).Error; err != nil {
		t.Fatalf("插入测试单据失败: %v", err)
	}

	svc := NewService(db)
	all := &datascope.Scope{All: true, UserID: owner}
	v, err := svc.Create(ctx, owner, all, Form{
		DocType: "sales", DocID: docID, FileID: "f-1", Name: "合同.pdf",
		URL: "/api/v1/files/f-1", Size: 1024, Mime: "application/pdf",
	})
	if err != nil {
		t.Fatalf("挂附件失败: %v", err)
	}
	if v.ID == 0 || v.DocID != docID {
		t.Fatalf("返回的附件不完整: %+v", v)
	}

	// 同一文件重复提交是幂等的。
	again, err := svc.Create(ctx, owner, all, Form{
		DocType: "sales", DocID: docID, FileID: "f-1", Name: "合同.pdf",
		URL: "/api/v1/files/f-1", Size: 1024, Mime: "application/pdf",
	})
	if err != nil {
		t.Fatalf("重复挂载应幂等: %v", err)
	}
	if again.ID != v.ID {
		t.Fatalf("重复挂载产生了新记录: %d != %d", again.ID, v.ID)
	}

	list, err := svc.List(ctx, ListQuery{DocType: "sales", DocID: docID}, all)
	if err != nil || len(list) != 1 {
		t.Fatalf("列表应只有 1 条, got %d err=%v", len(list), err)
	}

	// 仅本人范围：负责人可见，别人不可见也不能挂。
	self := &datascope.Scope{UserID: owner}
	if got, err := svc.List(ctx, ListQuery{DocType: "sales", DocID: docID}, self); err != nil || len(got) != 1 {
		t.Fatalf("负责人应可见自己的附件, got %d err=%v", len(got), err)
	}
	other := &datascope.Scope{UserID: idgen.ID(9999)}
	if got, err := svc.List(ctx, ListQuery{DocType: "sales", DocID: docID}, other); err != nil || len(got) != 0 {
		t.Fatalf("范围外用户不应看到附件, got %d err=%v", len(got), err)
	}
	if _, err := svc.Create(ctx, idgen.ID(9999), other, Form{
		DocType: "sales", DocID: docID, FileID: "f-2", Name: "x.pdf", URL: "/api/v1/files/f-2", Size: 1,
	}); err == nil {
		t.Fatal("范围外用户挂附件应被拒绝")
	}
	// 部门范围能看见本部门负责人的单据附件。
	if got, err := svc.List(ctx, ListQuery{DocType: "sales", DocID: docID}, &datascope.Scope{UserID: idgen.ID(9999), Depts: []int64{dept}}); err != nil || len(got) != 1 {
		t.Fatalf("部门范围应可见, got %d err=%v", len(got), err)
	}

	if _, err := svc.List(ctx, ListQuery{DocType: "unknown", DocID: docID}, all); err == nil {
		t.Fatal("未知单据类型应报错")
	}
	if _, err := svc.Create(ctx, owner, all, Form{
		DocType: "sales", DocID: docID, FileID: "f-3", Name: "x.pdf", URL: "javascript:alert(1)", Size: 1,
	}); err == nil {
		t.Fatal("javascript: 地址应被拒绝")
	}
	if _, err := svc.Create(ctx, owner, all, Form{
		DocType: "sales", DocID: idgen.ID(700999), FileID: "f-4", Name: "x.pdf", URL: "/api/v1/files/f-4", Size: 1,
	}); err == nil {
		t.Fatal("不存在的单据应被拒绝")
	}
	if err := svc.Delete(ctx, v.ID, other); err == nil {
		t.Fatal("范围外用户删除附件应被拒绝")
	}
	if err := svc.Delete(ctx, v.ID, self); err != nil {
		t.Fatalf("删除附件失败: %v", err)
	}
	if got, err := svc.List(ctx, ListQuery{DocType: "sales", DocID: docID}, all); err != nil || len(got) != 0 {
		t.Fatalf("删除后列表应为空, got %d err=%v", len(got), err)
	}
}

func TestSafeFileURL(t *testing.T) {
	cases := map[string]bool{
		"/api/v1/files/abc":        true,
		"https://cdn.example/x":    true,
		"http://example/x":         true,
		"javascript:alert(1)":      false,
		"data:text/html;base64,AA": false,
		"//evil.example/x":         false,
		"ftp://example/x":          false,
		"/":                        true,
	}
	for in, want := range cases {
		if got := safeFileURL(in); got != want {
			t.Errorf("safeFileURL(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestDocTablesMatchSchema 白名单里的每张单据表都必须真实存在且带 owner_id/dept_id：
// 拼错表名或换了归属列名时，挂附件会在运行期才 500，这里提前在两种引擎上拦住。
func TestDocTablesMatchSchema(t *testing.T) {
	db := dbtest.Open(t)
	for docType, table := range docTables {
		var rows []map[string]any
		if err := db.Table(table).Select("owner_id, dept_id").Limit(1).Find(&rows).Error; err != nil {
			t.Errorf("docType=%s 指向的表 %s 不可用（缺表或缺归属列）: %v", docType, table, err)
		}
	}
}
