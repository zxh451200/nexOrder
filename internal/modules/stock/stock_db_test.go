package stock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/dbtest"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 本文件是真库闸：CAS 不超卖、幂等唯一键、成本层消耗顺序、红冲后 Σ流水 == 台账、
// 已结账期间拦截 —— 这些性质 sqlmock 一条都证不了（它只正则匹配 SQL 文本，从不执行）。
//
// 跑法（不给 DSN 就 skip，skip 不等于通过）：
//
//	NEXORDER_MYSQL_DSN='root:123456@tcp(127.0.0.1:3306)/mysql' go test ./internal/modules/stock/
//	NEXORDER_TEST_ENGINE=postgres NEXORDER_PG_DSN='host=127.0.0.1 user=postgres password=123456 dbname=postgres port=5432 sslmode=disable' go test ./internal/modules/stock/

func testCtx() context.Context {
	return tenant.With(context.Background(), dbtest.TenantID)
}

func allScope() *datascope.Scope { return &datascope.Scope{All: true, UserID: 1} }

// parallelDB 再开一个连接池指向**同一个**临时库，专门给并发用例用。
//
// 为什么不能直接用 dbtest.Open 的句柄：它把连接数与建库流程绑在一起，
// 一个连接跑 50 个 goroutine 会被连接池排成队，那是串行不是并发，
// 用它做「不超卖」的断言等于什么也没测。
//
// 库名必须由句柄自己回答（MySQL 的 DATABASE() / PostgreSQL 的 current_schema()），不能按命名规则猜：
// dbtest 把临时库从 nexorder_test_<pid> 改成 nexorder_t_<pid>_<seq> 之后，这里按旧规则拼出来的库
// 根本不存在，两个并发用例从此一直报「Unknown database」——「不超卖」这条主闸其实从那次改名起就没跑过。
func parallelDB(t *testing.T, handle *gorm.DB) *gorm.DB {
	t.Helper()
	engine := dbtest.Engine()
	probe := "SELECT DATABASE()"
	if engine == "postgres" {
		probe = "SELECT current_schema()"
	}
	var name string
	if err := handle.Raw(probe).Scan(&name).Error; err != nil {
		t.Fatalf("读不出当前临时库名: %v", err)
	}
	if name == "" {
		t.Fatal("读出的临时库名是空串，并发用例无处可连")
	}
	var dialector gorm.Dialector
	switch engine {
	case "postgres":
		dsn := strings.TrimSpace(os.Getenv("NEXORDER_PG_DSN"))
		if dsn == "" {
			t.Skip("未设置 NEXORDER_PG_DSN，并发用例未在真库执行（跳过不等于通过）")
		}
		dialector = postgres.Open(dsn + " search_path=" + name)
	default:
		dsn := strings.TrimSpace(os.Getenv("NEXORDER_MYSQL_DSN"))
		if dsn == "" {
			t.Skip("未设置 NEXORDER_MYSQL_DSN，并发用例未在真库执行（跳过不等于通过）")
		}
		dialector = mysql.Open(swapDBName(dsn, name))
	}
	gdb, err := gorm.Open(dialector, &gorm.Config{Logger: glogger.Default.LogMode(glogger.Silent)})
	if err != nil {
		t.Fatalf("并发连接失败: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("取 *sql.DB 失败: %v", err)
	}
	sqlDB.SetMaxOpenConns(20)
	// 探一次：库名/模式名对不上就在这里失败，不要让并发用例跑出「表不存在」的假象。
	var n int64
	if err := gdb.Raw("SELECT COUNT(1) FROM biz_stock").Scan(&n).Error; err != nil {
		t.Fatalf("并发句柄看不到临时库的表（库名规则变了？）: %v", err)
	}
	return gdb
}

// swapDBName 把 MySQL DSN 里的库名换成 temp，保留账号与参数。
func swapDBName(dsn, temp string) string {
	query := ""
	base := dsn
	if i := strings.Index(base, "?"); i >= 0 {
		query, base = base[i:], base[:i]
	}
	i := strings.LastIndex(base, "/")
	if i < 0 {
		return dsn
	}
	head := base[:i+1]
	if !strings.Contains(query, "parseTime") {
		if query == "" {
			query = "?parseTime=True&loc=UTC&charset=utf8mb4"
		} else {
			query += "&parseTime=True&loc=UTC&charset=utf8mb4"
		}
	}
	return head + temp + query
}

// ---- 夹具 ----

func mkWarehouse(t *testing.T, db *gorm.DB, code string) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatal(err)
	}
	row := map[string]any{"id": int64(id), "tenant_id": dbtest.TenantID, "code": code, "name": "仓 " + code,
		"status": "1", "created_at": time.Now().UTC(), "updated_at": time.Now().UTC()}
	if err := db.Table("biz_warehouse").Create(row).Error; err != nil {
		t.Fatalf("建仓库失败: %v", err)
	}
	return idgen.ID(id)
}

func mkGoods(t *testing.T, db *gorm.DB, code, name, method string, shelfLife int) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatal(err)
	}
	row := map[string]any{"id": int64(id), "tenant_id": dbtest.TenantID, "code": code, "name": name,
		"unit": "pcs", "cost_method": method, "shelf_life_days": shelfLife, "status": "1",
		"created_at": time.Now().UTC(), "updated_at": time.Now().UTC()}
	if err := db.Table("biz_goods").Create(row).Error; err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	return idgen.ID(id)
}

func stockQty(t *testing.T, db *gorm.DB, goods, wh, batch idgen.ID) int64 {
	t.Helper()
	var q int64
	err := db.Table("biz_stock").Select("qty_milli").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ?",
			dbtest.TenantID, int64(wh), int64(goods), int64(batch)).Scan(&q).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("查库存失败: %v", err)
	}
	return q
}

func ledgerSum(t *testing.T, db *gorm.DB, goods, wh, batch idgen.ID) int64 {
	t.Helper()
	var q int64
	err := db.Table("biz_stock_ledger").Select("COALESCE(SUM(qty_milli),0)").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ?",
			dbtest.TenantID, int64(wh), int64(goods), int64(batch)).Scan(&q).Error
	if err != nil {
		t.Fatalf("查流水合计失败: %v", err)
	}
	return q
}

func ledgerRows(t *testing.T, db *gorm.DB, goods, wh, batch idgen.ID) []StockLedger {
	t.Helper()
	var rows []StockLedger
	err := db.Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ? AND batch_id = ?",
		dbtest.TenantID, int64(wh), int64(goods), int64(batch)).Order("id ASC").Find(&rows).Error
	if err != nil {
		t.Fatalf("查流水失败: %v", err)
	}
	return rows
}

// requireBalanced 断言不变式：每条台账的现存量 == 该库存键的流水合计。
//
// 这是全模块的总判据，每条用例收尾都调它：任何一次「改了台账没写流水」或
// 「写了流水没改台账」都会在这里暴露，而不是等到月末对不上账才发现。
func requireBalanced(t *testing.T, svc *Service) {
	t.Helper()
	diffs, err := svc.CheckLedgerBalance(testCtx())
	if err != nil {
		t.Fatalf("核对流水与台账失败: %v", err)
	}
	if len(diffs) > 0 {
		var sb strings.Builder
		for _, d := range diffs {
			fmt.Fprintf(&sb, "\n  goods=%d wh=%d batch=%d ledgerSum=%d stock=%d",
				int64(d.GoodsID), int64(d.WarehouseID), int64(d.BatchID), d.LedgerSum, d.StockQty)
		}
		t.Fatalf("Σ流水 != 台账，共 %d 条：%s", len(diffs), sb.String())
	}
}

