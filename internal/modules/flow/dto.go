package flow

import "nextorder--git/pkg/idgen"

// ---- 视图 ----

// NodeView 是一个审批节点（带出解析后的审批人，前端不用自己猜）。
type NodeView struct {
	ID             idgen.ID `json:"id"`
	NodeNo         int      `json:"nodeNo"`
	Name           string   `json:"name"`
	Mode           string   `json:"mode"`
	ApproverSource string   `json:"approverSource"`
	ApproverRefs   []string `json:"approverRefs"`
	ApproverNames  []string `json:"approverNames"`
	AmountFromCent int64    `json:"amountFromCent"`
	AmountToCent   int64    `json:"amountToCent"`
	TimeoutHours   int      `json:"timeoutHours"`
	Remark         string   `json:"remark"`
}

// FlowView 是一条流程定义。
type FlowView struct {
	ID        idgen.ID   `json:"id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	DocType   string     `json:"docType"`
	Enabled   bool       `json:"enabled"`
	Remark    string     `json:"remark"`
	NodeCount int        `json:"nodeCount"`
	Nodes     []NodeView `json:"nodes,omitempty"`
}

// TaskView 是一条待办/已办任务。
type TaskView struct {
	ID            idgen.ID `json:"id"`
	FlowID        idgen.ID `json:"flowId"`
	FlowName      string   `json:"flowName"`
	NodeNo        int      `json:"nodeNo"`
	NodeName      string   `json:"nodeName"`
	Mode          string   `json:"mode"`
	DocType       string   `json:"docType"`
	DocID         idgen.ID `json:"docId"`
	DocCode       string   `json:"docCode"`
	DocAmountCent int64    `json:"docAmountCent"`
	DocStatus     string   `json:"docStatus"`
	ApproverID    idgen.ID `json:"approverId"`
	ApproverName  string   `json:"approverName"`
	Status        string   `json:"status"`
	Comment       string   `json:"comment"`
	// 加签/转签轨迹：originApproverId 非 0 表示这一行是转签来的；
	// addedBy 非 0 表示这一行是别人加签出来的。
	OriginApproverID idgen.ID `json:"originApproverId"`
	AddedBy          idgen.ID `json:"addedBy"`
	TransferNote     string   `json:"transferNote"`
	DecidedAt        *string  `json:"decidedAt"`
	CreatedAt        string   `json:"createdAt"`
	IsCurrent        bool     `json:"isCurrent"` // 是否属于当前待办节点（顺序审批：只能处理它）
}

// DocView 是「我发起的」列表里的一张单据。
type DocView struct {
	DocType       string     `json:"docType"`
	DocID         idgen.ID   `json:"docId"`
	Code          string     `json:"code"`
	DocDate       string     `json:"docDate"`
	Status        string     `json:"status"`
	OwnerID       idgen.ID   `json:"ownerId"`
	OwnerName     string     `json:"ownerName"`
	AmountCent    int64      `json:"amountCent"`
	FlowName      string     `json:"flowName"`
	CurrentNodeNo int        `json:"currentNodeNo"`
	CurrentNodes  []string   `json:"currentNodes"`
	Tasks         []TaskView `json:"tasks,omitempty"`
}

// RequiredView 回答「这张单要不要走审批」。销售/采购那边只读它，不碰本模块的内部状态。
type RequiredView struct {
	DocType    string     `json:"docType"`
	AmountCent int64      `json:"amountCent"`
	Required   bool       `json:"required"`
	Reason     string     `json:"reason"`
	FlowID     idgen.ID   `json:"flowId"`
	FlowName   string     `json:"flowName"`
	Nodes      []NodeView `json:"nodes"`
}

// SubmitResult 是提交审批的结果。
type SubmitResult struct {
	Required bool       `json:"required"`
	Reason   string     `json:"reason"`
	DocType  string     `json:"docType"`
	DocID    idgen.ID   `json:"docId"`
	Status   string     `json:"status"`
	FlowName string     `json:"flowName"`
	Tasks    []TaskView `json:"tasks"`
}

// DecideResult 是一次审批的结果。
type DecideResult struct {
	TaskID          idgen.ID `json:"taskId"`
	NodePassed      bool     `json:"nodePassed"`
	DocStatus       string   `json:"docStatus"`
	NextNodeNo      int      `json:"nextNodeNo"`
	RemainingInNode int64    `json:"remainingInNode"`
}

// ---- 请求体 ----

// NodeForm 是节点入参。ApproverRefs 是字符串数组：
// approver_source=user 时是用户 ID，=dept 时是部门 ID，=role 时是角色 ID。
type NodeForm struct {
	NodeNo         int      `json:"nodeNo"`
	Name           string   `json:"name"`
	Mode           string   `json:"mode"`
	ApproverSource string   `json:"approverSource"`
	ApproverRefs   []string `json:"approverRefs"`
	AmountFromCent int64    `json:"amountFromCent"`
	AmountToCent   int64    `json:"amountToCent"`
	TimeoutHours   int      `json:"timeoutHours"`
	Remark         string   `json:"remark"`
}

// FlowForm 是流程定义入参（连节点一起提交：节点脱离流程单独存在没有意义）。
type FlowForm struct {
	Code    string     `json:"code"`
	Name    string     `json:"name"`
	DocType string     `json:"docType"`
	Enabled bool       `json:"enabled"`
	Remark  string     `json:"remark"`
	Nodes   []NodeForm `json:"nodes"`
}

// SubmitForm 是提交审批入参。
type SubmitForm struct {
	DocType string   `json:"docType"`
	DocID   idgen.ID `json:"docId"`
}

// DecideForm 是审批裁决入参。
type DecideForm struct {
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

// TransferForm 是转签入参：把当前待办改派给 toUserId。
type TransferForm struct {
	ToUserID idgen.ID `json:"toUserId"`
	Comment  string   `json:"comment"`
}

// AddSignForm 是加签入参：在当前节点再加一个审批人。
type AddSignForm struct {
	UserID  idgen.ID `json:"userId"`
	Comment string   `json:"comment"`
}

// ListQuery 是本模块的列表条件（与各生成文件保持同名结构，便于两侧一致）。
type ListQuery struct {
	Keyword string
	Status  string
	DocType string
	DocID   idgen.ID
	Mine    bool
	All     bool
	Page    int
	Size    int
}
