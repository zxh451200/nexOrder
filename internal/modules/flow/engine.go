package flow

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 状态取值与 docflow / 字典 biz_doc_status 对齐：本包不定义新状态。
const (
	statusDraft     = docflow.StatusDraft
	statusSubmitted = docflow.StatusSubmitted
)

// Submit 把单据送进审批流：按金额区间选节点，给每个审批人建一行待办。
//
// 三条口径值得写清楚：
//  1. 没配流程（或流程停用、金额没命中任何节点）的单据不卡住：仍然 draft→submitted，
//     由单据自己的模块直接审核——本包的 GET /flow/required 就是给对方判断用的；
//  2. 幂等：已经有在跑的待办时重复提交不新建任务，也不重复推进状态；
//  3. 状态推进只走 docflow.ApplyOnTable，本文件里没有任何 UPDATE status。
func (s *Service) Submit(ctx context.Context, ac Actor, docType string, docID idgen.ID) (*SubmitResult, error) {
	doc, err := s.loadDoc(ctx, ac.TenantID, docType, int64(docID))
	if err != nil {
		return nil, err
	}
	// 期间闸在开事务之前做：bizperiod 用的是连接池句柄，事务里再取一条连接，
	// 小池子（真库测试是 MaxOpenConns(1)）会直接把自己锁死。
	if err := s.period.EnsureOpen(ctx, ac.TenantID, doc.DocDate); err != nil {
		return nil, err
	}

	if pending, e := s.pendingTasks(ctx, docType, docID); e != nil {
		return nil, e
	} else if len(pending) > 0 {
		// 幂等：这张单已经在流程里了，原样返回当前进度
		views, e := s.taskViews(ctx, pending)
		if e != nil {
			return nil, e
		}
		flowName := ""
		if fl, _ := s.flowOf(ctx, docType); fl != nil {
			flowName = fl.Name
		}
		markCurrent(views, minNodeNo(pending))
		return &SubmitResult{Required: true, DocType: docType, DocID: docID, Status: doc.Status, FlowName: flowName, Tasks: views}, nil
	}
	if doc.Status != statusDraft {
		return nil, conflict("只有草稿单据能提交审批，当前状态 " + doc.Status)
	}

	meta := docMetas[docType]
	res := &SubmitResult{DocType: docType, DocID: docID, Tasks: []TaskView{}}

	flow, err := s.flowOf(ctx, docType)
	if err != nil {
		return nil, err
	}
	var chain []Node
	if flow != nil {
		nodes, e := s.nodesOf(ctx, flow.ID)
		if e != nil {
			return nil, e
		}
		chain = pickChain(nodes, doc.AmountCent)
	}
	if flow == nil || len(chain) == 0 {
		// 没配流程 / 金额没命中任何节点：只推进状态，让单据模块自己审
		to, e := s.transitionTo(ctx, ac, meta.Table, int64(doc.ID), statusDraft, docflow.ActionSubmit, doc.DocDate)
		if e != nil {
			return nil, e
		}
		res.Required = false
		res.Status = to
		res.Reason = reasonNoFlow(flow, len(chain))
		return res, nil
	}

	// 展开审批人：任何一个节点解析不出在职审批人都要当场说清楚，
	// 而不是建出一张没人能批的单据把业务卡死。
	type plan struct {
		node  Node
		users []int64
	}
	plans := make([]plan, 0, len(chain))
	for _, n := range chain {
		refs, e := parseIDList(jsonIDs(n.ApproverRefs))
		if e != nil {
			return nil, e
		}
		users, e := s.expandApprovers(ctx, n.ApproverSource, refs)
		if e != nil {
			return nil, e
		}
		if len(users) == 0 {
			return nil, conflict("节点「" + n.Name + "」解析不出在职审批人，无法提交")
		}
		plans = append(plans, plan{node: n, users: users})
	}

	round, err := s.nextRound(ctx, docType, docID)
	if err != nil {
		return nil, err
	}
	rows := make([]Task, 0, len(plans)*4)
	for _, p := range plans {
		for _, u := range p.users {
			t := Task{FlowID: flow.ID, NodeNo: p.node.NodeNo, DocType: docType, DocID: idgen.ID(doc.ID),
				ApproverID: idgen.ID(u), Status: statusPending, Round: round}
			t.TenantID = idgen.ID(ac.TenantID)
			rows = append(rows, t)
		}
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(rows) > 0 {
			if e := tx.Create(&rows).Error; e != nil {
				return e
			}
		}
		// 传 nil guard：期间校验已在开事务前做完，矩阵与条件更新仍然由 docflow 一家管
		to, e := docflow.ApplyOnTable(ctx, tx, nil, meta.Table, int64(doc.ID), statusDraft, docflow.ActionSubmit,
			docflow.Options{TenantID: ac.TenantID, DocDate: doc.DocDate})
		if e != nil {
			return e
		}
		res.Status = to
		return nil
	})
	if err != nil {
		return nil, err
	}
	res.Required = true
	res.FlowName = flow.Name
	views, e := s.taskViews(ctx, rows)
	if e != nil {
		return nil, e
	}
	markCurrent(views, chain[0].NodeNo)
	res.Tasks = views
	return res, nil
}

