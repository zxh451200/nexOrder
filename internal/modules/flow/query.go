package flow

import (
	"context"
	"sort"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/pkg/idgen"
)

// taskViews 把任务行翻译成能读的视图：带流程名、节点名、审批人名、单号与金额。
// 前端与「我发起的」列表都不许拿裸雪花 ID 自己猜。
func (s *Service) taskViews(ctx context.Context, rows []Task) ([]TaskView, error) {
	if len(rows) == 0 {
		return []TaskView{}, nil
	}
	flowIDs := make([]int64, 0, len(rows))
	userIDs := make([]int64, 0, len(rows))
	for i := range rows {
		flowIDs = append(flowIDs, int64(rows[i].FlowID))
		userIDs = append(userIDs, int64(rows[i].ApproverID))
	}
	flows := s.flowNames(ctx, uniqInt(flowIDs))
	users := s.userNames(ctx, uniqInt(userIDs))
	nodeNames := s.nodeNameMap(ctx, rows)

	// 单据的号 / 金额 / 状态按类型批量回读（一次一类，不逐行查）
	out := make([]TaskView, len(rows))
	byType := map[string][]int64{}
	for i := range rows {
		t := &rows[i]
		if _, ok := docMetas[t.DocType]; ok {
			byType[t.DocType] = append(byType[t.DocType], int64(t.DocID))
		}
	}
	type docKey struct {
		DocType string
		DocID   int64
	}
	docs := map[docKey]docRow{}
	for dt, ids := range byType {
		got, err := s.loadDocsByIDs(ctx, dt, uniqInt(ids))
		if err != nil {
			return nil, err
		}
		for k, v := range got {
			docs[docKey{dt, k}] = v
		}
	}
	for i := range rows {
		t := &rows[i]
		v := TaskView{
			ID: t.ID, FlowID: t.FlowID, NodeNo: t.NodeNo, DocType: t.DocType, DocID: t.DocID,
			ApproverID: t.ApproverID, ApproverName: users[int64(t.ApproverID)],
			Status: t.Status, Comment: t.Comment, CreatedAt: t.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
			OriginApproverID: t.OriginApproverID, AddedBy: t.AddedBy, TransferNote: t.TransferNote,
		}
		v.FlowName = flows[int64(t.FlowID)]
		v.NodeName = nodeNames[nodeKey{int64(t.FlowID), t.NodeNo}]
		if d, ok := docs[docKey{t.DocType, int64(t.DocID)}]; ok {
			v.DocCode = d.Code
			v.DocAmountCent = d.AmountCent
			v.DocStatus = d.Status
		}
		if t.DecidedAt != nil {
			str := t.DecidedAt.UTC().Format("2006-01-02 15:04:05")
			v.DecidedAt = &str
		}
		out[i] = v
	}
	return out, nil
}

type nodeKey struct {
	FlowID int64
	NodeNo int
}

// nodeNameMap 批量取节点名（模式也一起带，供前端显示「或签/会签」）。
func (s *Service) nodeNameMap(ctx context.Context, rows []Task) map[nodeKey]string {
	flowIDs := make([]int64, 0, len(rows))
	for i := range rows {
		flowIDs = append(flowIDs, int64(rows[i].FlowID))
	}
	var nodes []Node
	if err := s.db.WithContext(ctx).Where("flow_id IN ?", uniqInt(flowIDs)).Find(&nodes).Error; err != nil {
		return map[nodeKey]string{}
	}
	out := map[nodeKey]string{}
	for _, n := range nodes {
		out[nodeKey{int64(n.FlowID), n.NodeNo}] = n.Name
	}
	return out
}

