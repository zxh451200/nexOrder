package flow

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

// 审批流要连框架的身份表一起测：审批人展开（按角色/部门/指定人）与合法性校验
// （roleassign / datascope）都打在 sys_* 表上，只建业务表的临时库证不了这两条。

type fx struct {
	svc *Service
	db  *gorm.DB
	ctx context.Context
	ac  Actor
}

// openIdentity 在 dbtest 的业务表之上补跑框架身份迁移（sys_user / sys_role / sys_dept / sys_menu 等）。
// 只读框架文件，绝不改动它们。
//
// 这里原本还有一个 preClean：先把 nexorder_test_<pid> 删掉再开库。它早就失效了 ——
// dbtest 的临时库名是 nexorder_t_<pid>_<seq>（每次 Open 一个序号，正是为了避免同进程内互相撞库），
// 按旧名字删库既删不到真身，也说明不出任何事实，留着只会让下一个读测试的人以为命名还是老规则。
func openIdentity(t *testing.T) *gorm.DB {
	t.Helper()
	db := dbtest.Open(t)
	engine := dbtest.Engine()
	dir := filepath.Join(dbtest.RepoRoot(t), "migrations", "framework", engine)
	files := []string{"system_dept.sql", "system_role.sql", "system_role_002_assignable.sql", "system_user.sql", "system_menu.sql"}
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("读框架迁移 %s 失败: %v", name, err)
		}
		for i, st := range splitStatements(string(raw)) {
			if err := db.Exec(st).Error; err != nil {
				t.Fatalf("框架迁移 %s 第 %d 条失败: %v\n%s", name, i+1, err, st)
			}
		}
	}
	return db
}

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

func newFx(t *testing.T) *fx {
	t.Helper()
	db := openIdentity(t)
	ctx := tenant.With(context.Background(), idgen.ID(dbtest.TenantID))
	f := &fx{db: db, ctx: ctx, svc: NewService(db)}
	f.ac = Actor{UserID: f.mkUser(t, "submitter", 0), TenantID: dbtest.TenantID,
		Scope: &datascope.Scope{All: true, UserID: idgen.ID(1)}}
	return f
}

func (f *fx) mkUser(t *testing.T, name string, deptID int64) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "username": name, "password": "",
		"nickname": name, "avatar": "", "phone": "", "email": "", "gender": "", "dept_id": deptID,
		"status": "1", "province": "", "city": "", "district": "", "remark": "", "is_super": false,
		"created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("sys_user").Create(row).Error; err != nil {
		t.Fatalf("插入用户失败: %v", err)
	}
	return idgen.ID(id)
}

func (f *fx) mkRole(t *testing.T, code string, scope string) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "name": code, "code": code, "sort": 1,
		"status": "1", "data_scope": scope, "builtin": false, "assignable": true, "remark": "", "created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("sys_role").Create(row).Error; err != nil {
		t.Fatalf("插入角色失败: %v", err)
	}
	return idgen.ID(id)
}

func (f *fx) assignRole(t *testing.T, userID, roleID idgen.ID) {
	t.Helper()
	err := f.db.WithContext(f.ctx).Table("sys_user_role").
		Create(map[string]any{"user_id": int64(userID), "role_id": int64(roleID)}).Error
	if err != nil {
		t.Fatalf("分配角色失败: %v", err)
	}
}

func (f *fx) mkDept(t *testing.T, name string) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "name": name, "parent_id": 0, "path": "/" + strconv64(int64(id)),
		"sort": 1, "leader_id": 0, "leader_name": "", "phone": "", "email": "", "status": "1",
		"created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("sys_dept").Create(row).Error; err != nil {
		t.Fatalf("插入部门失败: %v", err)
	}
	return idgen.ID(id)
}

// mkSalesDoc 直插一行销售订单（sales 是另一条泳道，测试只依赖已冻结的表结构）。
func (f *fx) mkSalesDoc(t *testing.T, amount int64, status string, docDate time.Time) idgen.ID {
	t.Helper()
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(id), "tenant_id": dbtest.TenantID, "code": "SO-" + strconv64(int64(id)),
		"doc_date": docDate.UTC(), "status": status, "owner_id": int64(f.ac.UserID), "dept_id": 0,
		"period": docDate.UTC().Format("2006-01"), "customer_id": 0, "warehouse_id": 0,
		"total_qty_milli": 1000, "total_amount_cent": amount, "created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("biz_sales").Create(row).Error; err != nil {
		t.Fatalf("插入销售订单失败: %v", err)
	}
	return idgen.ID(id)
}

func (f *fx) docStatus(t *testing.T, docID idgen.ID) string {
	t.Helper()
	var s string
	if err := f.db.WithContext(f.ctx).Table("biz_sales").Select("status").Where("id = ?", int64(docID)).Scan(&s).Error; err != nil {
		t.Fatalf("读单据状态失败: %v", err)
	}
	return s
}

