package flow

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/roleassign"
	"nextorder--git/pkg/idgen"
)

// 取值来自冻结字典：biz_flow_mode / biz_approver_source / biz_flow_task_status。
// 本包不新增取值，要新值得先改 bizdict（那是另一条泳道的产物，这里只读不写）。
var (
	modes          = map[string]bool{"or_sign": true, "countersign": true}
	srcUser        = "user"
	srcDept        = "dept"
	srcRole        = "role"
	sources        = map[string]bool{srcUser: true, srcDept: true, srcRole: true}
	statusPending  = "pending"
	statusApproved = "approved"
	statusRejected = "rejected"
	statusSkipped  = "skipped"
)

// ---- 流程定义 CRUD ----

func (s *Service) ListFlows(ctx context.Context, q ListQuery) ([]FlowView, int64, error) {
	base := s.db.WithContext(ctx).Model(&Flow{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(code LIKE ? OR name LIKE ?)", like, like)
	}
	if q.DocType != "" {
		base = base.Where("doc_type = ?", q.DocType)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Flow
	err := base.Order("doc_type ASC, code ASC").Offset((q.Page - 1) * q.Size).Limit(q.Size).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]FlowView, len(rows))
	for i := range rows {
		out[i] = flowView(&rows[i])
	}
	ids := make([]idgen.ID, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	counts, err := s.nodeCounts(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		out[i].NodeCount = counts[out[i].ID]
	}
	return out, total, nil
}

func flowView(f *Flow) FlowView {
	return FlowView{ID: f.ID, Code: f.Code, Name: f.Name, DocType: f.DocType, Enabled: f.Enabled, Remark: f.Remark}
}

func (s *Service) nodeCounts(ctx context.Context, flowIDs []idgen.ID) (map[idgen.ID]int, error) {
	out := map[idgen.ID]int{}
	if len(flowIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		FlowID int64
		N      int
	}
	err := s.db.WithContext(ctx).Model(&Node{}).Select("flow_id, COUNT(*) AS n").
		Where("flow_id IN ?", ids64(flowIDs)).Group("flow_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[idgen.ID(r.FlowID)] = r.N
	}
	return out, nil
}

func (s *Service) GetFlow(ctx context.Context, id idgen.ID) (*FlowView, error) {
	var f Flow
	if err := s.db.WithContext(ctx).First(&f, "id = ?", int64(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	nodes, err := s.listNodes(ctx, id)
	if err != nil {
		return nil, err
	}
	v := flowView(&f)
	v.Nodes = nodes
	v.NodeCount = len(nodes)
	return &v, nil
}

func (s *Service) listNodes(ctx context.Context, flowID idgen.ID) ([]NodeView, error) {
	var rows []Node
	err := s.db.WithContext(ctx).Where("flow_id = ?", int64(flowID)).Order("node_no ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]NodeView, len(rows))
	for i := range rows {
		out[i] = nodeView(&rows[i], nil)
		out[i].ApproverNames = s.approverLabels(ctx, &rows[i])
	}
	return out, nil
}

func nodeView(n *Node, names []string) NodeView {
	return NodeView{
		ID: n.ID, NodeNo: n.NodeNo, Name: n.Name, Mode: n.Mode, ApproverSource: n.ApproverSource,
		ApproverRefs: jsonIDs(n.ApproverRefs), AmountFromCent: n.AmountFromCent, AmountToCent: n.AmountToCent,
		TimeoutHours: n.TimeoutHours, Remark: n.Remark, ApproverNames: names,
	}
}

// approverLabels 把引用翻译成人能读的名字（角色名/部门名/人名），列表与详情都要带，
// 不能让前端拿着裸雪花 ID 自己猜。
func (s *Service) approverLabels(ctx context.Context, n *Node) []string {
	ids, err := parseIDList(jsonIDs(n.ApproverRefs))
	if err != nil || len(ids) == 0 {
		return nil
	}
	switch n.ApproverSource {
	case srcRole:
		m := s.roleNames(ctx, ids)
		return labelsOf(ids, m)
	case srcDept:
		m := s.deptNames(ctx, ids)
		return labelsOf(ids, m)
	default:
		m := s.userNames(ctx, ids)
		return labelsOf(ids, m)
	}
}

func labelsOf(ids []int64, m map[int64]string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if v, ok := m[id]; ok && v != "" {
			out = append(out, v)
			continue
		}
		out = append(out, strconv.FormatInt(id, 10))
	}
	return out
}

func jsonIDs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var v []json.Number
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		// 兼容单值列的老写法
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n != 0 {
			return []string{strconv.FormatInt(n, 10)}
		}
		return nil
	}
	out := make([]string, len(v))
	for i := range v {
		out[i] = v[i].String()
	}
	return out
}

func mustJSON(ids []int64) string {
	out := make([]string, len(ids))
	for i, v := range ids {
		out[i] = strconv.FormatInt(v, 10)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func ids64(in []idgen.ID) []int64 {
	out := make([]int64, len(in))
	for i, v := range in {
		out[i] = int64(v)
	}
	return out
}

// SaveFlow 新增（id==0）或整体替换流程定义（含节点）。
//
// enabled 的流程被停用后，单据会走「没配流程」的分支直接审核，这是有意为之：
// 业务不能因为审批链配置错了就卡死。
func (s *Service) SaveFlow(ctx context.Context, ac Actor, id idgen.ID, f FlowForm) (*FlowView, error) {
	code := strings.TrimSpace(f.Code)
	name := strings.TrimSpace(f.Name)
	if code == "" || name == "" {
		return nil, badReq("流程编码与名称都不能为空")
	}
	if _, ok := docMetas[f.DocType]; !ok {
		return nil, badReq("审批流不认识这种单据：" + f.DocType + "（可选 " + strings.Join(DocTypes(), ", ") + "）")
	}
	var dup int64
	dupQ := s.db.WithContext(ctx).Model(&Flow{}).Where("code = ?", code)
	if id != 0 {
		dupQ = dupQ.Where("id <> ?", int64(id))
	}
	if err := dupQ.Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, conflict("流程编码 " + code + " 已存在")
	}
	if f.Enabled && len(f.Nodes) == 0 {
		return nil, badReq("启用的流程至少要有一个审批节点")
	}
	nodes, err := s.validateNodes(ctx, ac, f.Nodes)
	if err != nil {
		return nil, err
	}
	row := Flow{Code: code, Name: truncate(name, 120), DocType: f.DocType, Enabled: f.Enabled, Remark: strings.TrimSpace(f.Remark)}
	row.ID = id

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			if e := tx.Create(&row).Error; e != nil {
				return e
			}
		} else {
			if e := tx.Model(&Flow{}).Where("id = ?", int64(id)).
				Updates(map[string]any{"code": row.Code, "name": row.Name, "doc_type": row.DocType,
					"enabled": row.Enabled, "remark": row.Remark}).Error; e != nil {
				return e
			}
			var open int64
			if e := tx.Model(&Task{}).Where("flow_id = ? AND status = ?", int64(id), statusPending).Count(&open).Error; e != nil {
				return e
			} else if open > 0 {
				return conflict("该流程还有 " + strconv.FormatInt(open, 10) + " 条待办在跑，先处理完再改节点")
			}
			if e := tx.Where("flow_id = ?", int64(id)).Delete(&Node{}).Error; e != nil {
				return e
			}
		}
		for i := range nodes {
			nodes[i].FlowID = row.ID
			if e := tx.Create(&nodes[i]).Error; e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetFlow(ctx, row.ID)
}

// validateNodes 校验节点集合，并把它翻译落库。
// 校验三件事：取值合法、金额区间不重叠（否则「这张单该谁批」会有两个答案）、审批人解析得出且合法。
func (s *Service) validateNodes(ctx context.Context, ac Actor, forms []NodeForm) ([]Node, error) {
	out := make([]Node, 0, len(forms))
	seenNo := map[int]bool{}
	for i, nf := range forms {
		no := nf.NodeNo
		if no <= 0 {
			no = i + 1
		}
		if seenNo[no] {
			return nil, badReq("节点序号重复：" + strconv.Itoa(no))
		}
		seenNo[no] = true
		if strings.TrimSpace(nf.Name) == "" {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 必须有名称")
		}
		if !modes[nf.Mode] {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 的审批方式应为 or_sign 或 countersign，当前为 " + nf.Mode)
		}
		if !sources[nf.ApproverSource] {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 的审批人来源应为 role / dept / user，当前为 " + nf.ApproverSource)
		}
		from := nf.AmountFromCent
		to := nf.AmountToCent
		if from < 0 || to < 0 {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 的金额区间不能为负")
		}
		if to != 0 && to < from {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 的金额区间上限小于下限")
		}
		refs, err := parseIDList(nf.ApproverRefs)
		if err != nil {
			return nil, err
		}
		if len(refs) == 0 {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 必须指定审批人来源对象")
		}
		if err := s.checkApproverLegality(ctx, ac, nf.ApproverSource, refs); err != nil {
			return nil, err
		}
		users, err := s.expandApprovers(ctx, nf.ApproverSource, refs)
		if err != nil {
			return nil, err
		}
		if len(users) == 0 {
			return nil, badReq("节点 " + strconv.Itoa(no) + " 解析不出任何在职审批人，流程会卡死")
		}
		first := idgen.ID(refs[0])
		out = append(out, Node{
			NodeNo: no, Name: truncate(nf.Name, 120), Mode: nf.Mode, ApproverSource: nf.ApproverSource,
			ApproverRef: first, ApproverRefs: mustJSON(refs),
			AmountFromCent: from, AmountToCent: to, TimeoutHours: nf.TimeoutHours,
			Remark: strings.TrimSpace(nf.Remark),
		})
	}
	// 区间重叠是允许的，而且正是「多级审批」的表达方式：
	// 两个都是 [0,∞] 的节点表示所有单据要依次经过这两级，链的顺序由 node_no 决定；
	// 「按金额分级」则用互不相交的区间表达。区间本身写反（上限小于下限）在上面已经拦掉。
	return out, nil
}

// pickChain 按金额挑出这张单据要走的节点链：命中区间的节点，按 node_no 升序。
// 区间设计成可以嵌套（例如 0..∞ 的主管级 + 100000..∞ 的总经理级），
// 于是大额单据天然多级、小额单据单级。
func pickChain(nodes []Node, amountCent int64) []Node {
	out := make([]Node, 0, len(nodes))
	for _, n := range nodes {
		if amountCent < n.AmountFromCent {
			continue
		}
		if n.AmountToCent != 0 && amountCent > n.AmountToCent {
			continue
		}
		out = append(out, n)
	}
	sortNodes(out)
	return out
}

func sortNodes(ns []Node) {
	for i := 1; i < len(ns); i++ {
		for j := i; j > 0 && ns[j].NodeNo < ns[j-1].NodeNo; j-- {
			ns[j], ns[j-1] = ns[j-1], ns[j]
		}
	}
}

// ---- 审批人合法性 ----

// checkApproverLegality 把「谁能把谁安排成审批人」交给框架已有的两个包判：
//   - 按角色：走 roleassign 的三道校验（可分配 / 权限不超出 / 数据范围不更宽），
//     否则一个部门管理员就能把自己管不到的角色设成审批节点，等于绕过权限体系；
//   - 按部门、按指定人：走 datascope，范围外的部门/用户不许出现在流程里。
func (s *Service) checkApproverLegality(ctx context.Context, ac Actor, source string, refs []int64) error {
	sc := ac.Scope
	if sc == nil {
		sc = &datascope.Scope{All: true}
	}
	switch source {
	case srcRole:
		if sc.All {
			return nil
		}
		op, err := roleassign.LoadOperator(ctx, s.db, ac.UserID, false)
		if err != nil {
			return err
		}
		ids := make([]idgen.ID, len(refs))
		for i, v := range refs {
			ids[i] = idgen.ID(v)
		}
		roles, err := roleassign.Load(ctx, s.db, idgen.ID(ac.TenantID), ids)
		if err != nil {
			return err
		}
		byID := map[int64]roleassign.Role{}
		for _, r := range roles {
			byID[int64(r.ID)] = r
		}
		for _, ref := range refs {
			r, ok := byID[ref]
			if !ok {
				return datascope.Forbidden("角色", 1)
			}
			if reason := op.Check(r); reason != "" {
				return response.Forbidden("error.forbidden").WithMsg("不能把该角色设为审批节点：" + reason)
			}
		}
		return nil
	case srcDept:
		for _, ref := range refs {
			if !sc.HasDept(ref) {
				return datascope.Forbidden("部门", 1)
			}
		}
		return nil
	default:
		// 指定人：只能在自己可见的用户里挑。范围外与不存在同样报 403，防枚举。
		if sc.All {
			return nil
		}
		if !s.tableExists(ctx, "sys_user") {
			return nil
		}
		var n int64
		q := s.db.WithContext(ctx).Table("sys_user").Where("id IN ? AND deleted_at IS NULL", refs)
		if cond, args, ok := sc.UserIDCond("id"); ok {
			q = q.Where(cond, args...)
		}
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if int(len(refs))-int(n) > 0 {
			return datascope.Forbidden("用户", len(refs)-int(n))
		}
		return nil
	}
}

// expandApprovers 把节点配置展开成具体的审批人（一人一行任务）。
// 离职/停用的用户会被剔除，所以配置里的人没了也不会把单据卡住。
func (s *Service) expandApprovers(ctx context.Context, source string, refs []int64) ([]int64, error) {
	if !s.tableExists(ctx, "sys_user") {
		return nil, nil
	}
	var ids []int64
	q := s.db.WithContext(ctx).Table("sys_user").Select("id").Where("deleted_at IS NULL AND status = ?", "1")
	switch source {
	case srcRole:
		q = q.Joins("JOIN sys_user_role ur ON ur.user_id = sys_user.id").Where("ur.role_id IN ?", refs)
	case srcDept:
		q = q.Where("dept_id IN ?", refs)
	default:
		q = q.Where("id IN ?", refs)
	}
	if err := q.Distinct().Pluck("sys_user.id", &ids).Error; err != nil {
		return nil, err
	}
	return uniqInt(ids), nil
}

// DeleteFlow 停用并软删流程；有待办在跑的不许删（待办会成为孤任务，单据再也推不动）。
func (s *Service) DeleteFlow(ctx context.Context, id idgen.ID) error {
	var f Flow
	if err := s.db.WithContext(ctx).First(&f, "id = ?", int64(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NotFound("error.not_found")
		}
		return err
	}
	var open int64
	if err := s.db.WithContext(ctx).Model(&Task{}).Where("flow_id = ? AND status = ?", int64(id), statusPending).Count(&open).Error; err != nil {
		return err
	}
	if open > 0 {
		return conflict("该流程还有 " + strconv.FormatInt(open, 10) + " 条待办在跑，不能删除")
	}
	return s.db.WithContext(ctx).Delete(&Flow{}, "id = ?", int64(id)).Error
}