func (s *Service) flowNames(ctx context.Context, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_flow").Select("id, name").Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

// loadDocsByIDs 按类型批量读单据（号、日期、状态、金额、归属）。
func (s *Service) loadDocsByIDs(ctx context.Context, docType string, ids []int64) (map[int64]docRow, error) {
	out := map[int64]docRow{}
	if len(ids) == 0 {
		return out, nil
	}
	meta, ok := docMetas[docType]
	if !ok {
		return out, nil
	}
	q := s.db.WithContext(ctx).Table(meta.Table).
		Select("id, code, doc_date, status, owner_id, dept_id, "+meta.AmountColumn+" AS amount_cent").
		Where("id IN ? AND deleted_at IS NULL", ids)
	if meta.StockType != "" {
		q = q.Where("doc_type = ?", meta.StockType)
	}
	var rows []docRow
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

// ---- 待办 / 我发起的 / 轨迹 ----

// ListTasks 待办查询。默认只给「本人的任务」：审批是私事，别人的待办不该出现在我的列表里。
// all=true 时返回本租户全部任务，但仍按 datascope 用单据归属裁剪（owner_id 在范围内才给看）。
func (s *Service) ListTasks(ctx context.Context, ac Actor, q ListQuery) ([]TaskView, int64, error) {
	tx := s.db.WithContext(ctx).Model(&Task{})
	if !q.All {
		tx = tx.Where("approver_id = ?", int64(ac.UserID))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		tx = tx.Where("status = ?", st)
	} else if !q.All {
		tx = tx.Where("status = ?", statusPending)
	}
	if dt := strings.TrimSpace(q.DocType); dt != "" {
		tx = tx.Where("doc_type = ?", dt)
	}
	if q.DocID != 0 {
		tx = tx.Where("doc_id = ?", int64(q.DocID))
	}
	base := tx.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size := q.Page, q.Size
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	var rows []Task
	err := base.Order("node_no ASC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	views, err := s.taskViews(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	if q.All && ac.Scope != nil && ac.Scope.Limited() {
		views, err = s.filterViewsByScope(ctx, ac.Scope, views)
		if err != nil {
			return nil, 0, err
		}
	}
	if len(views) > 0 {
		current := map[string]int{}
		for _, v := range views {
			k := v.DocType + ":" + idStr(v.DocID)
			if _, ok := current[k]; !ok {
				pending, e := s.pendingTasks(ctx, v.DocType, v.DocID)
				if e != nil {
					return nil, 0, e
				}
				current[k] = minNodeNo(pending)
			}
			v.IsCurrent = v.NodeNo == current[k]
		}
		for i := range views {
			views[i].IsCurrent = views[i].NodeNo == current[views[i].DocType+":"+idStr(views[i].DocID)]
		}
	}
	return views, total, nil
}

// filterViewsByScope 用单据归属裁剪「全部任务」视图：范围外的单据连审批轨迹都不该看见。
func (s *Service) filterViewsByScope(ctx context.Context, sc *datascope.Scope, views []TaskView) ([]TaskView, error) {
	byType := map[string][]int64{}
	for _, v := range views {
		byType[v.DocType] = append(byType[v.DocType], int64(v.DocID))
	}
	visible := map[string]bool{}
	for dt, ids := range byType {
		meta, ok := docMetas[dt]
		if !ok {
			continue
		}
		q := s.db.WithContext(ctx).Table(meta.Table).Select("id").Where("id IN ? AND deleted_at IS NULL", uniqInt(ids))
		if meta.StockType != "" {
			q = q.Where("doc_type = ?", meta.StockType)
		}
		if cond, args, ok := sc.UserIDCond("owner_id"); ok {
			q = q.Where(cond, args...)
		}
		var keep []int64
		if err := q.Pluck("id", &keep).Error; err != nil {
			return nil, err
		}
		for _, id := range keep {
			visible[dt+":"+idStr(idgen.ID(id))] = true
		}
	}
	out := views[:0]
	for _, v := range views {
		if visible[v.DocType+":"+idStr(v.DocID)] {
			out = append(out, v)
		}
	}
	return out, nil
}

// ListMyDocs 我发起的：表上没有提交人列，所以用「单据归属人 owner_id」定位发起者，
// 并按 datascope 裁剪。表结构缺 submitter_id 这件事已经在汇报里作为缺口提出。
func (s *Service) ListMyDocs(ctx context.Context, ac Actor, q ListQuery) ([]DocView, int64, error) {
	// 表上没有提交人列，发起者只能取单据的 owner_id（已作为结构缺口汇报）
	var pairs []struct {
		DocType string
		DocID   int64
	}
	err := s.db.WithContext(ctx).Model(&Task{}).Select("doc_type, doc_id").Group("doc_type, doc_id").Order("doc_type ASC, doc_id DESC").Scan(&pairs).Error
	if err != nil {
		return nil, 0, err
	}
	byType := map[string][]int64{}
	for _, p := range pairs {
		if _, ok := docMetas[p.DocType]; ok {
			byType[p.DocType] = append(byType[p.DocType], p.DocID)
		}
	}
	sc := ac.Scope
	if sc == nil {
		sc = &datascope.Scope{All: true}
	}
	var out []DocView
	for dt, ids := range byType {
		meta := docMetas[dt]
		q2 := s.db.WithContext(ctx).Table(meta.Table).
			Select("id, code, doc_date, status, owner_id, dept_id, "+meta.AmountColumn+" AS amount_cent").
			Where("id IN ? AND deleted_at IS NULL", uniqInt(ids))
		if meta.StockType != "" {
			q2 = q2.Where("doc_type = ?", meta.StockType)
		}
		if !q.All {
			q2 = q2.Where("owner_id = ?", int64(ac.UserID))
		} else if cond, args, ok := sc.UserIDCond("owner_id"); ok {
			q2 = q2.Where(cond, args...)
		}
		var rows []docRow
		if err := q2.Find(&rows).Error; err != nil {
			return nil, 0, err
		}
		if len(rows) == 0 {
			continue
		}
		un := s.userNames(ctx, colOwners(rows))
		for _, r := range rows {
			v := DocView{DocType: dt, DocID: idgen.ID(r.ID), Code: r.Code, DocDate: fmtDay(r.DocDate),
				Status: r.Status, OwnerID: idgen.ID(r.OwnerID), OwnerName: un[r.OwnerID], AmountCent: r.AmountCent}
			pending, e := s.pendingTasks(ctx, dt, idgen.ID(r.ID))
			if e != nil {
				return nil, 0, e
			}
			v.CurrentNodeNo = minNodeNo(pending)
			names := s.nodeNameMap(ctx, pending)
			for _, t := range pending {
				n := names[nodeKey{int64(t.FlowID), t.NodeNo}]
				if n != "" && !contains(v.CurrentNodes, n) {
					v.CurrentNodes = append(v.CurrentNodes, n)
				}
			}
			if len(pending) > 0 {
				v.FlowName = s.flowNames(ctx, []int64{int64(pending[0].FlowID)})[int64(pending[0].FlowID)]
			}
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DocDate != out[j].DocDate {
			return out[i].DocDate > out[j].DocDate
		}
		return out[i].Code > out[j].Code
	})
	total := int64(len(out))
	page, size := q.Page, q.Size
	if page < 1 {
		page = 1
	}
	if size > 0 && len(out) > size {
		out = out[(page-1)*size : min(page*size, len(out))]
	}
	if out == nil {
		out = []DocView{}
	}
	return out, total, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func colOwners(rows []docRow) []int64 {
	out := make([]int64, len(rows))
	for i := range rows {
		out[i] = rows[i].OwnerID
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func idStr(id idgen.ID) string { return strconv64(int64(id)) }

func strconv64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf []byte
	for v > 0 {
		buf = append([]byte{byte('0' + v%10)}, buf...)
		v /= 10
	}
	if neg {
		return "-" + string(buf)
	}
	return string(buf)
}

// Trace 审批轨迹：一张单据的全部任务（含被 skip 的），按节点与时间排序。
func (s *Service) Trace(ctx context.Context, ac Actor, docType string, docID idgen.ID) (*DocView, error) {
	if _, ok := docMetas[docType]; !ok {
		return nil, badReq("审批流不认识这种单据：" + docType)
	}
	doc, err := s.loadDoc(ctx, ac.TenantID, docType, int64(docID))
	if err != nil {
		return nil, err
	}
	if ac.Scope != nil && ac.Scope.Limited() {
		ok, e := s.docInScope(ctx, ac.Scope, docType, int64(doc.ID))
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, datascope.Forbidden("单据", 1)
		}
	}
	rows, err := s.allTasks(ctx, docType, docID)
	if err != nil {
		return nil, err
	}
	views, err := s.taskViews(ctx, rows)
	if err != nil {
		return nil, err
	}
	markCurrent(views, minNodeNo(rows))
	un := s.userNames(ctx, []int64{doc.OwnerID})
	v := &DocView{DocType: docType, DocID: idgen.ID(doc.ID), Code: doc.Code, DocDate: fmtDay(doc.DocDate),
		Status: doc.Status, OwnerID: idgen.ID(doc.OwnerID), OwnerName: un[doc.OwnerID],
		AmountCent: doc.AmountCent, CurrentNodeNo: minNodeNo(rows), Tasks: views}
	if len(rows) > 0 {
		v.FlowName = s.flowNames(ctx, []int64{int64(rows[0].FlowID)})[int64(rows[0].FlowID)]
	}
	if v.Tasks == nil {
		v.Tasks = []TaskView{}
	}
	return v, nil
}

func (s *Service) allTasks(ctx context.Context, docType string, docID idgen.ID) ([]Task, error) {
	var rows []Task
	err := s.db.WithContext(ctx).Model(&Task{}).
		Where("doc_type = ? AND doc_id = ?", docType, int64(docID)).
		Order("node_no ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) docInScope(ctx context.Context, sc *datascope.Scope, docType string, docID int64) (bool, error) {
	meta := docMetas[docType]
	q := s.db.WithContext(ctx).Table(meta.Table).Where("id = ? AND deleted_at IS NULL", docID)
	if meta.StockType != "" {
		q = q.Where("doc_type = ?", meta.StockType)
	}
	if cond, args, ok := sc.UserIDCond("owner_id"); ok {
		q = q.Where(cond, args...)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}
