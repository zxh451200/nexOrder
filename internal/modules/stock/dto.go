package stock

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID          idgen.ID   `json:"id"`
	Code        string     `json:"code"`
	DocType     string     `json:"docType"`
	DocDate     *time.Time `json:"docDate"`
	WarehouseID idgen.ID   `json:"warehouseId"`
	PartnerID   idgen.ID   `json:"partnerId"`
	OwnerID     idgen.ID   `json:"ownerId"`
	Status      string     `json:"status"`
	Remark      string     `json:"remark"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Code        string   `json:"code" binding:"required,max=255"`
	DocType     string   `json:"docType" binding:"max=64"`
	DocDate     *string  `json:"docDate"`
	WarehouseID idgen.ID `json:"warehouseId"`
	PartnerID   idgen.ID `json:"partnerId"`
	OwnerID     idgen.ID `json:"ownerId"`
	Status      string   `json:"status" binding:"max=64"`
	Remark      string   `json:"remark"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
