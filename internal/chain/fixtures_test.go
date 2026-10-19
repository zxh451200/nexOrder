package chain

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/modules/finance"
	"nextorder--git/internal/modules/purchase"
	"nextorder--git/internal/modules/sales"
	"nextorder--git/internal/modules/stock"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"

	"nextorder--git/internal/pkg/dbtest"
)

const chainUser = int64(9900010001)

// env 把四个模块的服务装在同一个真库上：链路测试要断言的是接缝，不是单模块。
type env struct {
	db  *gorm.DB
	ctx context.Context
	sc  *datascope.Scope

	purchase *purchase.Service
	sales    *sales.Service
	stock    *stock.Service
	finance  *finance.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := dbtest.Open(t)
	// 归属人解析要读框架表 sys_user；临时库只跑了业务迁移，不建这张表的话
	// 第一句业务写入就会报「表不存在」，测的就不是被测代码了。
	dbtest.EnsureSysUser(t, db, chainUser)
	return &env{
		db:  db,
		ctx: tenant.With(context.Background(), idgen.ID(dbtest.TenantID)),
		sc:  &datascope.Scope{All: true, UserID: idgen.ID(chainUser)},

		purchase: purchase.NewService(db),
		sales:    sales.NewService(db),
		stock:    stock.NewService(db),
		finance:  finance.NewService(db),
	}
}

func (e *env) purActor() purchase.Actor {
	return purchase.Actor{UserID: idgen.ID(chainUser), TenantID: idgen.ID(dbtest.TenantID), Username: "chain"}
}

func (e *env) salActor() sales.Actor {
	return sales.Actor{UserID: idgen.ID(chainUser), TenantID: idgen.ID(dbtest.TenantID), Username: "chain"}
}

func (e *env) finActor() finance.Actor {
	return finance.Actor{UserID: idgen.ID(chainUser), TenantID: dbtest.TenantID, Scope: e.sc}
}

// mk 直插一行主数据。主数据模块（partner/warehouse/goods）由别的泳道负责，
// 链路测试只依赖已经冻结的表结构，不去 import 它们。
func (e *env) mk(t *testing.T, table string, cols map[string]any) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{"id": int64(id), "tenant_id": dbtest.TenantID, "status": "1",
		"created_at": now, "updated_at": now}
	for k, v := range cols {
		row[k] = v
	}
	if err := e.db.WithContext(e.ctx).Table(table).Create(row).Error; err != nil {
		t.Fatalf("插入 %s 失败: %v", table, err)
	}
	return idgen.ID(id)
}

func (e *env) mkPartner(t *testing.T, name string, termDays int) idgen.ID {
	t.Helper()
	return e.mk(t, "biz_partner", map[string]any{"code": name, "name": name,
		"roles": "both", "term_days": termDays})
}

func (e *env) mkWarehouse(t *testing.T, code string) idgen.ID {
	t.Helper()
	return e.mk(t, "biz_warehouse", map[string]any{"code": code, "name": "仓 " + code})
}

func (e *env) mkGoods(t *testing.T, code, method string) idgen.ID {
	t.Helper()
	return e.mk(t, "biz_goods", map[string]any{"code": code, "name": "货 " + code,
		"unit": "pcs", "cost_method": method, "shelf_life_days": 0})
}

// step 走 docflow 把单据推进一个动作。链路里所有状态变化都必须经这里，
// 一旦出现「测试自己 UPDATE status」，测的就不是生产代码走的那条路了。
func (e *env) stepP(t *testing.T, id idgen.ID, action string) {
	t.Helper()
	if _, err := e.purchase.Action(e.ctx, id, docflow.Action(action)); err != nil {
		t.Fatalf("采购单 %s 做 %s 失败: %v", id, action, err)
	}
}

func (e *env) stepS(t *testing.T, id idgen.ID, action string) {
	t.Helper()
	if _, err := e.sales.Action(e.ctx, id, docflow.Action(action)); err != nil {
		t.Fatalf("销售单 %s 做 %s 失败: %v", id, action, err)
	}
}

func (e *env) stepDoc(t *testing.T, id idgen.ID, action string, idem string) {
	t.Helper()
	opts := stock.AuditOptions{Scope: e.sc, IdemKey: idem}
	if _, err := e.stock.DoDocAction(e.ctx, id, docflow.Action(action), opts); err != nil {
		t.Fatalf("库存单 %s 做 %s 失败: %v", id, action, err)
	}
}

func (e *env) stepFin(t *testing.T, kind string, id idgen.ID, action string) {
	t.Helper()
	if _, err := e.finance.DocAction(e.ctx, e.finActor(), kind, id, docflow.Action(action)); err != nil {
		t.Fatalf("%s %s 做 %s 失败: %v", kind, id, action, err)
	}
}

// submitApprove 是「建单 → 提交 → 审核」这一串动作的缩写，四类单据都要走两拍。
// 幂等键只能含字母数字与 - _ .（后端 normalizeIdemScope 校验），所以用减号拼接。
func (e *env) submitApproveDoc(t *testing.T, id idgen.ID, tag string) {
	t.Helper()
	e.stepDoc(t, id, "submit", tag+"-submit")
	e.stepDoc(t, id, "approve", tag+"-approve")
}

// stepReturnS 推进销售退货单的状态。这条路径是本次全链路测试补出来的：
// 退货单原本没有动作入口，永远停在 draft，导致「退货 → 退货入库」在数据上走不通。
func (e *env) stepReturnS(t *testing.T, id idgen.ID, action string) {
	t.Helper()
	if _, err := e.sales.ReturnAction(e.ctx, e.sc, id, docflow.Action(action)); err != nil {
		t.Fatalf("销售退货单 %s 做 %s 失败: %v", id, action, err)
	}
}

// ---- 不变式取数 ----
//
// 每条都先用 COUNT 证明「库里真的有行」：空表上 SUM 恒等于 0，
// 拿它当断言会让一条从没写入的链路也通过。

func (e *env) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := e.db.WithContext(e.ctx).Raw(sql, args...).Scan(&n).Error; err != nil {
		t.Fatalf("计数失败 %s: %v", sql, err)
	}
	return n
}

func (e *env) sum(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := e.db.WithContext(e.ctx).Raw(sql, args...).Scan(&n).Error; err != nil {
		t.Fatalf("求和失败 %s: %v", sql, err)
	}
	return n
}

// stockQty 读台账结存（biz_stock 是唯一的库存事实表）。
func (e *env) stockQty(t *testing.T, goods, wh idgen.ID) int64 {
	t.Helper()
	return e.sum(t, `SELECT COALESCE(SUM(qty_milli),0) FROM biz_stock
		WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ?`, dbtest.TenantID, int64(goods), int64(wh))
}

// ledgerQty 按流水累计同一格位的净变动，必须与 biz_stock 相等。
func (e *env) ledgerQty(t *testing.T, goods, wh idgen.ID) int64 {
	t.Helper()
	return e.sum(t, `SELECT COALESCE(SUM(qty_milli),0) FROM biz_stock_ledger
		WHERE tenant_id = ? AND goods_id = ? AND warehouse_id = ?`, dbtest.TenantID, int64(goods), int64(wh))
}

// billSettleSum 是某账单在核销表里的合计，用来与 biz_bill.settled_cent 对账。
func (e *env) billSettleSum(t *testing.T, bill idgen.ID) int64 {
	t.Helper()
	return e.sum(t, `SELECT COALESCE(SUM(amount_cent),0) FROM biz_settle
		WHERE tenant_id = ? AND (bill_a_id = ? OR bill_b_id = ?)`, dbtest.TenantID, int64(bill), int64(bill))
}