func saveDocOK(t *testing.T, svc *Service, f DocForm) *DocView {
	t.Helper()
	v, err := svc.SaveDoc(testCtx(), 0, f, allScope())
	if err != nil {
		t.Fatalf("保存单据失败: %v", err)
	}
	return v
}

func submitOK(t *testing.T, svc *Service, id idgen.ID) {
	t.Helper()
	if _, err := svc.DoDocAction(testCtx(), id, docflow.ActionSubmit, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
}

func approveOK(t *testing.T, svc *Service, id idgen.ID) *DocView {
	t.Helper()
	v, err := svc.DoDocAction(testCtx(), id, docflow.ActionApprove, AuditOptions{Scope: allScope()})
	if err != nil {
		t.Fatalf("审核失败: %v", err)
	}
	return v
}

// auditIn 组一张入库单并走完提交+审核，返回审核后的视图。
func auditIn(t *testing.T, svc *Service, wh, goods idgen.ID, qtyMilli, costMicro int64, docType string) *DocView {
	t.Helper()
	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)),
		DocType: docType, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: qtyMilli, CostMicro: costMicro, UnitPriceMicro: costMicro}},
	})
	submitOK(t, svc, v.ID)
	return approveOK(t, svc, v.ID)
}

// receiveOK 是调拨单的「收货」（finish 动作）。
func receiveOK(t *testing.T, svc *Service, id idgen.ID) *DocView {
	t.Helper()
	v, err := svc.DoDocAction(testCtx(), id, docflow.ActionFinish, AuditOptions{Scope: allScope()})
	if err != nil {
		t.Fatalf("收货失败: %v", err)
	}
	return v
}

// ---- 并发：不超卖 ----

// TestConcurrentDeductNeverOversells 是本模块的验收主闸：
// 50 个 goroutine 同时扣同一 (商品, 仓库, 批次)，只有不超过现有库存的能成功，
// 最终余量与成功次数严格相等，并且任何时候都不出现负库存。
func TestConcurrentDeductNeverOversells(t *testing.T) {
	db := dbtest.Open(t)
	pdb := parallelDB(t, db)
	svc := NewService(db)

	goods := mkGoods(t, db, "G-CONC", "并发件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-CONC")

	// 起始 25.500 个：每次扣 1.000，成功次数必须正好是 25，余量 0.500。
	// 故意不用整数倍，防「刚好除尽」把越界扣减掩盖掉。
	seed := auditIn(t, svc, wh, goods, 25_500, 1_000_000, docOpening)
	if got := stockQty(t, db, goods, wh, 0); got != 25_500 {
		t.Fatalf("期初入账后应为 25500，实际 %d（单号 %s）", got, seed.Code)
	}

	const n = 50
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = pdb.Transaction(func(tx *gorm.DB) error {
				_, _, err := applyMove(testCtx(), tx, move{
					Key:        stockKeyOf(dbtest.TenantID, goods, wh, 0),
					Mode:       modeIssue,
					DeltaMilli: -1_000,
					Method:     costMovingAvg,
					Meta: moveMeta{DocType: docSalesOut, DocID: idgen.ID(900000 + int64(i)), DocCode: fmt.Sprintf("CONC-%02d", i),
						LineID: idgen.ID(910000 + int64(i)), DocDate: time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)},
				})
				return err
			})
		}(i)
	}
	wg.Wait()

	ok := 0
	insufficient := 0
	for i, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, errInsufficientStock):
			insufficient++
		default:
			t.Fatalf("第 %d 个并发扣减返回了预期外的错误: %v", i, err)
		}
	}
	if ok != 25 {
		t.Fatalf("库存 25.500、每次扣 1.000，成功次数必须正好 25，实际 %d（拒绝 %d）", ok, insufficient)
	}
	if insufficient != n-25 {
		t.Fatalf("被拒绝的次数应为 %d，实际 %d", n-25, insufficient)
	}
	final := stockQty(t, db, goods, wh, 0)
	if final != 500 {
		t.Fatalf("最终余量应为 500，实际 %d", final)
	}
	if final < 0 {
		t.Fatalf("出现负库存：%d", final)
	}
	// 成功 N 次 + 期初 25500 - N*1000 == 余量，且流水条数与成功次数一致
	rows := ledgerRows(t, db, goods, wh, 0)
	if len(rows) != 26 { // 1 条期初 + 25 条出库
		t.Fatalf("流水条数应为 26，实际 %d", len(rows))
	}
	if got := ledgerSum(t, db, goods, wh, 0); got != final {
		t.Fatalf("Σ流水=%d 与台账=%d 不一致", got, final)
	}
	requireBalanced(t, svc)
}

// TestConcurrentIncrementsCreateOneRow 证另一侧：50 个并发同时给一个还不存在的库存键加数量，
// 台账只能有一条行（upsert 不能被并发拆成两条），余量必须正好是 50 次之和。
func TestConcurrentIncrementsCreateOneRow(t *testing.T) {
	db := dbtest.Open(t)
	pdb := parallelDB(t, db)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-CONC2", "并发件2", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-CONC2")

	const n = 50
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = pdb.Transaction(func(tx *gorm.DB) error {
				_, _, err := applyMove(testCtx(), tx, move{
					Key: stockKeyOf(dbtest.TenantID, goods, wh, 0), Mode: modeReceipt,
					DeltaMilli: 1_000, Method: costMovingAvg, InCostMicro: 500_000,
					Meta: moveMeta{DocType: docGain, DocID: idgen.ID(920000 + int64(i)), LineID: idgen.ID(930000 + int64(i)),
						DocDate: time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)},
				})
				return err
			})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 个并发入库失败: %v", i, err)
		}
	}
	var rows int64
	if err := db.Table("biz_stock").Where("tenant_id = ? AND goods_id = ? AND warehouse_id = ?",
		dbtest.TenantID, int64(goods), int64(wh)).Count(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("并发入库应只产生 1 条台账行，实际 %d 条（upsert 没兜住）", rows)
	}
	if got := stockQty(t, db, goods, wh, 0); got != int64(n)*1000 {
		t.Fatalf("并发入库后应为 %d，实际 %d", int64(n)*1000, got)
	}
	requireBalanced(t, svc)
}

// ---- 幂等 ----