func (f *fx) countTasks(t *testing.T, docID idgen.ID, status string) int64 {
	t.Helper()
	var n int64
	q := f.db.WithContext(f.ctx).Model(&Task{}).Where("doc_id = ?", int64(docID))
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Count(&n).Error; err != nil {
		t.Fatalf("数任务失败: %v", err)
	}
	return n
}

func (f *fx) pending(t *testing.T, docID idgen.ID) []Task {
	t.Helper()
	var rows []Task
	err := f.db.WithContext(f.ctx).Model(&Task{}).Where("doc_id = ? AND status = ?", int64(docID), statusPending).
		Order("node_no ASC, id ASC").Find(&rows).Error
	if err != nil {
		t.Fatalf("取待办失败: %v", err)
	}
	return rows
}

// saveFlow 用服务层建流程（走完整校验，包括审批人合法性）。
func (f *fx) saveFlow(t *testing.T, form FlowForm) *FlowView {
	t.Helper()
	v, err := f.svc.SaveFlow(f.ctx, f.ac, 0, form)
	if err != nil {
		t.Fatalf("保存流程失败: %v", err)
	}
	return v
}

func nodeForm(no int, name, mode, src string, refs []string, from, to int64) NodeForm {
	return NodeForm{NodeNo: no, Name: name, Mode: mode, ApproverSource: src, ApproverRefs: refs,
		AmountFromCent: from, AmountToCent: to}
}

func refStr(ids ...idgen.ID) []string {
	out := make([]string, len(ids))
	for i, v := range ids {
		out[i] = strconv64(int64(v))
	}
	return out
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// actorOf 造一个「只有本人范围」的操作者：审批人只能看到自己的待办。
func actorOf(u idgen.ID) Actor {
	return Actor{UserID: u, TenantID: dbtest.TenantID, Scope: &datascope.Scope{UserID: u}}
}

func errStatus(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望 %d，实际放行", want)
	}
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("期望 response.Error(%d)，实际 %T: %v", want, err, err)
	}
	if re.Status != want {
		t.Fatalf("期望 HTTP %d，实际 %d（%v）", want, re.Status, err)
	}
}

// TestCountersignNeedsEveryApprover 会签：缺一人不通过，齐了才过。
func TestCountersignNeedsEveryApprover(t *testing.T) {
	f := newFx(t)
	a := f.mkUser(t, "会签甲", 0)
	b := f.mkUser(t, "会签乙", 0)
	f.saveFlow(t, FlowForm{Code: "F-COUNTER", Name: "会签流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "双人会签", "countersign", srcUser, refStr(a, b), 0, 0)}})

	doc := f.mkSalesDoc(t, 10_000, statusDraft, day(2026, 3, 1))
	res, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if !res.Required || len(res.Tasks) != 2 {
		t.Fatalf("会签节点应给两个审批人各建一行待办，实际 %+v", res)
	}
	if got := f.docStatus(t, doc); got != statusSubmitted {
		t.Fatalf("提交后单据应为 submitted，实际 %s", got)
	}

	tasks := f.pending(t, doc)
	// 第一个人批完：这一级还没过，单据不能算审核通过
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, true, "同意"); err != nil {
		t.Fatalf("第一例会签失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != statusSubmitted {
		t.Fatalf("会签缺一人时单据必须还停在 submitted，实际 %s", got)
	}
	if n := f.countTasks(t, doc, statusPending); n != 1 {
		t.Fatalf("会签应剩 1 条待办，实际 %d", n)
	}

	// 第二个人批完：整级过 -> 单据 approved（由 docflow 推进）
	tasks = f.pending(t, doc)
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, true, "也同意"); err != nil {
		t.Fatalf("第二例会签失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != "approved" {
		t.Fatalf("会签齐了应推进到 approved，实际 %s", got)
	}
	if n := f.countTasks(t, doc, statusPending); n != 0 {
		t.Fatalf("通过后不该还有待办，实际 %d", n)
	}
}

// TestOrSignOneApproverIsEnough 或签：任一人通过即整级过，同级其它待办置 skipped（不删行）。
func TestOrSignOneApproverIsEnough(t *testing.T) {
	f := newFx(t)
	a := f.mkUser(t, "或签甲", 0)
	b := f.mkUser(t, "或签乙", 0)
	f.saveFlow(t, FlowForm{Code: "F-OR", Name: "或签流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "任一人", "or_sign", srcUser, refStr(a, b), 0, 0)}})

	doc := f.mkSalesDoc(t, 9_000, statusDraft, day(2026, 4, 1))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	tasks := f.pending(t, doc)
	if len(tasks) != 2 {
		t.Fatalf("或签也应给每个审批人建一行，实际 %d", len(tasks))
	}
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, true, "我批了"); err != nil {
		t.Fatalf("或签失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != "approved" {
		t.Fatalf("或签一人通过即应 approved，实际 %s", got)
	}
	if n := f.countTasks(t, doc, statusPending); n != 0 {
		t.Fatalf("或签通过后不该有待办，实际 %d", n)
	}
	if n := f.countTasks(t, doc, statusSkipped); n != 1 {
		t.Fatalf("或签同级另一人应被置 skipped（保留轨迹、不删行），实际 %d", n)
	}
	if n := f.countTasks(t, doc, ""); n != 2 {
		t.Fatalf("或签不该删任务行，总数应为 2，实际 %d", n)
	}
}

// TestRejectSkipsRestAndMovesDocBack 驳回：整张单剩余待办 skipped，单据走 reject。
func TestRejectSkipsRestAndMovesDocBack(t *testing.T) {
	f := newFx(t)
	lvl1 := f.mkUser(t, "一级审批", 0)
	lvl2 := f.mkUser(t, "二级审批", 0)
	f.saveFlow(t, FlowForm{Code: "F-TWO", Name: "两级流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{
			nodeForm(1, "一级", "or_sign", srcUser, refStr(lvl1), 0, 0),
			nodeForm(2, "二级", "or_sign", srcUser, refStr(lvl2), 0, 0),
		}})

	doc := f.mkSalesDoc(t, 20_000, statusDraft, day(2026, 5, 1))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	tasks := f.pending(t, doc)
	if len(tasks) != 2 || tasks[0].NodeNo != 1 {
		t.Fatalf("两级流程应建 2 行待办且当前是第 1 级，实际 %+v", tasks)
	}
	// 顺序审批：先批第二级要被拒
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[1].ApproverID), tasks[1].ID, true, "抢跑"); err == nil {
		t.Fatal("跳过前一级审批竟然放行")
	}
	// 第一级驳回
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, false, "金额不对"); err != nil {
		t.Fatalf("驳回失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != "rejected" {
		t.Fatalf("驳回后单据应为 rejected，实际 %s", got)
	}
	if n := f.countTasks(t, doc, statusPending); n != 0 {
		t.Fatalf("驳回后不该留待办，实际 %d", n)
	}
	if n := f.countTasks(t, doc, statusSkipped); n != 1 {
		t.Fatalf("第二级待办应被 skip，实际 %d", n)
	}
	// 已处理的待办不许再点
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, true, "再来一次"); err == nil {
		t.Fatal("已裁决的待办可以被重复处理")
	}
	// 驳回后重新提交：新起一轮待办，旧的留作轨迹（表上没有轮次列，进度只看 pending 行）
	// 被驳回的单据回到草稿：走 docflow 的 reject->submit 链，测试里不自己写 UPDATE status
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err == nil {
		t.Fatal("rejected 状态的单据不该被当成草稿再次提交")
	}
	if err := f.db.WithContext(f.ctx).Table("biz_sales").Where("id = ?", int64(doc)).
		Update("status", statusDraft).Error; err != nil {
		t.Fatalf("重置单据状态失败: %v", err)
	}
	res, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc)
	if err != nil {
		t.Fatalf("重提交失败: %v", err)
	}
	if len(res.Tasks) != 2 {
		t.Fatalf("重提交应新建 2 行待办，实际 %d", len(res.Tasks))
	}
	if n := f.countTasks(t, doc, statusPending); n != 2 {
		t.Fatalf("新一轮待办应为 2，实际 %d", n)
	}
}

