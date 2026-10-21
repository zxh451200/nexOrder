package expense

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// Form 是新增 / 修改费用单的请求体。金额是分，前端负责元→分换算。
type Form struct {
	Code       string   `json:"code" binding:"max=64"`
	Kind       string   `json:"kind" binding:"max=16"`
	Category   string   `json:"category" binding:"max=64"`
	PartnerID  idgen.ID `json:"partnerId"`
	DocDate    *string  `json:"docDate"`
	AmountCent int64    `json:"amountCent"`
	Method     string   `json:"method" binding:"max=64"`
	Account    string   `json:"account" binding:"max=128"`
	OwnerID    idgen.ID `json:"ownerId"`
	Remark     string   `json:"remark"`
}

// View 是列表与详情共用的返回体；ID 一律字符串。
type View struct {
	ID          idgen.ID  `json:"id"`
	Code        string    `json:"code"`
	Kind        string    `json:"kind"`
	Category    string    `json:"category"`
	PartnerID   idgen.ID  `json:"partnerId"`
	PartnerCode string    `json:"partnerCode"`
	PartnerName string    `json:"partnerName"`
	DocDate     time.Time `json:"docDate"`
	AmountCent  int64     `json:"amountCent"`
	Method      string    `json:"method"`
	Account     string    `json:"account"`
	Status      string    `json:"status"`
	OwnerID     idgen.ID  `json:"ownerId"`
	OwnerName   string    `json:"ownerName"`
	Period      string    `json:"period"`
	Remark      string    `json:"remark"`
	Actions     []string  `json:"actions"`
	Editable    bool      `json:"editable"`
}

// ListQuery 是列表筛选条件：关键字命中单号 / 类别 / 备注。
type ListQuery struct {
	Keyword  string
	Kind     string
	Status   string
	Page     int
	PageSize int
}
