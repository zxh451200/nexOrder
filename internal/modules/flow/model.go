// Package flow 审批流：按金额分级选节点、或签/会签、待办任务，并推进单据状态。
//
// 表结构来自 migrations/business/{mysql,postgres}/013_flow.sql（已冻结）：
//   - biz_flow      流程定义（一种单据一条，软删）
//   - biz_flow_node 审批节点（金额区间 + 或签/会签 + 审批人来源）
//   - biz_flow_task 待办任务（一个节点对每个审批人一行）
//
// 跨模块推进单据状态一律走 docflow.ApplyOnTable：本包拿不到（也不许 import）其它模块的模型，
// 但绝不允许出现第二处 UPDATE status。
package flow

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Flow 对应表 biz_flow。
type Flow struct {
	database.TenantModel
	Code    string `gorm:"column:code"`
	Name    string `gorm:"column:name"`
	DocType string `gorm:"column:doc_type"`
	Enabled bool   `gorm:"column:enabled"`
	Remark  string `gorm:"column:remark"`

	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Flow) TableName() string { return "biz_flow" }

// Node 对应表 biz_flow_node。
//
// approver_ref 是 013 里留下的单值列（旧形态），approver_refs 是本包实际使用的 JSON 数组；
// 两者都写：approver_ref 存第一个，保证只看单列的旧数据/报表不至于空白。
type Node struct {
	database.TenantModel
	FlowID         idgen.ID `gorm:"column:flow_id"`
	NodeNo         int      `gorm:"column:node_no"`
	Name           string   `gorm:"column:name"`
	Mode           string   `gorm:"column:mode"`
	ApproverSource string   `gorm:"column:approver_source"`
	ApproverRef    idgen.ID `gorm:"column:approver_ref"`
	ApproverRefs   string   `gorm:"column:approver_refs"`
	AmountFromCent int64    `gorm:"column:amount_from_cent"`
	AmountToCent   int64    `gorm:"column:amount_to_cent"`
	TimeoutHours   int      `gorm:"column:timeout_hours"`
	Remark         string   `gorm:"column:remark"`
}

func (Node) TableName() string { return "biz_flow_node" }

// Task 对应表 biz_flow_task：一个节点对每个审批人一行。
//
// 表上没有「轮次」列，所以重 submit 会新起一组 pending 行，而进度判定只看 pending 行
// （上一轮的行留在表里当审批轨迹，状态是 approved/rejected/skipped）。
type Task struct {
	database.TenantModel
	FlowID     idgen.ID   `gorm:"column:flow_id"`
	NodeNo     int        `gorm:"column:node_no"`
	DocType    string     `gorm:"column:doc_type"`
	DocID      idgen.ID   `gorm:"column:doc_id"`
	ApproverID idgen.ID   `gorm:"column:approver_id"`
	Status     string     `gorm:"column:status"`
	DecidedAt  *time.Time `gorm:"column:decided_at"`
	Comment    string     `gorm:"column:comment"`
	// OriginApproverID 转签前的审批人；AddedBy 加签发起人；TransferNote 转签原因。
	OriginApproverID idgen.ID `gorm:"column:origin_approver_id"`
	AddedBy          idgen.ID `gorm:"column:added_by"`
	TransferNote     string   `gorm:"column:transfer_note"`
	// Round 是审批轮次：每重新提交一次 +1，历史行留在表里当轨迹。
	// 判断「本轮是否已裁决」只看它，不看时间（时区）也不看 id（转签沿用旧行 id）。
	Round int `gorm:"column:round_no"`
}

func (Task) TableName() string { return "biz_flow_task" }
