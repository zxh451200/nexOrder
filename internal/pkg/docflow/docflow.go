// Package docflow 是单据状态机与状态转移的统一落库入口。
//
// 为什么自建而不引 looplab/fsm：状态转移在这里就是一张数据表（from × action → to），
// 没有重入、没有子状态、没有并行网关。而审批真正花功夫的地方——按金额分级、会签或签、
// 反审核、红冲——都必须建在框架的 datascope + roleassign 之上，库帮不上忙。
// 为了一个纯查表动作多拉一个依赖不值得。
//
// 为什么校验放在这一层（service 层）而不是 handler 层：
// HTTP 请求和异步任务会走同一段业务写入。规则写在 handler 里，worker 就绕过它了。
//
// 权限不在这层判：路由上有 core.Perm 中间件；异步任务不是人，没有「有没有权限」这回事。
// 本包只保证「这个状态能不能这么转」和「转的时候数据库里的状态没被别人改过」。
package docflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
)

// 状态取值与字典 biz_doc_status 一一对应。
const (
	StatusDraft     = "draft"
	StatusSubmitted = "submitted"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusPartDone  = "partially_done"
	StatusDone      = "done"
	StatusReversed  = "reversed"
	StatusVoided    = "voided"
)

// Action 是对单据做的一个动作。每个动作在各单据模块里对应一个独立权限码，
// 不用一个 edit 兜住全部——反审核和红冲的危险程度与改备注完全不同。
type Action string

const (
	ActionSubmit    Action = "submit"
	ActionApprove   Action = "approve"
	ActionReject    Action = "reject"
	ActionUnapprove Action = "unapprove" // 反审核：把已审核的单退回草稿
	ActionFinish    Action = "finish"
	ActionVoid      Action = "void"
	ActionReverse   Action = "reverse" // 红字冲销
	// ActionWithdraw 撤回：发起人把 submitted 的单收回草稿。只能由审批流模块编排——
	// 撤回必须同时把在跑的待办置 skipped，只改状态会留下永远批不完的任务。
	ActionWithdraw Action = "withdraw"
)

// rule 是一条转移：从 From 做 Action 到 To，需要的权限动作后缀是 Perm。
type rule struct {
	From   string
	Action Action
	To     string
	Perm   string
}

// matrix 是全部合法转移。不在表里的组合一律拒绝。
//
// 红冲（reverse）只对已审核/已完成的单据开放，冲完得到 reversed；
// 反审核（unapprove）把单据退回 draft，让业务员能改——国产进销存的「弃审」就是这个动作。
// 作废（void）允许在草稿/已驳回上做，已审核的单不能直接作废，必须先红冲，
// 否则库存和往来已经发生的变化无人冲销。
var matrix = []rule{
	{StatusDraft, ActionSubmit, StatusSubmitted, "submit"},
	{StatusSubmitted, ActionApprove, StatusApproved, "approve"},
	{StatusSubmitted, ActionReject, StatusRejected, "reject"},
	{StatusRejected, ActionSubmit, StatusSubmitted, "submit"},
	{StatusSubmitted, ActionWithdraw, StatusDraft, "withdraw"},
	{StatusApproved, ActionUnapprove, StatusDraft, "unapprove"},
	{StatusApproved, ActionFinish, StatusDone, "finish"},
	{StatusApproved, ActionReverse, StatusReversed, "reverse"},
	{StatusDone, ActionReverse, StatusReversed, "reverse"},
	{StatusDraft, ActionVoid, StatusVoided, "void"},
	{StatusRejected, ActionVoid, StatusVoided, "void"},
	{StatusPartDone, ActionFinish, StatusDone, "finish"},
}

// Guard 是转移前的横切校验。生产上唯一的实现是 bizperiod.Service：
// 已结账期间内的单据不许再改状态。
type Guard interface {
	EnsureOpen(ctx context.Context, tenantID int64, when time.Time) error
}

// ErrIllegalTransition 表示这个状态下不允许做这个动作。
var ErrIllegalTransition = errors.New("docflow: 非法状态转移")

// Target 查出 from 状态下执行 action 的目标状态与权限后缀。
func Target(from string, action Action) (to string, perm string, err error) {
	for _, r := range matrix {
		if r.From == from && r.Action == action {
			return r.To, r.Perm, nil
		}
	}
	return "", "", fmt.Errorf("%w：%s 状态下不能 %s", ErrIllegalTransition, from, action)
}

// Allowed 返回某状态下还能做哪些动作，供前端只渲染可用按钮。
// 前端拿到的是动作名，权限码仍由模块自己按 PermFor 拼，避免状态机知道模块命名。
//
// withdraw 不在返回里：撤回必须由审批流模块连带取消待办，单据模块的通用动作路由
// 没有注册它；放进动作清单只会渲染出一个点了就 400 的按钮。
func Allowed(from string) []Action {
	var out []Action
	for _, r := range matrix {
		if r.From == from && r.Action != ActionWithdraw {
			out = append(out, r.Action)
		}
	}
	return out
}

// PermFor 拼出动作权限码，如 ("sales", "approve") -> "sales:approve"。
func PermFor(module string, permSuffix string) string {
	return module + ":" + permSuffix
}

// StatusAll 是单据状态的全集，顺序与字典 biz_doc_status 一致（内部/pkg/docflow 的常量是唯一定义处，
// internal/modules/bizdict 必须种出同样这几项 —— 由 bizdict 的字典同步测试守着）。
var StatusAll = []string{
	StatusDraft, StatusSubmitted, StatusApproved, StatusRejected,
	StatusPartDone, StatusDone, StatusReversed, StatusVoided,
}