// TestIdemKeyBlocksSecondPosting 同一条幂等键重复提交只能有一条流水、一次库存变化；
// 幂等键为 NULL 的多行允许并存（这是本表用 NULL 而不是空串表示「无键」的原因）。
func TestIdemKeyBlocksSecondPosting(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-IDEM", "幂等件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-IDEM")
	ctx := testCtx()
	key := "idem-report-001"

	post := func(k *string) error {
		return db.Transaction(func(tx *gorm.DB) error {
			_, _, err := applyMove(ctx, tx, move{
				Key: stockKeyOf(dbtest.TenantID, goods, wh, 0), Mode: modeReceipt,
				DeltaMilli: 2_000, Method: costMovingAvg, InCostMicro: 300_000,
				Meta: moveMeta{DocType: docOtherIn, DocID: 7001, LineID: 8001, DocDate: time.Now().UTC(), IdemKey: k},
			})
			return err
		})
	}
	if err := post(&key); err != nil {
		t.Fatalf("首次带幂等键记账失败: %v", err)
	}
	err := post(&key)
	if !errors.Is(err, errDuplicateIdem) {
		t.Fatalf("重复幂等键必须撞唯一索引，实际错误: %v", err)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 2_000 {
		t.Fatalf("重复提交后库存必须仍是 2000，实际 %d（多记了一次）", got)
	}
	if n := len(ledgerRows(t, db, goods, wh, 0)); n != 1 {
		t.Fatalf("同幂等键只能有一条流水，实际 %d 条", n)
	}

	// 无幂等键（NULL）：三笔都必须落库，互不冲突
	for i := 0; i < 3; i++ {
		if err := post(nil); err != nil {
			t.Fatalf("第 %d 笔无幂等键记账失败: %v", i+1, err)
		}
	}
	if got := stockQty(t, db, goods, wh, 0); got != 8_000 {
		t.Fatalf("三笔无键入库后应为 8000，实际 %d", got)
	}
	if n := len(ledgerRows(t, db, goods, wh, 0)); n != 4 {
		t.Fatalf("流水应为 4 条（1 条带键 + 3 条 NULL 键），实际 %d", n)
	}
	requireBalanced(t, svc)
}

// ---- 成本：FIFO 与移动加权 ----

// TestCostFIFO 手算期望值（先进先出，按层顺序消耗）：
//
//	入库 10 @ 100.0000 元 -> 层1: 10@100
//	入库 20 @ 110.0000 元 -> 层2: 20@110
//	出库 25          -> 消耗 层1 全部 10 + 层2 的 15
//	   出库成本 = (10*100 + 15*110) = 1000 + 1650 = 2650.00 元 = 265000 分
//	   出库单价 = 2650 / 25 = 106.0000 元 = 1060000 micro
//	剩余：层2 还有 5 @ 110，台账余量 5.000
func TestCostFIFO(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-FIFO", "FIFO件", costFIFO, 0)
	wh := mkWarehouse(t, db, "W-FIFO")

	auditIn(t, svc, wh, goods, 10_000, 1_000_000, docPurchaseIn)
	auditIn(t, svc, wh, goods, 20_000, 1_100_000, docPurchaseIn)

	out := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)),
		DocType: docSalesOut, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 25_000}},
	})
	submitOK(t, svc, out.ID)
	approved := approveOK(t, svc, out.ID)

	var l StockLedger
	if err := db.Where("tenant_id = ? AND doc_type = ? AND doc_id = ?", dbtest.TenantID, docSalesOut, int64(out.ID)).
		First(&l).Error; err != nil {
		t.Fatalf("查出库流水失败: %v", err)
	}
	if l.QtyMilli != -25_000 {
		t.Errorf("出库流水数量应为 -25000，实际 %d", l.QtyMilli)
	}
	if l.UnitCostMicro != 1_060_000 {
		t.Errorf("FIFO 出库单价应为 1060000（106.0000 元），实际 %d", l.UnitCostMicro)
	}
	if l.AmountCent != -265_000 {
		t.Errorf("FIFO 出库金额应为 -265000 分（-2650.00 元），实际 %d", l.AmountCent)
	}
	if l.BeforeMilli != 30_000 || l.AfterMilli != 5_000 {
		t.Errorf("before/after 应为 30000/5000，实际 %d/%d", l.BeforeMilli, l.AfterMilli)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 5_000 {
		t.Errorf("FIFO 出库后台账余量应为 5000，实际 %d", got)
	}
	// 明细上的成本被回写，报表不用再算一遍
	if len(approved.Items) == 0 || approved.Items[0].CostMicro != 1_060_000 {
		t.Errorf("审核后明细成本应回写为 1060000，实际 %+v", approved.Items)
	}
	// 剩余成本层：5 @ 110
	var left struct{ Qty, Numer int64 }
	err := db.Raw("SELECT COALESCE(SUM(qty_left_milli),0) AS qty, COALESCE(SUM(qty_left_milli*unit_cost_micro),0) AS numer "+
		"FROM biz_stock_cost_layer WHERE tenant_id = ? AND goods_id = ?", dbtest.TenantID, int64(goods)).Scan(&left).Error
	if err != nil {
		t.Fatalf("查成本层失败: %v", err)
	}
	if left.Qty != 5_000 || left.Numer != 5_000*1_100_000 {
		t.Errorf("剩余成本层应为 5000@110.0000（分子 5500000000），实际 qty=%d numer=%d", left.Qty, left.Numer)
	}
	requireBalanced(t, svc)
}

// TestCostMovingAverage 手算期望值（移动加权平均，每次入库重算单价，出库不改单价）：
//
//	入库 10 @ 100.0000 -> 单价 (0+10*100)/10 = 100.0000 元
//	入库 20 @ 110.0000 -> 单价 (10*100 + 20*110)/30 = 3200/30 = 106.6666..67 -> half-up 到 1e-4 = 106.6667 元
//	出库 15           -> 金额 = 15 * 106.6667 = 1600.0005 元 -> 四舍五入到分 = 1600.00 元 = 160000 分
//	单价在出库后不变，仍为 106.6667 元；余量 15.000
func TestCostMovingAverage(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-MOVE", "加权件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-MOVE")

	auditIn(t, svc, wh, goods, 10_000, 1_000_000, docPurchaseIn)
	auditIn(t, svc, wh, goods, 20_000, 1_100_000, docPurchaseIn)

	var avg int64
	err := db.Table("biz_stock").Select("avg_unit_cost_micro").
		Where("tenant_id = ? AND goods_id = ? AND warehouse_id = ?", dbtest.TenantID, int64(goods), int64(wh)).
		Scan(&avg).Error
	if err != nil {
		t.Fatalf("查移动加权单价失败: %v", err)
	}
	if avg != 1_066_667 {
		t.Fatalf("两次入库后移动加权单价应为 1066667（106.6667 元），实际 %d", avg)
	}

	out := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)),
		DocType: docSalesOut, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 15_000}},
	})
	submitOK(t, svc, out.ID)
	approveOK(t, svc, out.ID)

	var l StockLedger
	if err := db.Where("tenant_id = ? AND doc_id = ? AND doc_type = ?", dbtest.TenantID, int64(out.ID), docSalesOut).
		First(&l).Error; err != nil {
		t.Fatalf("查出库流水失败: %v", err)
	}
	if l.UnitCostMicro != 1_066_667 {
		t.Errorf("出库单价应沿用移动加权 1066667，实际 %d", l.UnitCostMicro)
	}
	if l.AmountCent != -160_000 {
		t.Errorf("出库金额应为 -160000 分（-1600.00 元），实际 %d", l.AmountCent)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 15_000 {
		t.Errorf("出库后台账应为 15000，实际 %d", got)
	}
	// 出库不改单价
	var avg2 int64
	if err := db.Table("biz_stock").Select("avg_unit_cost_micro").
		Where("tenant_id = ? AND goods_id = ? AND warehouse_id = ?", dbtest.TenantID, int64(goods), int64(wh)).
		Scan(&avg2).Error; err != nil {
		t.Fatal(err)
	}
	if avg2 != 1_066_667 {
		t.Errorf("出库后单价应保持不变 1066667，实际 %d", avg2)
	}
	// 移动加权商品不建成本层
	var layers int64
	if err := db.Table("biz_stock_cost_layer").Where("tenant_id = ? AND goods_id = ?", dbtest.TenantID, int64(goods)).
		Count(&layers).Error; err != nil {
		t.Fatal(err)
	}
	if layers != 0 {
		t.Errorf("移动加权不该有成本层，实际 %d 条", layers)
	}
	requireBalanced(t, svc)
}

// ---- 红冲 / 反审核 ----

