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

// 转签/加签/撤回：都不改单据的金额与明细，只动待办与单据状态。
//
// 三条边界：
//   - 转签/加签只能由「当前待办持有人」操作（与 Decide 同一口径，超管也不能替别人裁决）；
//   - 目标审批人必须在职（sys_user.status=1），同一节点不能重复挂同一个人；
//   - 撤回只能由发起人（或全量数据范围的管理者）在**本轮没有任何裁决**时做，
//     并且必须在同一事务里取消待办 + 走 docflow 把 submitted 退回 draft。

// loadOwnTask 取一条属于当前用户的待办；不存在/不是我的/已处理分别给 404/403/409。
func (s *Service) loadOwnTask(ctx context.Context, ac Actor, taskID idgen.ID) (*Task, error) {
	var task Task
	if err := s.db.WithContext(ctx).Model(&Task{}).Where("id = ?", int64(taskID)).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if int64(task.ApproverID) != int64(ac.UserID) {
		return nil, response.Forbidden("error.forbidden").WithMsg("这条待办不属于你")
	}
	if task.Status != statusPending {
		return nil, conflict("这条待办已经处理过了（状态 " + task.Status + "）")
	}
	return &task, nil
}

// ensureActiveUser 校验目标审批人存在且启用，返回昵称。
func (s *Service) ensureActiveUser(ctx context.Context, tenantID int64, uid idgen.ID) (string, error) {
	if uid == 0 {
		return "", badReq("请选择审批人")
	}
	if !s.tableExists(ctx, "sys_user") {
		return "", badReq("用户表不存在，无法校验审批人")
	}
	var row struct {
		Nickname string
		Status   string
	}
	err := s.db.WithContext(ctx).Table("sys_user").
		Select("nickname, status").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", int64(uid), tenantID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", badReq("审批人不存在")
	}
	if err != nil {
		return "", err
	}
	if row.Status != "1" {
		return "", badReq("审批人已停用")
	}
	return row.Nickname, nil
}

// ensureCurrentNode 与 Decide 同口径：顺序审批只能操作当前级，提前给后面几级转签/加签
// 会让「这一级谁在批」在别人还没看到时就被改掉。
func (s *Service) ensureCurrentNode(ctx context.Context, task *Task) error {
	pending, err := s.pendingTasks(ctx, task.DocType, task.DocID)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		return conflict("这张单据已经没有待办，请刷新")
	}
	if cur := minNodeNo(pending); task.NodeNo != cur {
		return conflict("必须先处理当前审批级（第 " + strconv.Itoa(cur) + " 级）")
	}
	return nil
}

// sameNodeTaken 判断目标用户在当前节点「本轮」是否已经有待办或已经裁决过。
// 只看 pending 会放过「刚批完又被人加签回来」的情况——同一级同一人批两次没有意义，
// 还会让会签计数虚增。
func (s *Service) sameNodeTaken(ctx context.Context, task *Task, user idgen.ID) (int64, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&Task{}).
		Where("doc_type = ? AND doc_id = ? AND node_no = ? AND approver_id = ? AND round_no = ?",
			task.DocType, int64(task.DocID), task.NodeNo, int64(user), task.Round).
		Where("status IN ?", []string{statusPending, statusApproved, statusRejected}).
		Count(&n).Error
	return n, err
}

func (s *Service) nextRound(ctx context.Context, docType string, docID idgen.ID) (int, error) {
	var max int
	if err := s.db.WithContext(ctx).Model(&Task{}).
		Where("doc_type = ? AND doc_id = ?", docType, int64(docID)).
		Select("COALESCE(MAX(round_no), 0)").Scan(&max).Error; err != nil {
		return 0, err
	}
	return max + 1, nil
}