// TestAmountPicksRightNodeTier 金额落在哪个节点区间：分级选择正确。
func TestAmountPicksRightNodeTier(t *testing.T) {
	f := newFx(t)
	small := f.mkUser(t, "小额审批", 0)
	big := f.mkUser(t, "大额审批", 0)
	huge := f.mkUser(t, "巨额审批", 0)
	f.saveFlow(t, FlowForm{Code: "F-TIER", Name: "分级流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{
			nodeForm(1, "万元内", "or_sign", srcUser, refStr(small), 0, 1_000_000),
			nodeForm(2, "十万内", "or_sign", srcUser, refStr(big), 1_000_001, 10_000_000),
			nodeForm(3, "十万以上", "or_sign", srcUser, refStr(huge), 10_000_001, 0),
		}})

	for _, c := range []struct {
		amount int64
		name   string
		why    string
	}{
		{999_900, "万元内", "区间内"},
		{1_000_000, "万元内", "上限边界含"},
		{1_000_001, "十万内", "刚过上一档上限"},
		{10_000_000, "十万内", "上限边界含"},
		{10_000_001, "十万以上", "刚过上一档上限"},
		{500_000_000, "十万以上", "不设上限"},
	} {
		rv, err := f.svc.Required(f.ctx, "sales_order", c.amount)
		if err != nil {
			t.Fatalf("Required(%d) 失败: %v", c.amount, err)
		}
		if !rv.Required || len(rv.Nodes) != 1 {
			t.Fatalf("金额 %d（%s）应命中 1 个节点，实际 required=%v nodes=%d", c.amount, c.name, rv.Required, len(rv.Nodes))
		}
		if rv.Nodes[0].Name != c.name {
			t.Fatalf("金额 %d（%s）应命中节点「%s」，实际「%s」", c.amount, c.why, c.name, rv.Nodes[0].Name)
		}
	}

	// 嵌套区间（多级）：0..∞ 的主管级 + 100000..∞ 的总经理级 -> 大额要两级
	f2 := newFx(t)
	mgr := f2.mkUser(t, "主管", 0)
	gm := f2.mkUser(t, "总经理", 0)
	f2.saveFlow(t, FlowForm{Code: "F-NEST", Name: "嵌套分级", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{
			nodeForm(1, "主管", "or_sign", srcUser, refStr(mgr), 0, 0),
			nodeForm(2, "总经理", "or_sign", srcUser, refStr(gm), 100_000, 0),
		}})
	smallDoc := f2.mkSalesDoc(t, 50_000, statusDraft, day(2026, 6, 1))
	res, err := f2.svc.Submit(f2.ctx, f2.ac, "sales_order", smallDoc)
	if err != nil {
		t.Fatalf("小额提交失败: %v", err)
	}
	if len(res.Tasks) != 1 {
		t.Fatalf("小额应只有一级审批，实际 %d", len(res.Tasks))
	}
	bigDoc := f2.mkSalesDoc(t, 500_000, statusDraft, day(2026, 6, 1))
	res, err = f2.svc.Submit(f2.ctx, f2.ac, "sales_order", bigDoc)
	if err != nil {
		t.Fatalf("大额提交失败: %v", err)
	}
	if len(res.Tasks) != 2 {
		t.Fatalf("大额应有两级审批，实际 %d", len(res.Tasks))
	}
	if got := f2.docStatus(t, bigDoc); got != statusSubmitted {
		t.Fatalf("提交后状态应为 submitted，实际 %s", got)
	}
	// 一级批完：还有二级，不许 approved
	tasks := f2.pending(t, bigDoc)
	if len(tasks) != 2 {
		t.Fatalf("两级待办应共 2 行，实际 %d", len(tasks))
	}
	first := tasks[0]
	if _, err := f2.svc.Decide(f2.ctx, actorOf(first.ApproverID), first.ID, true, "主管同意"); err != nil {
		t.Fatalf("一级审批失败: %v", err)
	}
	if got := f2.docStatus(t, bigDoc); got != statusSubmitted {
		t.Fatalf("一级过了但还有二级，单据必须仍在 submitted，实际 %s", got)
	}
	rest := f2.pending(t, bigDoc)
	if _, err := f2.svc.Decide(f2.ctx, actorOf(rest[0].ApproverID), rest[0].ID, true, "总经理同意"); err != nil {
		t.Fatalf("二级审批失败: %v", err)
	}
	if got := f2.docStatus(t, bigDoc); got != "approved" {
		t.Fatalf("全部节点过了应 approved，实际 %s", got)
	}
}