// TestReverseRestoresBalance 审核后红冲：库存与流水回到平衡，Σ流水 == 台账，
// 且冲回后的净流水为零（红冲不是改状态，是把之前发生的库存与成本变化反向冲回）。
func TestReverseRestoresBalance(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-REV", "红冲件", costFIFO, 0)
	wh := mkWarehouse(t, db, "W-REV")

	in := auditIn(t, svc, wh, goods, 10_000, 1_000_000, docPurchaseIn)
	if got := stockQty(t, db, goods, wh, 0); got != 10_000 {
		t.Fatalf("入库后应为 10000，实际 %d", got)
	}
	if _, err := svc.DoDocAction(testCtx(), in.ID, docflow.ActionReverse, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("红冲失败: %v", err)
	}
	rows := ledgerRows(t, db, goods, wh, 0)
	if len(rows) != 2 {
		t.Fatalf("红冲应留下两条互抵流水，实际 %d 条", len(rows))
	}
	if rows[1].QtyMilli != -10_000 {
		t.Errorf("红冲流水数量应为 -10000，实际 %d", rows[1].QtyMilli)
	}
	if rows[1].UnitCostMicro != rows[0].UnitCostMicro {
		t.Errorf("红冲流水单价应与原流水一致（%d），实际 %d", rows[0].UnitCostMicro, rows[1].UnitCostMicro)
	}
	if rows[1].AmountCent != -rows[0].AmountCent {
		t.Errorf("红冲流水金额应为原金额的相反数（%d），实际 %d", -rows[0].AmountCent, rows[1].AmountCent)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 0 {
		t.Errorf("红冲后台账应为 0，实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, wh, 0); got != 0 {
		t.Errorf("红冲后 Σ流水应为 0，实际 %d", got)
	}
	// 成本层也被退干净了
	var left int64
	if err := db.Table("biz_stock_cost_layer").Where("tenant_id = ? AND goods_id = ?", dbtest.TenantID, int64(goods)).
		Where("qty_left_milli > 0").Select("COALESCE(SUM(qty_left_milli),0)").Scan(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("红冲后可用成本层应为 0，实际 %d", left)
	}
	// 已红冲的单据不能再红冲一次（否则库存会被冲多）
	if _, err := svc.DoDocAction(testCtx(), in.ID, docflow.ActionReverse, AuditOptions{Scope: allScope()}); err == nil {
		t.Errorf("重复红冲必须被状态机拒绝")
	}
	requireBalanced(t, svc)
}

// TestUnapproveThenReaudit 反审核退回草稿、改数量再审核：库存跟着走两次，账始终平。
func TestUnapproveThenReaudit(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-UNAP", "弃审件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-UNAP")

	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)),
		DocType: docOtherIn, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 5_000, CostMicro: 200_000}},
	})
	submitOK(t, svc, v.ID)
	approveOK(t, svc, v.ID)
	if got := stockQty(t, db, goods, wh, 0); got != 5_000 {
		t.Fatalf("首次审核后应为 5000，实际 %d", got)
	}
	if _, err := svc.DoDocAction(testCtx(), v.ID, docflow.ActionUnapprove, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("反审核失败: %v", err)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 0 {
		t.Fatalf("反审核后库存应回到 0，实际 %d", got)
	}
	// 改数量为 8.000 再走一遍审核
	f := DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)),
		DocType: docOtherIn, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 8_000, CostMicro: 200_000}},
	}
	if _, err := svc.SaveDoc(testCtx(), v.ID, f, allScope()); err != nil {
		t.Fatalf("反审核后改单失败: %v", err)
	}
	submitOK(t, svc, v.ID)
	approveOK(t, svc, v.ID)
	if got := stockQty(t, db, goods, wh, 0); got != 8_000 {
		t.Fatalf("二次审核后应为 8000，实际 %d", got)
	}
	// 三次流水（+5000、-5000、+8000）合计等于台账 8000
	if got := ledgerSum(t, db, goods, wh, 0); got != 8_000 {
		t.Errorf("Σ流水应为 8000，实际 %d", got)
	}
	if n := len(ledgerRows(t, db, goods, wh, 0)); n != 3 {
		t.Errorf("流水应为 3 条，实际 %d 条", n)
	}
	requireBalanced(t, svc)
}

