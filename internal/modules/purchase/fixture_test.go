package purchase

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/pkg/idgen"
)

// 真库测试的公共夹具。
//
// 为什么必须真库：金额重算、超退拒绝、结账拦截、明细差异同步这几条断言全部落在
// 「事务 + 条件更新 + 唯一索引」上，sqlmock 只匹配 SQL 文本、从不执行，一条都证不了。
// 没有 DSN 时 dbtest.Open 会 Skip，Skip 不等于通过。

const (
	supplierID  = idgen.ID(991001)
	warehouseID = idgen.ID(992001)
	goodsID     = idgen.ID(993001)
	goodsID2    = idgen.ID(993002)
	meID        = idgen.ID(994001) // 操作者
	teammateID  = idgen.ID(994002) // 同部门同事
	outsiderID  = idgen.ID(994003) // 别的部门
	deptMy      = idgen.ID(995001)
	deptOther   = idgen.ID(995002)
	testDocDate = "2026-03-10"
)

var testTenantID = idgen.ID(dbtest.TenantID)

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

// splitStatements 去掉 "--" 注释行并按分号切句（与 dbtest 内部同一套规则，
// 这里只用到框架 DDL 里没有存储过程、没有字符串分号这个前提）。
func splitStatements(sql string) []string {
	var kept []string
	for _, line := range strings.Split(sql, "\n") {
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

// loadFrameworkTable 执行框架的某个建表文件。
//
// 为什么要：dbtest 只跑 migrations/business，sys_user 是框架区的表，不在里面。
// 本模块要读 sys_user（负责人昵称、部门归属、数据范围子查询），
// 与其在测试里手抄一份「精简版 sys_user」（列名抄错了测试照样绿），
// 不如直接吃框架 DDL：列名一旦对不上，测试立刻炸。
func loadFrameworkTable(t *testing.T, db *gorm.DB, name string) {
	t.Helper()
	path := filepath.Join(dbtest.RepoRoot(t), "migrations", "framework", dbtest.Engine(), name+".sql")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读框架 DDL %s 失败: %v", path, err)
	}
	for i, st := range splitStatements(string(raw)) {
		if err := db.Exec(st).Error; err != nil {
			t.Fatalf("框架 DDL %s 第 %d 条失败: %v\n%s", name, i+1, err, st)
		}
	}
}

type fixture struct {
	t   *testing.T
	db  *gorm.DB
	ctx context.Context
	svc *Service
}

func setup(t *testing.T) *fixture {
	t.Helper()
	db := dbtest.Open(t)
	loadFrameworkTable(t, db, "system_user")
	f := &fixture{t: t, db: db, ctx: tenant.With(context.Background(), testTenantID), svc: NewService(db)}
	f.seedMaster()
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if err := f.db.WithContext(f.ctx).Exec(sql, args...).Error; err != nil {
		f.t.Fatalf("夹具写入失败: %v", err)
	}
}

// seedMaster 造主数据：一个供应商、两个仓库、两个商品、三个用户（两个同部门、一个外部门）。
// 列名以 migrations/business 的 DDL 为准；NOT NULL 无默认值的列必须全给。
func (f *fixture) seedMaster() {
	n := now()
	f.exec(`INSERT INTO biz_partner (id, tenant_id, code, name, roles, contact, phone, tax_no, credit_code, term_days, status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		int64(supplierID), int64(testTenantID), "C001", "Alpha Supplier", "supplier", "", "", "", "", 30, "1", n, n)
	f.exec(`INSERT INTO biz_warehouse (id, tenant_id, code, name, manager_id, address, status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		int64(warehouseID), int64(testTenantID), "W001", "Main Warehouse", 0, "", "1", n, n)
	for _, g := range []struct {
		id   idgen.ID
		code string
		name string
	}{{goodsID, "G001", "Widget"}, {goodsID2, "G002", "Gadget"}} {
		f.exec(`INSERT INTO biz_goods (id, tenant_id, code, name, spec, bar_code, unit, category_id, cost_method, shelf_life_days, status, remark, image, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			int64(g.id), int64(testTenantID), g.code, g.name, "", "", "pcs", 0, "moving_avg", 0, "1", "", "[]", n, n)
	}
	for _, u := range []struct {
		id     idgen.ID
		name   string
		deptID idgen.ID
	}{{meID, "Me", deptMy}, {teammateID, "Teammate", deptMy}, {outsiderID, "Outsider", deptOther}} {
		f.exec(`INSERT INTO sys_user (id, tenant_id, username, password, nickname, avatar, phone, email, gender,
				dept_id, status, province, city, district, remark, is_super, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			int64(u.id), int64(testTenantID), strings.ToLower(u.name), "", u.name, "", "", "", "0",
			int64(u.deptID), "1", "", "", "", "", true, n, n)
	}
}

func (f *fixture) actor() Actor {
	return Actor{UserID: meID, TenantID: testTenantID, Username: "me"}
}

// all 是「不受数据范围限制」的等价物（超管 / 范围=全部）。
func all() *datascope.Scope { return &datascope.Scope{All: true, UserID: meID} }

func (f *fixture) item(id idgen.ID, goods idgen.ID, qty, price, discount, taxRate int64) ItemForm {
	return ItemForm{ID: id, GoodsID: goods, UOM: "pcs", QtyMilli: qty,
		UnitPriceMicro: price, DiscountCent: discount, TaxRateMicro: taxRate}
}

func (f *fixture) form(items ...ItemForm) Form {
	dd := testDocDate
	return Form{DocDate: &dd, SupplierID: supplierID, WarehouseID: warehouseID, OwnerID: meID, Items: items}
}

// save 新建一张单并把失败直接判死，让用例主体只写业务断言。
func (f *fixture) save(items ...ItemForm) *View {
	f.t.Helper()
	v, err := f.svc.Save(f.ctx, 0, f.form(items...), f.actor(), all())
	if err != nil {
		f.t.Fatalf("保存采购单失败: %v", err)
	}
	return v
}

func (f *fixture) reload(id idgen.ID) *View {
	f.t.Helper()
	v, err := f.svc.Get(f.ctx, id)
	if err != nil {
		f.t.Fatalf("回读采购单失败: %v", err)
	}
	return v
}

// itemRow 直接读库，确认落库值与视图一致（视图算错还是数据存错，只有读库才分得开）。
func (f *fixture) itemRow(id idgen.ID) PurchaseItem {
	f.t.Helper()
	var m PurchaseItem
	if err := f.db.WithContext(f.ctx).First(&m, "id = ?", int64(id)).Error; err != nil {
		f.t.Fatalf("读明细行 %d 失败: %v", id, err)
	}
	return m
}

func (f *fixture) docRow(id idgen.ID) Purchase {
	f.t.Helper()
	var m Purchase
	if err := f.db.WithContext(f.ctx).First(&m, "id = ?", int64(id)).Error; err != nil {
		f.t.Fatalf("读主表 %d 失败: %v", id, err)
	}
	return m
}

// statusOf 取业务错误的 HTTP 状态码，用于断言 409 / 403 / 400。
func statusOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		t.Fatalf("期望返回错误，实际为 nil")
	}
	var e *response.Error
	if !errors.As(err, &e) {
		t.Fatalf("错误不是 response.Error（%T）: %v", err, err)
	}
	return e.Status
}