func reasonNoFlow(flow *Flow, chainLen int) string {
	if flow == nil {
		return "该单据类型没有启用中的审批流，单据可直接审核"
	}
	return "单据金额没有命中任何审批节点，单据可直接审核"
}

// flowOf 取该单据类型启用中的流程。同类多条时按 code 排序取第一条并保持稳定，
// 否则「这张单走哪条流程」每次查询都可能不一样。
func (s *Service) flowOf(ctx context.Context, docType string) (*Flow, error) {
	var rows []Flow
	err := s.db.WithContext(ctx).Model(&Flow{}).
		Where("doc_type = ? AND enabled = ?", docType, true).
		Order("code ASC").Limit(2).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (s *Service) nodesOf(ctx context.Context, flowID idgen.ID) ([]Node, error) {
	var rows []Node
	err := s.db.WithContext(ctx).Where("flow_id = ?", int64(flowID)).Order("node_no ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) pendingTasks(ctx context.Context, docType string, docID idgen.ID) ([]Task, error) {
	var rows []Task
	err := s.db.WithContext(ctx).Model(&Task{}).
		Where("doc_type = ? AND doc_id = ? AND status = ?", docType, int64(docID), statusPending).
		Order("node_no ASC, id ASC").Find(&rows).Error
	return rows, err
}

// transitionTo 是本包在事务之外推进状态的唯一入口：先做期间闸，再把落库交给 docflow.ApplyOnTable。
// 表名永远来自 docMetas 常量表，不接受请求传入。guard 传 nil——期间已经在这里查过了，
// ApplyOnTable 内部不再拿连接池句柄，避免与调用方的事务抢同一条连接。
func (s *Service) transitionTo(ctx context.Context, ac Actor, table string, id int64, from string, action docflow.Action, docDate time.Time) (string, error) {
	if err := s.period.EnsureOpen(ctx, ac.TenantID, docDate); err != nil {
		return "", err
	}
	return docflow.ApplyOnTable(ctx, s.db, nil, table, id, from, action,
		docflow.Options{TenantID: ac.TenantID, DocDate: docDate})
}

// Required 回答「这种单据 / 这个金额要不要走审批」——给 sales/purchase 那些泳道只读用。
// 它不建任务、不改状态，所以也不碰期间闸。
func (s *Service) Required(ctx context.Context, docType string, amountCent int64) (*RequiredView, error) {
	if _, ok := docMetas[docType]; !ok {
		return nil, badReq("审批流不认识这种单据：" + docType + "（可选 " + strings.Join(DocTypes(), ", ") + "）")
	}
	v := &RequiredView{DocType: docType, AmountCent: amountCent, Nodes: []NodeView{}}
	flow, err := s.flowOf(ctx, docType)
	if err != nil {
		return nil, err
	}
	if flow == nil {
		v.Reason = reasonNoFlow(nil, 0)
		return v, nil
	}
	nodes, err := s.nodesOf(ctx, flow.ID)
	if err != nil {
		return nil, err
	}
	chain := pickChain(nodes, amountCent)
	if len(chain) == 0 {
		v.Reason = reasonNoFlow(flow, 0)
		v.FlowID, v.FlowName = flow.ID, flow.Name
		return v, nil
	}
	v.Required = true
	v.FlowID, v.FlowName = flow.ID, flow.Name
	v.Reason = "按金额分级需要 " + strconv.Itoa(len(chain)) + " 级审批"
	v.Nodes = make([]NodeView, len(chain))
	for i := range chain {
		v.Nodes[i] = nodeView(&chain[i], s.approverLabels(ctx, &chain[i]))
	}
	return v, nil
}

// Decide 处理一条待办：校验任务属于该审批人 -> 标记任务 -> 按或签/会签判定节点 ->
// 节点过了进入下一级，全部节点过了用 docflow 推进单据状态。
func (s *Service) Decide(ctx context.Context, ac Actor, taskID idgen.ID, approve bool, comment string) (*DecideResult, error) {
	var task Task
	if err := s.db.WithContext(ctx).Model(&Task{}).Where("id = ?", int64(taskID)).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if int64(task.ApproverID) != int64(ac.UserID) {
		// 不是自己的任务：报 403，且不透露这张单的其它信息
		return nil, response.Forbidden("error.forbidden").WithMsg("这条待办不属于你")
	}
	if task.Status != statusPending {
		return nil, conflict("这条待办已经处理过了（状态 " + task.Status + "）")
	}
	doc, err := s.loadDoc(ctx, ac.TenantID, task.DocType, int64(task.DocID))
	if err != nil {
		return nil, err
	}
	if err := s.period.EnsureOpen(ctx, ac.TenantID, doc.DocDate); err != nil {
		return nil, err
	}
	meta := docMetas[task.DocType]

	pending, err := s.pendingTasks(ctx, task.DocType, task.DocID)
	if err != nil {
		return nil, err
	}
	cur := minNodeNo(pending)
	if cur == 0 {
		return nil, conflict("这张单据已经没有待办节点，可能已被处理，请刷新")
	}
	if task.NodeNo != cur {
		return nil, conflict("必须先处理第 " + strconv.Itoa(int(cur)) + " 级审批（顺序审批不允许跳过前面各级）")
	}

	var node Node
	if err := s.db.WithContext(ctx).Model(&Node{}).
		Where("flow_id = ? AND node_no = ?", int64(task.FlowID), task.NodeNo).First(&node).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		// 节点定义被删了（不该发生，SaveFlow 在有pending时禁止改）：按最严的会签处理
		node = Node{Mode: "countersign", NodeNo: task.NodeNo, Name: "第" + strconv.Itoa(task.NodeNo) + "级"}
	}

	res := &DecideResult{TaskID: taskID}
	newStatus := statusApproved
	if !approve {
		newStatus = statusRejected
	}
	now := time.Now().UTC()

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 条件更新：两个人同时点同一行只有一个命中，另一个拿到 0 行按冲突处理，
		// 而不是把别人的裁决覆盖掉。
		upd := tx.Model(&Task{}).Where("id = ? AND status = ?", int64(taskID), statusPending).
			Updates(map[string]any{"status": newStatus, "decided_at": now, "comment": comment})
		if upd.Error != nil {
			return upd.Error
		}
		if upd.RowsAffected != 1 {
			return conflict("这条待办已被处理，请刷新")
		}

		if !approve {
			// 驳回：这张单剩下的待办全部置 skipped（不删行，轨迹要留），单据走 reject
			if e := tx.Model(&Task{}).
				Where("doc_type = ? AND doc_id = ? AND status = ?", task.DocType, int64(task.DocID), statusPending).
				Updates(map[string]any{"status": statusSkipped, "decided_at": now}).Error; e != nil {
				return e
			}
			to, e := docflow.ApplyOnTable(ctx, tx, nil, meta.Table, int64(doc.ID), statusSubmitted, docflow.ActionReject,
				docflow.Options{TenantID: ac.TenantID, DocDate: doc.DocDate})
			if e != nil {
				return e
			}
			res.DocStatus = to
			res.NodePassed = false
			return nil
		}

		if node.Mode == "or_sign" {
			// 或签：任一人通过即整级过，同级的其它待办置 skipped
			if e := tx.Model(&Task{}).
				Where("doc_type = ? AND doc_id = ? AND node_no = ? AND status = ?",
					task.DocType, int64(task.DocID), task.NodeNo, statusPending).
				Updates(map[string]any{"status": statusSkipped, "decided_at": now}).Error; e != nil {
				return e
			}
		}
		var remain int64
		if e := tx.Model(&Task{}).
			Where("doc_type = ? AND doc_id = ? AND node_no = ? AND status = ?",
				task.DocType, int64(task.DocID), task.NodeNo, statusPending).Count(&remain).Error; e != nil {
			return e
		}
		if remain > 0 {
			// 会签缺人：这一级还没过，单据继续停在 submitted
			res.NodePassed = false
			res.RemainingInNode = remain
			res.DocStatus = statusSubmitted
			return nil
		}
		res.NodePassed = true
		var next []Task
		if e := tx.Model(&Task{}).
			Where("doc_type = ? AND doc_id = ? AND status = ?", task.DocType, int64(task.DocID), statusPending).
			Order("node_no ASC").Limit(1).Find(&next).Error; e != nil {
			return e
		}
		if len(next) > 0 {
			res.NextNodeNo = next[0].NodeNo
			res.DocStatus = statusSubmitted
			return nil
		}
		to, e := docflow.ApplyOnTable(ctx, tx, nil, meta.Table, int64(doc.ID), statusSubmitted, docflow.ActionApprove,
			docflow.Options{TenantID: ac.TenantID, DocDate: doc.DocDate})
		if e != nil {
			return e
		}
		res.DocStatus = to
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func minNodeNo(tasks []Task) int {
	if len(tasks) == 0 {
		return 0
	}
	min := tasks[0].NodeNo
	for _, t := range tasks[1:] {
		if t.NodeNo < min {
			min = t.NodeNo
		}
	}
	return min
}

// SkipOthers 语义收在 or_sign 分支里；这里只留一个给视图打「当前级」标记的函数。
func markCurrent(views []TaskView, nodeNo int) {
	for i := range views {
		views[i].IsCurrent = views[i].NodeNo == nodeNo
	}
}