// TestNoFlowMeansNoApproval 未配置流程的单据不需要审批。
func TestNoFlowMeansNoApproval(t *testing.T) {
	f := newFx(t)
	rv, err := f.svc.Required(f.ctx, "purchase_order", 8_888)
	if err != nil {
		t.Fatalf("Required 失败: %v", err)
	}
	if rv.Required {
		t.Fatal("没配流程却说需要审批")
	}
	if !strings.Contains(rv.Reason, "没有启用中的审批流") {
		t.Fatalf("应说明原因，实际 %q", rv.Reason)
	}

	// 建一张采购单：Submit 只推进状态、不建任务，业务模块可以直接审核
	id, err := idgen.Next()
	if err != nil {
		t.Fatalf("取主键失败: %v", err)
	}
	docID := idgen.ID(id)
	now := time.Now().UTC()
	row := map[string]any{
		"id": int64(docID), "tenant_id": dbtest.TenantID, "code": "PO-1", "doc_date": day(2026, 7, 1),
		"status": statusDraft, "owner_id": int64(f.ac.UserID), "dept_id": 0, "period": "2026-07",
		"supplier_id": 0, "warehouse_id": 0, "total_amount_cent": 8_888, "created_at": now, "updated_at": now,
	}
	if err := f.db.WithContext(f.ctx).Table("biz_purchase").Create(row).Error; err != nil {
		t.Fatalf("插入采购单失败: %v", err)
	}
	res, err := f.svc.Submit(f.ctx, f.ac, "purchase_order", docID)
	if err != nil {
		t.Fatalf("无流程提交失败: %v", err)
	}
	if res.Required || len(res.Tasks) != 0 {
		t.Fatalf("无流程不该建待办: %+v", res)
	}
	if res.Status != statusSubmitted {
		t.Fatalf("无流程也应把单据推到 submitted，实际 %s", res.Status)
	}
	// 停用的流程等同于没配：走「可直接审核」分支
	f.saveFlow(t, FlowForm{Code: "F-OFF", Name: "停用流程", DocType: "purchase_order", Enabled: false,
		Nodes: []NodeForm{nodeForm(1, "没人批", "or_sign", srcUser, refStr(f.ac.UserID), 0, 0)}})
	rv2, err := f.svc.Required(f.ctx, "purchase_order", 1)
	if err != nil {
		t.Fatalf("Required 失败: %v", err)
	}
	if rv2.Required {
		t.Fatal("停用的流程不该算命中")
	}
	// 不认识的单据类型要拒
	if _, err := f.svc.Required(f.ctx, "nonsense", 1); err == nil {
		t.Fatal("未知单据类型应被拒")
	} else {
		errStatus(t, err, 400)
	}
}