// EffectiveStatuses 是「已生效」的单据状态：金额已经成立，可以被下游引用——
// 出入库、生成账单、核销、账龄、可退货都只认这三档。
//
// 这份名单只能有这一个主人。收敛之前它抄了五遍：库存 upstream.go、销售与采购的
// returnableStatus、财务 settleableStatus，以及财务账龄里 5 处 SQL 字面量；
// 而账单生成写的是 approved/done 两档，于是同一张「部分完成」的单据
// 在账龄里算欠款、到生成账单时又被当成「未审核」挡掉——两套口径同时成立。
var EffectiveStatuses = []string{StatusApproved, StatusPartDone, StatusDone}

// IsEffective 判断某状态是否已生效。
func IsEffective(status string) bool {
	for _, s := range EffectiveStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// StatusSet 把状态名单转成判定集合，供各模块写 `var editable = docflow.StatusSet(...)`，
// 免得每个包自己铺一遍 map 字面量。
func StatusSet(statuses ...string) map[string]bool {
	out := make(map[string]bool, len(statuses))
	for _, s := range statuses {
		out[s] = true
	}
	return out
}

// Options 是一次转移的上下文。
type Options struct {
	TenantID int64
	DocDate  time.Time // 零值表示这张表没有业务日期，跳过期间校验
}

// Apply 校验并落库一次状态转移。
//
// db 可以是已在事务里的 *gorm.DB：调用方把「改状态 + 写流水 + 生成账单」放同一事务时，
// 直接传事务句柄进来就行，本函数不再另开连接。
//
// 落库用条件更新（WHERE id=? AND status=?）而不是先读后写：
// 框架没有乐观锁/行锁封装，两个审核人同时点「审核」时，只有一个能命中 RowsAffected==1，
// 另一个拿到 0 就应当被当成冲突，而不是把状态覆盖掉。这与 core/job/store.go 抢占任务的写法一致。
//
// model 必须是指针且嵌入 database.TenantModel，租户条件由基座自动追加。
func Apply(ctx context.Context, db *gorm.DB, guard Guard, model any, id int64, from string, action Action, opts Options) (string, error) {
	to, _, err := Target(from, action)
	if err != nil {
		return "", response.Conflict("error.conflict").WithMsg(err.Error())
	}
	if guard != nil && !opts.DocDate.IsZero() {
		if err := guard.EnsureOpen(ctx, opts.TenantID, opts.DocDate); err != nil {
			return "", err
		}
	}
	res := db.WithContext(ctx).Model(model).
		Where("id = ? AND status = ?", id, from).
		Update("status", to)
	if res.Error != nil {
		return "", fmt.Errorf("docflow: 更新状态失败: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return "", response.Conflict("error.conflict").
			WithMsg("单据状态已被他人改动，或不允许该操作，请刷新后重试")
	}
	return to, nil
}

// ApplyInTx 供「先取单据、再同事务改状态」的写法复用，语义与 Apply 相同，
// 只是显式表达它跑在事务句柄上，读代码时不容易误以为自己开了事务。
func ApplyInTx(tx *gorm.DB, ctx context.Context, guard Guard, model any, id int64, from string, action Action, opts Options) (string, error) {
	return Apply(ctx, tx, guard, model, id, from, action, opts)
}

// ApplyOnTable 与 Apply 同一条矩阵，但按表名落库，租户条件显式传。
//
// 为什么必须有这个入口：审批模块要推进「别的模块的单据」状态，
// 而项目规则不允许业务模块互相 import（拿不到对方的模型）。
// 如果没有它，审批模块就会自己写一句 UPDATE status —— 转移矩阵从此就有第二个主人，
// 而我上面那张矩阵的全部价值就在于「规则只有一处」。
//
// 代价是这里享受不到 TenantModel 的自动租户过滤，所以 tenantID 是必填参数而不是可选。
func ApplyOnTable(ctx context.Context, db *gorm.DB, guard Guard, table string, id int64, from string, action Action, opts Options) (string, error) {
	to, _, err := Target(from, action)
	if err != nil {
		return "", response.Conflict("error.conflict").WithMsg(err.Error())
	}
	if guard != nil && !opts.DocDate.IsZero() {
		if err := guard.EnsureOpen(ctx, opts.TenantID, opts.DocDate); err != nil {
			return "", err
		}
	}
	if opts.TenantID == 0 {
		return "", response.BadRequest("error.bad_request").WithMsg("按表名改状态必须显式带租户")
	}
	res := db.WithContext(ctx).Table(table).
		Where("id = ? AND tenant_id = ? AND status = ?", id, opts.TenantID, from).
		Update("status", to)
	if res.Error != nil {
		return "", fmt.Errorf("docflow: 更新状态失败: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return "", response.Conflict("error.conflict").
			WithMsg("单据状态已被他人改动，或不允许该操作，请刷新后重试")
	}
	return to, nil
}

// DocDateOf 从任意单据表读回业务日期，供 ApplyOnTable 前的期间校验使用。
// 表名来自本包调用方的常量表，不接受请求传入。
func DocDateOf(ctx context.Context, db *gorm.DB, table string, id int64, tenantID int64) (time.Time, error) {
	var t time.Time
	err := db.WithContext(ctx).Table(table).
		Where("id = ? AND tenant_id = ?", id, tenantID).
		Select("doc_date").Scan(&t).Error
	if err != nil {
		return time.Time{}, fmt.Errorf("docflow: 读 %s 业务日期失败: %w", table, err)
	}
	return t, nil
}