// TestMovingAvgPartialReverse 覆盖「部分冲回一笔入库」时的移动加权倒推（真库路径）。
//
// 手算（移动加权，单价 1e-4 元，half-up）：
//
//	入库 8 @ 100.0000 -> 单价 100.0000（1000000），数量 8.000
//	入库 3 @ 50.0000  -> 单价 (8*100 + 3*50)/11 = 950/11 = 86.3636 元（863636），数量 11.000
//	反审核第二笔      -> 剩 8.000，新单价 ((8+3)*86.3636 - 3*50)/8 = 999999.5 -> half-up = 100.0000 元
//
// 这条正是 weightedAvgMinus 的实盘版：算漏「退出前总量」会把单价压到 81.25 元，
// 纯函数用例 TestWeightedAvgMinus 与本用例一起把它钉住。
func TestMovingAvgPartialReverse(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-MVREV", "加权冲回件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-MVREV")

	auditIn(t, svc, wh, goods, 8_000, 1_000_000, docOtherIn)
	second := auditIn(t, svc, wh, goods, 3_000, 500_000, docOtherIn)

	readAvg := func() int64 {
		var a int64
		if err := db.Table("biz_stock").Select("avg_unit_cost_micro").
			Where("tenant_id = ? AND goods_id = ? AND warehouse_id = ?", dbtest.TenantID, int64(goods), int64(wh)).
			Scan(&a).Error; err != nil {
			t.Fatal(err)
		}
		return a
	}
	if got := readAvg(); got != 863_636 {
		t.Fatalf("两次入库后单价应为 863636（86.3636 元），实际 %d", got)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 11_000 {
		t.Fatalf("入库后台账应为 11000，实际 %d", got)
	}

	if _, err := svc.DoDocAction(testCtx(), second.ID, docflow.ActionUnapprove, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("反审核第二笔入库失败: %v", err)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 8_000 {
		t.Errorf("冲回一笔后台账应为 8000，实际 %d", got)
	}
	if got := readAvg(); got != 1_000_000 {
		t.Errorf("冲回一笔后单价应回到 1000000（100.0000 元），实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, wh, 0); got != 8_000 {
		t.Errorf("Σ流水应为 8000，实际 %d", got)
	}
	requireBalanced(t, svc)
}

// ---- 盘点 ----

// TestStocktakeDiffPostingBalances 盘点差异生成流水后 Σ流水 == 台账。
//
// 场景：入库 10.000，实盘 9.500 -> 差异 -0.500（盘亏，走 loss）；
// 再盘一次实盘 12.000 -> 差异 +2.500（盘盈，走 gain）。
// 两次审核后台账分别到 9.500 与 12.000，流水合计同步跟上。
func TestStocktakeDiffPostingBalances(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-TAKE", "盘点件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-TAKE")

	auditIn(t, svc, wh, goods, 10_000, 1_000_000, docPurchaseIn)

	st := func(actual int64) *StocktakeView {
		v, err := svc.SaveStocktake(testCtx(), 0, StocktakeForm{
			DocDate: MakeDate(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)), WarehouseID: wh,
			Items: []StocktakeItemForm{{GoodsID: goods, ActualMilli: actual}},
		}, allScope())
		if err != nil {
			t.Fatalf("保存盘点单失败: %v", err)
		}
		if _, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionSubmit, AuditOptions{Scope: allScope()}); err != nil {
			t.Fatalf("提交盘点单失败: %v", err)
		}
		out, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()})
		if err != nil {
			t.Fatalf("审核盘点单失败: %v", err)
		}
		return out
	}

	first := st(9_500)
	if len(first.Items) != 1 {
		t.Fatalf("盘点明细应为 1 行，实际 %d", len(first.Items))
	}
	it := first.Items[0]
	if it.BookMilli != 10_000 {
		t.Errorf("账面快照应为 10000，实际 %d", it.BookMilli)
	}
	if it.DiffMilli != -500 {
		t.Errorf("差异应为 -500，实际 %d", it.DiffMilli)
	}
	if it.DiffAmountCent != -5_000 {
		t.Errorf("差异金额应为 -5000 分（-0.500 个 @100 元），实际 %d", it.DiffAmountCent)
	}
	if first.DiffLines != 1 {
		t.Errorf("差异行数应为 1，实际 %d", first.DiffLines)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 9_500 {
		t.Fatalf("盘点后台账应为 9500，实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, wh, 0); got != 9_500 {
		t.Fatalf("盘点后 Σ流水应为 9500，实际 %d", got)
	}
	// 盘亏流水的单据类型必须是字典里的 loss，且标出来自盘点
	var lossRow StockLedger
	if err := db.Where("tenant_id = ? AND doc_type = ? AND origin_doc_type = ?", dbtest.TenantID, docLoss, "stocktake").
		First(&lossRow).Error; err != nil {
		t.Fatalf("没找到盘点生成的盘亏流水: %v", err)
	}
	if lossRow.QtyMilli != -500 || lossRow.BeforeMilli != 10_000 || lossRow.AfterMilli != 9_500 {
		t.Errorf("盘亏流水应为 -500（10000->9500），实际 %+v", lossRow)
	}

	second := st(12_000)
	if second.Items[0].BookMilli != 9_500 || second.Items[0].DiffMilli != 2_500 {
		t.Errorf("第二次盘点应为账面 9500、差异 +2500，实际 %+v", second.Items[0])
	}
	if got := stockQty(t, db, goods, wh, 0); got != 12_000 {
		t.Fatalf("第二次盘点后应为 12000，实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, wh, 0); got != 12_000 {
		t.Fatalf("第二次盘点后 Σ流水应为 12000，实际 %d", got)
	}
	requireBalanced(t, svc)

	// 红冲第二张盘点单，账依旧平
	var toReverse Stocktake
	if err := db.Where("tenant_id = ? AND id = ?", dbtest.TenantID, int64(second.ID)).First(&toReverse).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DoStocktakeAction(testCtx(), second.ID, docflow.ActionReverse, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("红冲盘点单失败: %v", err)
	}
	if got := stockQty(t, db, goods, wh, 0); got != 9_500 {
		t.Fatalf("红冲盘点后应回到 9500，实际 %d", got)
	}
	requireBalanced(t, svc)
}

// ---- 期间闸 ----

// TestAuditRejectedInClosedPeriod 已结账期间内的审核必须被拒。
func TestAuditRejectedInClosedPeriod(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-PER", "期间件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-PER")

	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)),
		DocType: docPurchaseIn, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 1_000, CostMicro: 100_000}},
	})
	submitOK(t, svc, v.ID)

	id, err := idgen.Next()
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("biz_period").Create(map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "period": "2026-12", "status": "closed",
		"remark": "test close", "created_at": time.Now().UTC(), "updated_at": time.Now().UTC()}).Error
	if err != nil {
		t.Fatalf("写结账期间失败: %v", err)
	}

	_, err = svc.DoDocAction(testCtx(), v.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()})
	if err == nil {
		t.Fatal("已结账期间内的审核必须被拒")
	}
	var re *response.Error
	if !errors.As(err, &re) || re.Status != 403 {
		t.Fatalf("期间闸应给 403，实际: %v", err)
	}
	if !strings.Contains(err.Error(), "2026-12") {
		t.Errorf("期间闸错误要指明是哪个期间，实际: %v", err)
	}
	// 库存一点没动
	if got := stockQty(t, db, goods, wh, 0); got != 0 {
		t.Errorf("被拒的审核不能改动库存，实际台账 %d", got)
	}
	if n := len(ledgerRows(t, db, goods, wh, 0)); n != 0 {
		t.Errorf("被拒的审核不能写流水，实际 %d 条", n)
	}
	// 反结账后可以正常审核
	if err := db.Table("biz_period").Where("tenant_id = ? AND period = ?", dbtest.TenantID, "2026-12").
		Update("status", "open").Error; err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	approveOK(t, svc, v.ID)
	if got := stockQty(t, db, goods, wh, 0); got != 1_000 {
		t.Errorf("反结账后审核应入账 1000，实际 %d", got)
	}
	requireBalanced(t, svc)
}

// ---- 调拨：两端同时平衡 ----