// Transfer 转签：把待办改派给另一个在职用户；原审批人与原因留在轨迹列。
func (s *Service) Transfer(ctx context.Context, ac Actor, taskID, to idgen.ID, note string) (*TaskView, error) {
	task, err := s.loadOwnTask(ctx, ac, taskID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureCurrentNode(ctx, task); err != nil {
		return nil, err
	}
	if to == task.ApproverID {
		return nil, badReq("不能转签给自己")
	}
	if _, err := s.ensureActiveUser(ctx, ac.TenantID, to); err != nil {
		return nil, err
	}
	if n, err := s.sameNodeTaken(ctx, task, to); err != nil {
		return nil, err
	} else if n > 0 {
		return nil, conflict("该用户在这一级已有待办或已处理过，无需重复转签")
	}
	note = strings.TrimSpace(note)
	if len(note) > 255 {
		return nil, badReq("转签原因不能超过 255 个字符")
	}
	upd := s.db.WithContext(ctx).Model(&Task{}).
		Where("id = ? AND status = ? AND approver_id = ?", int64(taskID), statusPending, int64(task.ApproverID)).
		Updates(map[string]any{
			"approver_id":        int64(to),
			"origin_approver_id": int64(task.ApproverID),
			"transfer_note":      note,
		})
	if upd.Error != nil {
		return nil, upd.Error
	}
	if upd.RowsAffected != 1 {
		return nil, conflict("这条待办已被处理，请刷新")
	}
	var row Task
	if err := s.db.WithContext(ctx).Model(&Task{}).Where("id = ?", int64(taskID)).First(&row).Error; err != nil {
		return nil, err
	}
	views, err := s.taskViews(ctx, []Task{row})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// AddSign 加签：在当前节点再加一个审批人。会签节点要求新增的人一起通过；
// 或签节点新增的人与原审批人任一通过即可（引擎按节点模式判定，不在这里分叉）。
func (s *Service) AddSign(ctx context.Context, ac Actor, taskID, user idgen.ID, note string) (*TaskView, error) {
	task, err := s.loadOwnTask(ctx, ac, taskID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureCurrentNode(ctx, task); err != nil {
		return nil, err
	}
	if user == task.ApproverID {
		return nil, badReq("不能加签给自己")
	}
	if _, err := s.ensureActiveUser(ctx, ac.TenantID, user); err != nil {
		return nil, err
	}
	if n, err := s.sameNodeTaken(ctx, task, user); err != nil {
		return nil, err
	} else if n > 0 {
		return nil, conflict("该用户在这一级已有待办或已处理过")
	}
	note = strings.TrimSpace(note)
	if len(note) > 255 {
		return nil, badReq("加签原因不能超过 255 个字符")
	}
	row := Task{
		FlowID: task.FlowID, NodeNo: task.NodeNo, DocType: task.DocType, DocID: task.DocID,
		ApproverID: user, Status: statusPending, AddedBy: ac.UserID, TransferNote: note, Round: task.Round,
	}
	row.TenantID = idgen.ID(ac.TenantID)
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	views, err := s.taskViews(ctx, []Task{row})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// Withdraw 撤回：发起人把 submitted 的单收回草稿，同时把本轮待办置 skipped。
//
// 没配流程的单据也允许撤回：Submit 会把它推到 submitted 等模块自己审核，
// 发起人反悔时同样应该能收回草稿（此时没有待办要取消）。
//
// 不做期间闸：撤回没有金额影响，期间已结账也不该把单据永久卡在审批中；
// 草稿再保存时才会撞上期间闸，那才是应该拦的地方。
func (s *Service) Withdraw(ctx context.Context, ac Actor, docType string, docID idgen.ID) (string, error) {
	doc, err := s.loadDoc(ctx, ac.TenantID, docType, int64(docID))
	if err != nil {
		return "", err
	}
	if doc.Status != statusSubmitted {
		return "", conflict("只有审批中的单据能撤回，当前状态 " + doc.Status)
	}
	if int64(doc.OwnerID) != int64(ac.UserID) && (ac.Scope == nil || !ac.Scope.All) {
		return "", response.Forbidden("error.forbidden").WithMsg("只有发起人（或全量数据范围的管理者）能撤回")
	}
	pending, err := s.pendingTasks(ctx, docType, docID)
	if err != nil {
		return "", err
	}
	if len(pending) > 0 {
		round := pending[0].Round
		var decided int64
		if err := s.db.WithContext(ctx).Model(&Task{}).
			Where("doc_type = ? AND doc_id = ? AND round_no = ? AND status IN ?",
				docType, int64(docID), round, []string{statusApproved, statusRejected}).
			Count(&decided).Error; err != nil {
			return "", err
		}
		if decided > 0 {
			return "", conflict("本轮已经有审批记录，不能撤回；请找审批人驳回")
		}
	}

	meta := docMetas[docType]
	now := time.Now().UTC()
	var status string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(pending) > 0 {
			upd := tx.Model(&Task{}).
				Where("doc_type = ? AND doc_id = ? AND status = ?", docType, int64(docID), statusPending).
				Updates(map[string]any{"status": statusSkipped, "decided_at": now, "comment": "发起人撤回"})
			if upd.Error != nil {
				return upd.Error
			}
			if upd.RowsAffected == 0 {
				return conflict("待办状态已变化，请刷新后重试")
			}
		}
		to, e := docflow.ApplyOnTable(ctx, tx, nil, meta.Table, int64(docID), statusSubmitted, docflow.ActionWithdraw,
			docflow.Options{TenantID: ac.TenantID})
		if e != nil {
			return e
		}
		status = to
		return nil
	})
	if err != nil {
		return "", err
	}
	return status, nil
}