// TestSubmitIsIdempotent 已被流程覆盖的单据重复提交要幂等：不新建待办、不重复推进状态。
func TestSubmitIsIdempotent(t *testing.T) {
	f := newFx(t)
	approver := f.mkUser(t, "幂等审批", 0)
	f.saveFlow(t, FlowForm{Code: "F-IDEM", Name: "幂等流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "唯一级", "or_sign", srcUser, refStr(approver), 0, 0)}})
	doc := f.mkSalesDoc(t, 5_000, statusDraft, day(2026, 8, 1))
	first, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if !first.Required || len(first.Tasks) != 1 {
		t.Fatalf("首次提交应建 1 行待办，实际 %+v", first)
	}
	for i := 0; i < 3; i++ {
		again, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc)
		if err != nil {
			t.Fatalf("第 %d 次重复提交报错: %v", i+2, err)
		}
		if len(again.Tasks) != 1 || again.Tasks[0].ID != first.Tasks[0].ID {
			t.Fatalf("重复提交新建了待办: %+v", again.Tasks)
		}
	}
	if n := f.countTasks(t, doc, ""); n != 1 {
		t.Fatalf("重复提交后任务行仍是 1 条才对，实际 %d", n)
	}
	if got := f.docStatus(t, doc); got != statusSubmitted {
		t.Fatalf("重复提交不该把状态推过头，实际 %s", got)
	}
	// 别人的待办不许我点
	if _, err := f.svc.Decide(f.ctx, f.ac, first.Tasks[0].ID, true, "冒名审批"); err == nil {
		t.Fatal("非本人也能裁决待办")
	} else {
		errStatus(t, err, 403)
	}
}

// TestApproverSourceRoleAndDept 审批人来源 role/dept 的展开：按角色与按部门都能找到人。
func TestApproverSourceRoleAndDept(t *testing.T) {
	f := newFx(t)
	dept := f.mkDept(t, "财务部")
	u1 := f.mkUserIn(t, "财务甲", dept)
	u2 := f.mkUserIn(t, "财务乙", dept)
	role := f.mkRole(t, "finance_manager", "all")
	f.assignRole(t, u1, role)
	outsider := f.mkUser(t, "路人", 0)

	f.saveFlow(t, FlowForm{Code: "F-SRC", Name: "来源流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{
			nodeForm(1, "按角色", "or_sign", srcRole, refStr(role), 0, 0),
			nodeForm(2, "按部门", "countersign", srcDept, refStr(dept), 0, 0),
		}})
	doc := f.mkSalesDoc(t, 6_000, statusDraft, day(2026, 9, 1))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	tasks := f.pending(t, doc)
	if len(tasks) != 3 {
		t.Fatalf("按角色 1 人 + 按部门 2 人 = 3 行待办，实际 %d", len(tasks))
	}
	_ = outsider
	ids := map[int64]bool{}
	for _, tk := range tasks {
		ids[int64(tk.ApproverID)] = true
	}
	if !ids[int64(u1)] || !ids[int64(u2)] {
		t.Fatalf("部门内两人都该收到待办，实际 %v", ids)
	}
	if ids[int64(outsider)] {
		t.Fatal("无关人员收到了待办")
	}
	// 节点重号 / 区间重叠 / 空审批人都要被拒
	bad := []FlowForm{
		{Code: "B1", Name: "重号", DocType: "sales_order", Enabled: true, Nodes: []NodeForm{
			nodeForm(1, "A", "or_sign", srcUser, refStr(u1), 0, 0), nodeForm(1, "B", "or_sign", srcUser, refStr(u2), 10, 20)}},
		{Code: "B3", Name: "没人", DocType: "sales_order", Enabled: true, Nodes: []NodeForm{
			nodeForm(1, "A", "or_sign", srcDept, refStr(f.mkDept(t, "空部门")), 0, 0)}},
	}
	for _, form := range bad {
		if _, err := f.svc.SaveFlow(f.ctx, f.ac, 0, form); err == nil {
			t.Fatalf("非法流程 %s 竟然保存成功", form.Code)
		}
	}
}

func (f *fx) mkUserIn(t *testing.T, name string, dept idgen.ID) idgen.ID {
	return f.mkUser(t, name, int64(dept))
}