// TestTransferBalancesBothWarehouses 调拨一次产生两条流水，源仓扣、目标仓加，两端各自与流水对齐；
// 源仓不足时整笔被拒，目标仓也不许出现「只进不出」。
func TestTransferBalancesBothWarehouses(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-TR", "调拨件", costMovingAvg, 0)
	src := mkWarehouse(t, db, "W-SRC")
	dst := mkWarehouse(t, db, "W-DST")

	auditIn(t, svc, src, goods, 4_000, 800_000, docOpening)

	tr := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)),
		DocType: docTransfer, WarehouseID: src, TargetWarehouseID: dst,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 3_000}},
	})
	submitOK(t, svc, tr.ID)
	approveOK(t, svc, tr.ID)

	if got := stockQty(t, db, goods, src, 0); got != 1_000 {
		t.Errorf("源仓应为 1000，实际 %d", got)
	}
	// 两阶段：审核只扣源仓，目标仓还没入，货在途
	if got := stockQty(t, db, goods, dst, 0); got != 0 {
		t.Errorf("未收货时目标仓不应有货，实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, dst, 0); got != 0 {
		t.Errorf("未收货时目标仓不应有流水，实际 %d", got)
	}
	var transitQty int64
	if err := db.Model(&StockTransit{}).Where("tenant_id = ? AND doc_id = ? AND status = ?", dbtest.TenantID, int64(tr.ID), transitInTransit).
		Select("COALESCE(SUM(qty_milli),0)").Scan(&transitQty).Error; err != nil {
		t.Fatalf("查在途失败: %v", err)
	}
	if transitQty != 3_000 {
		t.Errorf("审核后应有 3000 在途，实际 %d", transitQty)
	}
	if got := ledgerSum(t, db, goods, src, 0); got != 1_000 {
		t.Errorf("源仓 Σ流水应为 1000，实际 %d", got)
	}

	// 收货：目标仓入库，在途清零
	receiveOK(t, svc, tr.ID)
	if got := stockQty(t, db, goods, dst, 0); got != 3_000 {
		t.Errorf("收货后目标仓应为 3000，实际 %d", got)
	}
	if got := ledgerSum(t, db, goods, dst, 0); got != 3_000 {
		t.Errorf("收货后目标仓 Σ流水应为 3000，实际 %d", got)
	}
	var openTransit int64
	if err := db.Model(&StockTransit{}).Where("tenant_id = ? AND doc_id = ? AND status = ?", dbtest.TenantID, int64(tr.ID), transitInTransit).
		Count(&openTransit).Error; err != nil {
		t.Fatalf("数在途失败: %v", err)
	}
	if openTransit != 0 {
		t.Errorf("收货后不应还有在途行，实际 %d", openTransit)
	}
	// 重复收货必须被状态机拒绝
	if _, err := svc.DoDocAction(testCtx(), tr.ID, docflow.ActionFinish, AuditOptions{Scope: allScope()}); err == nil {
		t.Fatal("重复收货竟然放行")
	}
	// 目标仓的入库单价必须等于源仓的出库单价：货动了，总价值不变
	var outRow, inRow StockLedger
	if err := db.Where("tenant_id = ? AND doc_id = ? AND warehouse_id = ?", dbtest.TenantID, int64(tr.ID), int64(src)).
		First(&outRow).Error; err != nil {
		t.Fatalf("查调拨出库流水失败: %v", err)
	}
	if err := db.Where("tenant_id = ? AND doc_id = ? AND warehouse_id = ?", dbtest.TenantID, int64(tr.ID), int64(dst)).
		First(&inRow).Error; err != nil {
		t.Fatalf("查调拨入库流水失败: %v", err)
	}
	if outRow.QtyMilli+inRow.QtyMilli != 0 {
		t.Errorf("调拨两条流水数量必须互抵，实际 %d + %d", outRow.QtyMilli, inRow.QtyMilli)
	}
	if outRow.UnitCostMicro != inRow.UnitCostMicro {
		t.Errorf("调拨两端单价必须一致，实际 %d vs %d", outRow.UnitCostMicro, inRow.UnitCostMicro)
	}
	if outRow.AmountCent+inRow.AmountCent != 0 {
		t.Errorf("调拨两端金额必须互抵，实际 %d + %d", outRow.AmountCent, inRow.AmountCent)
	}

	// 再调 5.000：源仓只有 1.000，必须整笔被拒，目标仓不能凭空多出来
	tr2 := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)),
		DocType: docTransfer, WarehouseID: src, TargetWarehouseID: dst,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 5_000}},
	})
	submitOK(t, svc, tr2.ID)
	if _, err := svc.DoDocAction(testCtx(), tr2.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()}); err == nil {
		t.Fatal("源仓不足的调拨必须被拒")
	}
	if got := stockQty(t, db, goods, src, 0); got != 1_000 {
		t.Errorf("被拒的调拨不能动源仓，实际 %d", got)
	}
	if got := stockQty(t, db, goods, dst, 0); got != 3_000 {
		t.Errorf("被拒的调拨不能动目标仓，实际 %d", got)
	}
	// 状态也没被改掉：Apply 与记账同事务，记账失败状态一起回滚
	var st string
	if err := db.Table("biz_stock_doc").Select("status").Where("id = ?", int64(tr2.ID)).Scan(&st).Error; err != nil {
		t.Fatal(err)
	}
	if st != docflow.StatusSubmitted {
		t.Errorf("记账失败后单据状态必须回滚到 submitted，实际 %s", st)
	}
	requireBalanced(t, svc)
}

// ---- 期初 ----

// TestOpeningOnlyBeforeBusiness 期初单据只在开账前允许：
// 该 (商品, 仓库) 一旦有非期初流水，期初审核就被拒。
func TestOpeningOnlyBeforeBusiness(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-OPEN", "期初件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-OPEN")

	other := auditIn(t, svc, wh, goods, 2_000, 100_000, docOtherIn) // 先发生一笔普通入库

	op := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)),
		DocType: docOpening, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 6_000, CostMicro: 100_000}},
	})
	submitOK(t, svc, op.ID)
	if _, err := svc.DoDocAction(testCtx(), op.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()}); err == nil {
		t.Fatal("开账后的期初审核必须被拒（该商品已发生非期初业务）")
	}
	if got := stockQty(t, db, goods, wh, 0); got != 2_000 {
		t.Errorf("被拒的期初不能入账，实际台账 %d", got)
	}
	_ = other
	requireBalanced(t, svc)
}

// ---- 批次 / 序列号 / 日期类型 ----

// TestBatchAndSerialFlow 入库建批次与序列号，出库按批次扣，批次余量与台账同步。
func TestBatchAndSerialFlow(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-BAT", "批次件", costFIFO, 30)
	wh := mkWarehouse(t, db, "W-BAT")
	prod := MakeDate(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))

	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)),
		DocType: docPurchaseIn, WarehouseID: wh,
		Items: []DocItemForm{{
			GoodsID: goods, QtyMilli: 3_000, CostMicro: 900_000, UnitPriceMicro: 900_000,
			BatchNo: "B2026-001", ProdDate: prod.String(), Serials: []string{"SN001", "SN002", "SN003"},
		}},
	})
	if len(v.Items) != 1 || v.Items[0].BatchID == 0 {
		t.Fatalf("批次号没解析成 batch_id：%+v", v.Items)
	}
	batchID := v.Items[0].BatchID
	var b Batch
	if err := db.Where("id = ?", int64(batchID)).First(&b).Error; err != nil {
		t.Fatalf("批次没建出来: %v", err)
	}
	if b.BatchNo != "B2026-001" || b.QtyMilli != 0 {
		t.Errorf("草稿期批次数量应为 0（未审核不入账），实际 %+v", b)
	}
	// 到期日按保质期 30 天自动推：2026-10-01 + 30 = 2026-10-31
	if b.ExpireDate == nil || b.ExpireDate.String() != "2026-10-31" {
		t.Errorf("保质期推算错误，实际 %v", b.ExpireDate)
	}

	submitOK(t, svc, v.ID)
	approveOK(t, svc, v.ID)
	if got := stockQty(t, db, goods, wh, batchID); got != 3_000 {
		t.Fatalf("审核后批次台账应为 3000，实际 %d", got)
	}
	if err := db.Where("id = ?", int64(batchID)).First(&b).Error; err != nil {
		t.Fatal(err)
	}
	if b.QtyMilli != 3_000 {
		t.Errorf("批次余量应为 3000，实际 %d", b.QtyMilli)
	}
	var inStock int64
	if err := db.Model(&Serial{}).Where("tenant_id = ? AND status = ?", dbtest.TenantID, serialInStock).Count(&inStock).Error; err != nil {
		t.Fatal(err)
	}
	if inStock != 3 {
		t.Fatalf("审核后应有 3 个在库序列号，实际 %d", inStock)
	}

	// 出库按批次扣，并扫码提交两个 SN
	out := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)),
		DocType: docSalesOut, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 2_000, BatchID: batchID}},
	})
	submitOK(t, svc, out.ID)
	if _, err := svc.DoDocAction(testCtx(), out.ID, docflow.ActionApprove, AuditOptions{
		Scope: allScope(), Serials: []SerialAssignment{{LineID: out.Items[0].ID, SNs: []string{"SN001", "SN002"}}},
	}); err != nil {
		t.Fatalf("带序列号出库失败: %v", err)
	}
	if got := stockQty(t, db, goods, wh, batchID); got != 1_000 {
		t.Errorf("出库后批次台账应为 1000，实际 %d", got)
	}
	if err := db.Where("id = ?", int64(batchID)).First(&b).Error; err != nil {
		t.Fatal(err)
	}
	if b.QtyMilli != 1_000 {
		t.Errorf("出库后批次余量应为 1000，实际 %d", b.QtyMilli)
	}
	var sold int64
	if err := db.Model(&Serial{}).Where("tenant_id = ? AND status = ?", dbtest.TenantID, serialSold).Count(&sold).Error; err != nil {
		t.Fatal(err)
	}
	if sold != 2 {
		t.Errorf("应有 2 个序列号转为已售出，实际 %d", sold)
	}

	// SN 个数与数量不一致必须被拒（1 个号 = 1 个单位）
	bad := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)),
		DocType: docSalesOut, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 1_000, BatchID: batchID}},
	})
	submitOK(t, svc, bad.ID)
	if _, err := svc.DoDocAction(testCtx(), bad.ID, docflow.ActionApprove, AuditOptions{
		Scope: allScope(), Serials: []SerialAssignment{{LineID: bad.Items[0].ID, SNs: []string{"SN003", "SN001"}}},
	}); err == nil {
		t.Errorf("SN 个数与数量不符必须被拒")
	}
	requireBalanced(t, svc)
}

