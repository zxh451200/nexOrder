// Package partner 由 nexadmin add module 生成：Partner 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package partner

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Partner 对应表 biz_partner。往来单位（客户/供应商同表，roles 区分）。软删除。
type Partner struct {
	database.TenantModel
	Code       string `gorm:"column:code"`
	Name       string `gorm:"column:name"`
	Roles      string `gorm:"column:roles"`
	Contact    string `gorm:"column:contact"`
	Phone      string `gorm:"column:phone"`
	TaxNo      string `gorm:"column:tax_no"`
	CreditCode string `gorm:"column:credit_code"`
	TermDays   int    `gorm:"column:term_days"`
	Status     string `gorm:"column:status"`

	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Partner) TableName() string { return "biz_partner" }

// PartnerPrice 对应 biz_partner_price：往来单位与商品的价格策略（1e-4 元）。
// 同一 (partner, goods) 可有多条阶梯：min_qty_milli 是起始数量，
// valid_from / valid_to 是有效期（NULL 表示不限）；删除是软删。
type PartnerPrice struct {
	database.TenantModel
	PartnerID   idgen.ID       `gorm:"column:partner_id"`
	GoodsID     idgen.ID       `gorm:"column:goods_id"`
	MinQtyMilli int64          `gorm:"column:min_qty_milli"`
	PriceMicro  int64          `gorm:"column:price_micro"`
	ValidFrom   *PriceDate     `gorm:"column:valid_from"`
	ValidTo     *PriceDate     `gorm:"column:valid_to"`
	Remark      string         `gorm:"column:remark"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (PartnerPrice) TableName() string { return "biz_partner_price" }

// PartnerAddr 对应 biz_partner_addr：一个往来单位可有多个地址，
// 默认地址每个往来单位最多一条（服务层在同一事务里清旧默认）。
type PartnerAddr struct {
	database.TenantModel
	PartnerID idgen.ID       `gorm:"column:partner_id"`
	Label     string         `gorm:"column:label"`
	Contact   string         `gorm:"column:contact"`
	Phone     string         `gorm:"column:phone"`
	Province  string         `gorm:"column:province"`
	City      string         `gorm:"column:city"`
	District  string         `gorm:"column:district"`
	Detail    string         `gorm:"column:detail"`
	IsDefault bool           `gorm:"column:is_default"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (PartnerAddr) TableName() string { return "biz_partner_addr" }