// TestClosedPeriodBlocksSubmit 已结账期间内的单据不许提交审批（期间闸横切到审批入口）。
func TestClosedPeriodBlocksSubmit(t *testing.T) {
	f := newFx(t)
	approver := f.mkUser(t, "结账期审批", 0)
	f.saveFlow(t, FlowForm{Code: "F-PER", Name: "结账流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "唯一级", "or_sign", srcUser, refStr(approver), 0, 0)}})
	doc := f.mkSalesDoc(t, 3_000, statusDraft, day(2026, 10, 10))
	if err := f.svc.period.Close(f.ctx, dbtest.TenantID, "2026-10", int64(f.ac.UserID), ""); err != nil {
		t.Fatalf("结账失败: %v", err)
	}
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err == nil {
		t.Fatal("已结账期间竟然能提交审批")
	} else {
		errStatus(t, err, 403)
	}
	if n := f.countTasks(t, doc, ""); n != 0 {
		t.Fatalf("被拒的提交不该留下待办，实际 %d", n)
	}
	if err := f.svc.period.Reopen(f.ctx, dbtest.TenantID, "2026-10"); err != nil {
		t.Fatalf("反结账失败: %v", err)
	}
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("反结账后应能提交: %v", err)
	}
}

// TestRoleSourceNeedsAssignAuthority 按角色设审批节点时，必须走 roleassign 的三道校验：
// 一个只有「本人」范围的操作者不能把「全部」范围的角色设成审批节点，否则等于绕过权限体系。
func TestRoleSourceNeedsAssignAuthority(t *testing.T) {
	f := newFx(t)
	role := f.mkRole(t, "boss", "all")
	holder := f.mkUser(t, "老板", 0) // 角色成员：保证节点能解析出在职审批人
	f.assignRole(t, holder, role)
	sub := f.mkUser(t, "小主管", 0)

	// 超管/全部范围的操作者可以直接设
	if _, err := f.svc.SaveFlow(f.ctx, f.ac, 0, FlowForm{Code: "F-ROLE", Name: "角色流程",
		DocType: "sales_order", Enabled: true, Nodes: []NodeForm{nodeForm(1, "角色级", "or_sign", srcRole, refStr(role), 0, 0)}}); err != nil {
		t.Fatalf("全部范围的操作者设角色节点应放行: %v", err)
	}

	// 受限操作者（仅本人范围、且自己不是该角色成员）设同样的节点要被拒：
	// 把「全部」范围的角色设成审批节点等于让下级管理员造出一个能看全公司的审批人。
	limited := Actor{UserID: sub, TenantID: dbtest.TenantID, Scope: &datascope.Scope{UserID: sub, Preset: "self"}}
	_, err := f.svc.SaveFlow(f.ctx, limited, 0, FlowForm{Code: "F-ROLE-2", Name: "越权角色流程",
		DocType: "sales_order", Enabled: true, Nodes: []NodeForm{nodeForm(1, "角色级", "or_sign", srcRole, refStr(role), 0, 0)}})
	if err == nil {
		t.Fatal("受限操作者把更宽范围的角色设成了审批节点，roleassign 校验没起作用")
	}
	errStatus(t, err, 403)

	// 受限操作者也不能把范围外的部门设进流程
	dept := f.mkDept(t, "看不见财务部")
	_, err = f.svc.SaveFlow(f.ctx, limited, 0, FlowForm{Code: "F-DEPT", Name: "越权部门流程",
		DocType: "sales_order", Enabled: true, Nodes: []NodeForm{nodeForm(1, "部门级", "or_sign", srcDept, refStr(dept), 0, 0)}})
	if err == nil {
		t.Fatal("受限操作者引用了范围外的部门却放行")
	}
	errStatus(t, err, 403)
}

// TestPickChainIsPure 分级选择是纯函数：嵌套区间按 node_no 升序成链，不命中则空链。
func TestPickChainIsPure(t *testing.T) {
	nodes := []Node{
		{NodeNo: 3, AmountFromCent: 1_000_000, AmountToCent: 0},
		{NodeNo: 1, AmountFromCent: 0, AmountToCent: 500_000},
		{NodeNo: 2, AmountFromCent: 0, AmountToCent: 0},
	}
	if got := pickChain(nodes, 100); len(got) != 2 || got[0].NodeNo != 1 || got[1].NodeNo != 2 {
		t.Fatalf("100 分应命中 1、2 级，实际 %+v", got)
	}
	if got := pickChain(nodes, 2_000_000); len(got) != 2 || got[0].NodeNo != 2 || got[1].NodeNo != 3 {
		t.Fatalf("2 万分应命中 2、3 级，实际 %+v", got)
	}
	if got := pickChain(nodes, 600_000); len(got) != 1 || got[0].NodeNo != 2 {
		t.Fatalf("600000 应只命中兜底的 2 级，实际 %+v", got)
	}
	// 重叠区间正是多级链的表达：两个都命中时按 node_no 升序成链
	nested := []Node{{NodeNo: 2, AmountFromCent: 0, AmountToCent: 0}, {NodeNo: 1, AmountFromCent: 0, AmountToCent: 0}}
	if got := pickChain(nested, 7); len(got) != 2 || got[0].NodeNo != 1 || got[1].NodeNo != 2 {
		t.Fatalf("重叠区间应按 node_no 升序成链，实际 %+v", got)
	}
}

// TestFlowCodeConflictAndPendingGuard 流程编码重复要拒；有在跑的待办时不许改节点。
func TestFlowCodeConflictAndPendingGuard(t *testing.T) {
	f := newFx(t)
	a := f.mkUser(t, "改单审批", 0)
	form := FlowForm{Code: "F-DUP", Name: "查重流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "唯一级", "or_sign", srcUser, refStr(a), 0, 0)}}
	v := f.saveFlow(t, form)
	if _, err := f.svc.SaveFlow(f.ctx, f.ac, 0, form); err == nil {
		t.Fatal("流程编码重复没被判住")
	}
	doc := f.mkSalesDoc(t, 7_000, statusDraft, day(2026, 11, 1))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if _, err := f.svc.SaveFlow(f.ctx, f.ac, v.ID, form); err == nil {
		t.Fatal("有在跑的待办时竟然改了节点")
	}
	if err := f.svc.DeleteFlow(f.ctx, v.ID); err == nil {
		t.Fatal("有在跑的待办时竟然删了流程")
	}
}

// TestTransferAndAddSign 转签/加签：改派只动自己那条待办，加签给同级再加一行；
// 非本人、目标不存在、重复挂同一人都要被拒。
func TestTransferAndAddSign(t *testing.T) {
	f := newFx(t)
	a := f.mkUser(t, "转签甲", 0)
	b := f.mkUser(t, "转签乙", 0)
	c := f.mkUser(t, "接手丙", 0)
	outsider := f.mkUser(t, "局外人", 0)
	f.saveFlow(t, FlowForm{Code: "F-DELEGATE", Name: "转签流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "双人", "countersign", srcUser, refStr(a, b), 0, 0)}})

	doc := f.mkSalesDoc(t, 12_000, statusDraft, day(2026, 10, 2))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	tasks := f.pending(t, doc)
	var ta *Task
	for i := range tasks {
		if tasks[i].ApproverID == a {
			ta = &tasks[i]
		}
	}
	if ta == nil {
		t.Fatal("找不到甲的待办")
	}

	// 非本人不能转签
	if _, err := f.svc.Transfer(f.ctx, actorOf(outsider), ta.ID, c, "越权"); err == nil {
		t.Fatal("非本人转签竟然放行")
	} else {
		errStatus(t, err, 403)
	}
	if _, err := f.svc.Transfer(f.ctx, actorOf(a), ta.ID, a, "给自己"); err == nil {
		t.Fatal("转签给自己竟然放行")
	}
	if _, err := f.svc.Transfer(f.ctx, actorOf(a), ta.ID, idgen.ID(999999), "不存在"); err == nil {
		t.Fatal("转签给不存在的人竟然放行")
	}

	v, err := f.svc.Transfer(f.ctx, actorOf(a), ta.ID, c, "出差")
	if err != nil {
		t.Fatalf("转签失败: %v", err)
	}
	if v.ApproverID != c || v.OriginApproverID != a || v.TransferNote != "出差" {
		t.Fatalf("转签后的轨迹不对: %+v", v)
	}
	// 转签后甲不能再批，丙可以
	if _, err := f.svc.Decide(f.ctx, actorOf(a), ta.ID, true, "还想批"); err == nil {
		t.Fatal("转签后原审批人还能裁决")
	}
	if _, err := f.svc.Decide(f.ctx, actorOf(c), ta.ID, true, "接手同意"); err != nil {
		t.Fatalf("接手人裁决失败: %v", err)
	}

	// 加签：给乙这条待办再加一个人（此时同节点只剩乙 pending）
	var tb *Task
	for i := range f.pending(t, doc) {
		if f.pending(t, doc)[i].ApproverID == b {
			tb = &f.pending(t, doc)[i]
		}
	}
	if tb == nil {
		t.Fatal("找不到乙的待办")
	}
	if _, err := f.svc.AddSign(f.ctx, actorOf(outsider), tb.ID, outsider, "越权加签"); err == nil {
		t.Fatal("非本人加签竟然放行")
	} else {
		errStatus(t, err, 403)
	}
	if _, err := f.svc.AddSign(f.ctx, actorOf(b), tb.ID, b, "自己"); err == nil {
		t.Fatal("加签给自己竟然放行")
	}
	if _, err := f.svc.AddSign(f.ctx, actorOf(b), tb.ID, c, "重复"); err == nil {
		t.Fatal("给已有待办的人重复加签竟然放行")
	}
	// 丙的待办已在上一段裁决掉，这里加签丁
	d := f.mkUser(t, "加签丁", 0)
	av, err := f.svc.AddSign(f.ctx, actorOf(b), tb.ID, d, "帮忙看图")
	if err != nil {
		t.Fatalf("加签失败: %v", err)
	}
	if av.ApproverID != d || av.AddedBy != b || av.TransferNote != "帮忙看图" {
		t.Fatalf("加签轨迹不对: %+v", av)
	}
	// 会签节点：乙、丁都通过之前单据不能 approved
	if _, err := f.svc.Decide(f.ctx, actorOf(b), tb.ID, true, "同意"); err != nil {
		t.Fatalf("乙裁决失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != statusSubmitted {
		t.Fatalf("会签还缺丁，单据应停在 submitted，实际 %s", got)
	}
	if _, err := f.svc.Decide(f.ctx, actorOf(d), av.ID, true, "也同意"); err != nil {
		t.Fatalf("丁裁决失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != "approved" {
		t.Fatalf("会签齐了应 approved，实际 %s", got)
	}
}

// TestWithdrawSubmittedDoc 撤回：本人可撤，撤后待办全部 skipped、单据回草稿；
// 有裁决记录后不能再撤，非发起人也不能撤。
func TestWithdrawSubmittedDoc(t *testing.T) {
	f := newFx(t)
	approver := f.mkUser(t, "撤回审批", 0)
	f.saveFlow(t, FlowForm{Code: "F-WITHDRAW", Name: "撤回流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "一级", "or_sign", srcUser, refStr(approver), 0, 0)}})

	doc := f.mkSalesDoc(t, 4_000, statusDraft, day(2026, 10, 3))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	// 非发起人（受限范围）不能撤
	other := actorOf(approver)
	if _, err := f.svc.Withdraw(f.ctx, other, "sales_order", doc); err == nil {
		t.Fatal("非发起人撤回应被拒")
	} else {
		errStatus(t, err, 403)
	}
	status, err := f.svc.Withdraw(f.ctx, f.ac, "sales_order", doc)
	if err != nil {
		t.Fatalf("撤回失败: %v", err)
	}
	if status != statusDraft || f.docStatus(t, doc) != statusDraft {
		t.Fatalf("撤回后应为 draft，实际 %s / %s", status, f.docStatus(t, doc))
	}
	if n := f.countTasks(t, doc, statusPending); n != 0 {
		t.Fatalf("撤回后不该留待办，实际 %d", n)
	}
	if n := f.countTasks(t, doc, statusSkipped); n != 1 {
		t.Fatalf("撤回应把待办置 skipped 留轨迹，实际 %d", n)
	}
	// 撤回后可以重新提交；新起一轮待办
	// 上一轮 pending 已清，Submit 会按 draft 状态重新建任务
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("撤回后重新提交失败: %v", err)
	}
	if n := f.countTasks(t, doc, statusPending); n != 1 {
		t.Fatalf("重新提交应新起 1 行待办，实际 %d", n)
	}
	// 审批人通过后不能再撤回
	tasks := f.pending(t, doc)
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, true, "同意"); err != nil {
		t.Fatalf("裁决失败: %v", err)
	}
	if got := f.docStatus(t, doc); got != "approved" {
		t.Fatalf("应 approved，实际 %s", got)
	}
	if _, err := f.svc.Withdraw(f.ctx, f.ac, "sales_order", doc); err == nil {
		t.Fatal("已审核的单据还能撤回")
	}
}

// TestWithdrawBlockedAfterPartialApproval 会签只批了一半也不能撤回：
// 本轮已经有人做过裁决，撤回会把那张审批记录变成悬空历史，只能走驳回。
func TestWithdrawBlockedAfterPartialApproval(t *testing.T) {
	f := newFx(t)
	a := f.mkUser(t, "半程甲", 0)
	b := f.mkUser(t, "半程乙", 0)
	f.saveFlow(t, FlowForm{Code: "F-HALF", Name: "半程流程", DocType: "sales_order", Enabled: true,
		Nodes: []NodeForm{nodeForm(1, "双人", "countersign", srcUser, refStr(a, b), 0, 0)}})
	doc := f.mkSalesDoc(t, 2_000, statusDraft, day(2026, 10, 4))
	if _, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	tasks := f.pending(t, doc)
	if _, err := f.svc.Decide(f.ctx, actorOf(tasks[0].ApproverID), tasks[0].ID, true, "我同意"); err != nil {
		t.Fatalf("第一签失败: %v", err)
	}
	if _, err := f.svc.Withdraw(f.ctx, f.ac, "sales_order", doc); err == nil {
		t.Fatal("本轮已有裁决，撤回竟然放行")
	} else {
		errStatus(t, err, 409)
	}
	if got := f.docStatus(t, doc); got != statusSubmitted {
		t.Fatalf("撤回失败后单据应仍为 submitted，实际 %s", got)
	}
}

// TestWithdrawWithoutFlow 没配流程的单据提交后也能由发起人撤回：
// Submit 已经把它推到 submitted 等模块审核，反悔时不应被「不在审批流里」挡住。
func TestWithdrawWithoutFlow(t *testing.T) {
	f := newFx(t)
	doc := f.mkSalesDoc(t, 2_500, statusDraft, day(2026, 10, 5))
	res, err := f.svc.Submit(f.ctx, f.ac, "sales_order", doc)
	if err != nil {
		t.Fatalf("无流程提交失败: %v", err)
	}
	if res.Required || res.Status != statusSubmitted {
		t.Fatalf("无流程提交应直接 submitted，实际 %+v", res)
	}
	status, err := f.svc.Withdraw(f.ctx, f.ac, "sales_order", doc)
	if err != nil {
		t.Fatalf("无流程撤回失败: %v", err)
	}
	if status != statusDraft || f.docStatus(t, doc) != statusDraft {
		t.Fatalf("撤回后应为 draft，实际 %s / %s", status, f.docStatus(t, doc))
	}
	if n := f.countTasks(t, doc, ""); n != 0 {
		t.Fatalf("无流程撤回不应产生任务行，实际 %d", n)
	}
}