// TestDateColumnRoundTrip 证 DATE 列在两引擎都能写能读：
// Date 类型自定义 Valuer/Scanner 就是为了这一条（MySQL 截断、PG 不做 timestamp->date 隐式转换）。
func TestDateColumnRoundTrip(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-DATE", "日期件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-DATE")

	want := time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC)
	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(want), DocType: docOtherIn, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 1_000, CostMicro: 10_000}},
	})
	if v.DocDate == nil || v.DocDate.String() != "2027-02-28" {
		t.Fatalf("单据日期读回不对，实际 %v", v.DocDate)
	}
	if v.Period != "2027-02" {
		t.Errorf("期间应按单据日期算，实际 %q", v.Period)
	}
	// 直接从库里读原生列再断言：PG 的 CHAR 是 character(1)，MySQL 的 CAST(x AS CHAR) 又是另一套语义，
	// 所以这里按驱动本来的载体读回（time.Time 或文本），只验「库里存的日期是不是那一天」。
	var raw struct {
		D Date
	}
	if err := db.Table("biz_stock_doc").Select("doc_date AS d").Where("id = ?", int64(v.ID)).Scan(&raw).Error; err != nil {
		t.Fatalf("读 doc_date 失败: %v", err)
	}
	if raw.D.String() != "2027-02-28" {
		t.Errorf("库里的 doc_date 应为 2027-02-28，实际 %q", raw.D.String())
	}
}

// ---- 上游生成 ----

// TestGenerateFromUpstreamNoDoublePosting 从销售单生成出库单：
// 重复生成必须被拦住，库存只能变一次。
func TestGenerateFromUpstreamNoDoublePosting(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-GEN", "生成件", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-GEN")

	// 备库存 10.000，并造一张已审核的销售单 4.000（未发货）
	auditIn(t, svc, wh, goods, 10_000, 100_000, docOpening)
	salesID, err := idgen.Next()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	err = db.Table("biz_sales").Create(map[string]any{
		"id": int64(salesID), "tenant_id": dbtest.TenantID, "code": "SO-TEST-1", "doc_date": "2026-11-30",
		"status": docflow.StatusApproved, "warehouse_id": int64(wh), "customer_id": 0,
		"total_qty_milli": 4_000, "created_at": now, "updated_at": now}).Error
	if err != nil {
		t.Fatalf("造销售单失败: %v", err)
	}
	lineID, _ := idgen.Next()
	err = db.Table("biz_sales_item").Create(map[string]any{
		"id": int64(lineID), "tenant_id": dbtest.TenantID, "doc_id": int64(salesID), "line_no": 1,
		"goods_id": int64(goods), "qty_milli": 4_000, "delivered_milli": 0, "returned_milli": 0,
		"unit_price_micro": 200_000, "uom": "pcs", "created_at": now, "updated_at": now}).Error
	if err != nil {
		t.Fatalf("造销售明细失败: %v", err)
	}

	lines, _, err := svc.ListUpstreamAvailable(testCtx(), originSalesOrder, 0, 1, 50)
	if err != nil {
		t.Fatalf("查可出库剩余失败: %v", err)
	}
	if len(lines) != 1 || lines[0].RemainingMilli != 4_000 {
		t.Fatalf("可出库剩余应为 1 行 4000，实际 %+v", lines)
	}

	gen, err := svc.GenerateFromUpstream(testCtx(), GenerateForm{OriginDocType: originSalesOrder, OriginDocID: idgen.ID(salesID)}, allScope(), "")
	if err != nil {
		t.Fatalf("生成出库单失败: %v", err)
	}
	if gen.DocType != docSalesOut || gen.TotalQtyMilli != 4_000 {
		t.Errorf("生成的单据不对：%+v", gen)
	}
	if gen.OriginDocType != originSalesOrder || gen.OriginDocID != idgen.ID(salesID) {
		t.Errorf("生成单据必须回写 origin，实际 %s/%d", gen.OriginDocType, int64(gen.OriginDocID))
	}
	// 再生成一次：必须被拦住
	if _, err := svc.GenerateFromUpstream(testCtx(), GenerateForm{OriginDocType: originSalesOrder, OriginDocID: idgen.ID(salesID)}, allScope(), ""); err == nil {
		t.Fatal("重复生成必须被拒绝，否则会产生两次库存变化")
	}

	submitOK(t, svc, gen.ID)
	approveOK(t, svc, gen.ID)
	if got := stockQty(t, db, goods, wh, 0); got != 6_000 {
		t.Errorf("审核后应剩 6000，实际 %d", got)
	}
	// 剩余数量按「已生成占用」回落到 0，即使上游的 delivered_milli 还没被销售泳道更新
	again, _, err := svc.ListUpstreamAvailable(testCtx(), originSalesOrder, 0, 1, 50)
	if err != nil {
		t.Fatalf("再查可出库失败: %v", err)
	}
	if len(again) != 0 {
		t.Errorf("已生成并已审核后不该还有可出库剩余，实际 %+v", again)
	}
	requireBalanced(t, svc)
}

// ---- 混合场景的总不变式 ----

