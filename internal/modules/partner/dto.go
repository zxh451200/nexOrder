package partner

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID         idgen.ID  `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Roles      string    `json:"roles"`
	Contact    string    `json:"contact"`
	Phone      string    `json:"phone"`
	TaxNo      string    `json:"taxNo"`
	CreditCode string    `json:"creditCode"`
	TermDays   int       `json:"termDays"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Code       string `json:"code" binding:"required,max=255"`
	Name       string `json:"name" binding:"max=255"`
	Roles      string `json:"roles" binding:"max=64"`
	Contact    string `json:"contact" binding:"max=255"`
	Phone      string `json:"phone" binding:"max=255"`
	TaxNo      string `json:"taxNo" binding:"max=255"`
	CreditCode string `json:"creditCode" binding:"max=255"`
	TermDays   int    `json:"termDays"`
	Status     string `json:"status" binding:"max=64"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}

// PriceView 是协议价返回体（带商品编码/名称，前端不用再查一次）。
// validFrom / validTo 是 YYYY-MM-DD，空串表示不限。
type PriceView struct {
	ID          idgen.ID  `json:"id"`
	PartnerID   idgen.ID  `json:"partnerId"`
	GoodsID     idgen.ID  `json:"goodsId"`
	GoodsCode   string    `json:"goodsCode"`
	GoodsName   string    `json:"goodsName"`
	MinQtyMilli int64     `json:"minQtyMilli"`
	PriceMicro  int64     `json:"priceMicro"`
	ValidFrom   string    `json:"validFrom"`
	ValidTo     string    `json:"validTo"`
	Remark      string    `json:"remark"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// PriceForm 是新增/改价入参：同一 (partner, goods, minQty, 有效期) 更新原行，
// 带 id 时按 id 修改；不同阶梯各自一行。
type PriceForm struct {
	ID          idgen.ID `json:"id"`
	PartnerID   idgen.ID `json:"partnerId"`
	GoodsID     idgen.ID `json:"goodsId"`
	MinQtyMilli int64    `json:"minQtyMilli"`
	PriceMicro  int64    `json:"priceMicro"`
	ValidFrom   string   `json:"validFrom"`
	ValidTo     string   `json:"validTo"`
	Remark      string   `json:"remark"`
}

// PriceQuery 是协议价列表条件；GoodsID 非 0 时可当「查这一对」的精确查询用。
// QtyMilli / OnDate 可选：给出时只返回数量达到阶梯且有效期覆盖该日期的记录。
type PriceQuery struct {
	PartnerID idgen.ID
	GoodsID   idgen.ID
	Keyword   string
	QtyMilli  *int64
	OnDate    *PriceDate
}

// AddrView 是往来单位地址返回体。
type AddrView struct {
	ID        idgen.ID  `json:"id"`
	PartnerID idgen.ID  `json:"partnerId"`
	Label     string    `json:"label"`
	Contact   string    `json:"contact"`
	Phone     string    `json:"phone"`
	Province  string    `json:"province"`
	City      string    `json:"city"`
	District  string    `json:"district"`
	Detail    string    `json:"detail"`
	IsDefault bool      `json:"isDefault"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AddrForm 是地址新增/修改入参；id 为空即新增。
type AddrForm struct {
	PartnerID idgen.ID `json:"partnerId"`
	Label     string   `json:"label"`
	Contact   string   `json:"contact"`
	Phone     string   `json:"phone"`
	Province  string   `json:"province"`
	City      string   `json:"city"`
	District  string   `json:"district"`
	Detail    string   `json:"detail"`
	IsDefault bool     `json:"isDefault"`
}