// TestInvariantAfterMixedOperations 跑一串混合操作（入库、出库、调拨、红冲、盘点、报损），
// 每步都断言 Σ流水 == 台账，最后再全库核对一次。
func TestInvariantAfterMixedOperations(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	g1 := mkGoods(t, db, "G-M1", "混合一", costFIFO, 0)
	g2 := mkGoods(t, db, "G-M2", "混合二", costMovingAvg, 0)
	w1 := mkWarehouse(t, db, "W-M1")
	w2 := mkWarehouse(t, db, "W-M2")

	checkpoints := []struct {
		name string
		fn   func()
	}{
		{"g1 入库两层", func() {
			auditIn(t, svc, w1, g1, 10_000, 1_000_000, docPurchaseIn)
			auditIn(t, svc, w1, g1, 10_000, 2_000_000, docPurchaseIn)
		}},
		{"g1 出库一半", func() {
			out := saveDocOK(t, svc, DocForm{
				DocDate: MakeDate(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)),
				DocType: docSalesOut, WarehouseID: w1,
				Items: []DocItemForm{{GoodsID: g1, QtyMilli: 15_000}},
			})
			submitOK(t, svc, out.ID)
			approveOK(t, svc, out.ID)
		}},
		{"g2 入库并调拨", func() {
			auditIn(t, svc, w1, g2, 8_000, 500_000, docOtherIn)
			tr := saveDocOK(t, svc, DocForm{
				DocDate: MakeDate(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)),
				DocType: docTransfer, WarehouseID: w1, TargetWarehouseID: w2,
				Items: []DocItemForm{{GoodsID: g2, QtyMilli: 3_000}},
			})
			submitOK(t, svc, tr.ID)
			approveOK(t, svc, tr.ID)
			receiveOK(t, svc, tr.ID)
		}},
		{"报损", func() {
			ls := saveDocOK(t, svc, DocForm{
				DocDate: MakeDate(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)),
				DocType: docLoss, WarehouseID: w2,
				Items: []DocItemForm{{GoodsID: g2, QtyMilli: 1_000}},
			})
			submitOK(t, svc, ls.ID)
			approveOK(t, svc, ls.ID)
		}},
		{"红冲报损", func() {
			var doc StockDoc
			if err := db.Where("tenant_id = ? AND doc_type = ?", dbtest.TenantID, docLoss).First(&doc).Error; err != nil {
				t.Fatalf("查找损单失败: %v", err)
			}
			if _, err := svc.DoDocAction(testCtx(), doc.ID, docflow.ActionReverse, AuditOptions{Scope: allScope()}); err != nil {
				t.Fatalf("红冲报损失败: %v", err)
			}
		}},
		{"盘点", func() {
			v, err := svc.SaveStocktake(testCtx(), 0, StocktakeForm{
				DocDate: MakeDate(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)), WarehouseID: w2,
				Items: []StocktakeItemForm{{GoodsID: g2, ActualMilli: 3_500}},
			}, allScope())
			if err != nil {
				t.Fatalf("保存盘点单失败: %v", err)
			}
			if _, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionSubmit, AuditOptions{Scope: allScope()}); err != nil {
				t.Fatalf("提交盘点失败: %v", err)
			}
			if _, err := svc.DoStocktakeAction(testCtx(), v.ID, docflow.ActionApprove, AuditOptions{Scope: allScope()}); err != nil {
				t.Fatalf("审核盘点失败: %v", err)
			}
		}},
	}
	for _, cp := range checkpoints {
		cp.fn()
		t.Run(cp.name+"后Σ流水==台账", func(t *testing.T) { requireBalanced(t, svc) })
	}

	// 关键数量也复核一遍（手算）：
	// g1@w1: +10 +10 -15 = 5.000；层：第二层剩 5@200
	if got := stockQty(t, db, g1, w1, 0); got != 5_000 {
		t.Errorf("g1@w1 应为 5000，实际 %d", got)
	}
	// g2: w1 入 8 - 调出 3 = 5.000；w2 调入 3 - 报损 1 + 红冲 1 + 盘到 3.5 = 3.500
	if got := stockQty(t, db, g2, w1, 0); got != 5_000 {
		t.Errorf("g2@w1 应为 5000，实际 %d", got)
	}
	if got := stockQty(t, db, g2, w2, 0); got != 3_500 {
		t.Errorf("g2@w2 应为 3500，实际 %d", got)
	}
	// 台账里不能有负库存
	var neg int64
	if err := db.Table("biz_stock").Where("tenant_id = ? AND qty_milli < 0", dbtest.TenantID).Count(&neg).Error; err != nil {
		t.Fatal(err)
	}
	if neg != 0 {
		t.Errorf("出现 %d 条负库存台账", neg)
	}
	// 每条台账的 before/after 与流水顺序自洽
	for _, goods := range []idgen.ID{g1, g2} {
		for _, wh := range []idgen.ID{w1, w2} {
			rows := ledgerRows(t, db, goods, wh, 0)
			var running int64
			for i, r := range rows {
				if r.BeforeMilli != running {
					t.Fatalf("%d@%d 第 %d 条流水 before=%d 与上一条累计 %d 不符", int64(goods), int64(wh), i+1, r.BeforeMilli, running)
				}
				if r.AfterMilli != running+r.QtyMilli {
					t.Fatalf("%d@%d 第 %d 条流水 after=%d 不等于 before+qty=%d", int64(goods), int64(wh), i+1, r.AfterMilli, running+r.QtyMilli)
				}
				running = r.AfterMilli
			}
			if len(rows) > 0 && running != stockQty(t, db, goods, wh, 0) {
				t.Errorf("%d@%d 流水末尾 after=%d 与台账 %d 不符", int64(goods), int64(wh), running, stockQty(t, db, goods, wh, 0))
			}
		}
	}
}

// TestTransferUnapproveCancelsTransit 在途调拨反审核：源仓回补、在途取消，草稿不能再收货。
func TestTransferUnapproveCancelsTransit(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-TR-U", "在途反审", costMovingAvg, 0)
	src := mkWarehouse(t, db, "W-TR-US")
	dst := mkWarehouse(t, db, "W-TR-UD")
	auditIn(t, svc, src, goods, 4_000, 500_000, docOpening)

	tr := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)),
		DocType: docTransfer, WarehouseID: src, TargetWarehouseID: dst,
		Items: []DocItemForm{{GoodsID: goods, QtyMilli: 2_000}},
	})
	submitOK(t, svc, tr.ID)
	approveOK(t, svc, tr.ID)
	if got := stockQty(t, db, goods, src, 0); got != 2_000 {
		t.Fatalf("审核后源仓应为 2000，实际 %d", got)
	}
	if _, err := svc.DoDocAction(testCtx(), tr.ID, docflow.ActionUnapprove, AuditOptions{Scope: allScope()}); err != nil {
		t.Fatalf("反审核失败: %v", err)
	}
	if got := stockQty(t, db, goods, src, 0); got != 4_000 {
		t.Errorf("反审核后源仓应回补到 4000，实际 %d", got)
	}
	if got := stockQty(t, db, goods, dst, 0); got != 0 {
		t.Errorf("未收货的调拨反审核后目标仓仍应为 0，实际 %d", got)
	}
	var open, cancelled int64
	if err := db.Model(&StockTransit{}).Where("tenant_id = ? AND doc_id = ? AND status = ?", dbtest.TenantID, int64(tr.ID), transitInTransit).Count(&open).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&StockTransit{}).Where("tenant_id = ? AND doc_id = ? AND status = ?", dbtest.TenantID, int64(tr.ID), transitCancelled).Count(&cancelled).Error; err != nil {
		t.Fatal(err)
	}
	if open != 0 || cancelled != 1 {
		t.Errorf("反审核后应在途 0 条、取消 1 条，实际 open=%d cancelled=%d", open, cancelled)
	}
	if _, err := svc.DoDocAction(testCtx(), tr.ID, docflow.ActionFinish, AuditOptions{Scope: allScope()}); err == nil {
		t.Fatal("草稿状态的调拨单竟然能收货")
	}
	requireBalanced(t, svc)
}

// TestStockDocSkuHydrates 库存单据明细同样回带规格，详情页不再只显示商品名。
func TestStockDocSkuHydrates(t *testing.T) {
	db := dbtest.Open(t)
	svc := NewService(db)
	goods := mkGoods(t, db, "G-SKU-DOC", "规格商品", costMovingAvg, 0)
	wh := mkWarehouse(t, db, "W-SKU-DOC")
	skuID, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO biz_goods_sku (id, tenant_id, goods_id, code, spec, bar_code, status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)`, int64(skuID), dbtest.TenantID, int64(goods), "BLUE", "蓝色", "", "1", now, now).Error; err != nil {
		t.Fatalf("插入规格失败: %v", err)
	}
	v := saveDocOK(t, svc, DocForm{
		DocDate: MakeDate(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)),
		DocType: docOtherIn, WarehouseID: wh,
		Items: []DocItemForm{{GoodsID: goods, SKUID: skuID, QtyMilli: 1000, CostMicro: 100000, UnitPriceMicro: 100000}},
	})
	got, err := svc.GetDoc(testCtx(), v.ID, allScope())
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if len(got.Items) != 1 || got.Items[0].SkuCode != "BLUE" || got.Items[0].SkuSpec != "蓝色" {
		t.Fatalf("规格未回带: %+v", got.Items)
	}
}
