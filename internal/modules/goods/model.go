// Package goods 由 nexadmin add module 生成：Goods 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package goods

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Goods 对应表 biz_goods。主数据会被历史单据引用，删除走软删除。
type Goods struct {
	database.TenantModel
	Code          string   `gorm:"column:code"`
	Name          string   `gorm:"column:name"`
	Spec          string   `gorm:"column:spec"`
	BarCode       string   `gorm:"column:bar_code"`
	Unit          string   `gorm:"column:unit"`
	CategoryID    idgen.ID `gorm:"column:category_id"`
	CostMethod    string   `gorm:"column:cost_method"`
	ShelfLifeDays int      `gorm:"column:shelf_life_days"`
	// SafetyStockMilli 是安全库存下限（1e-3 数量）；0 表示不预警。
	SafetyStockMilli int64          `gorm:"column:safety_stock_milli"`
	Status           string         `gorm:"column:status"`
	Remark           string         `gorm:"column:remark"`
	Image            string         `gorm:"column:image"`
	DeletedAt        gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Goods) TableName() string { return "biz_goods" }

// GoodsSKU 对应 biz_goods_sku：商品的多规格编码。库存键仍按 仓库+商品+批次，
// SKU 只作为单据明细的规格标识（计划的口径）。
type GoodsSKU struct {
	database.TenantModel
	GoodsID   idgen.ID       `gorm:"column:goods_id"`
	Code      string         `gorm:"column:code"`
	Spec      string         `gorm:"column:spec"`
	BarCode   string         `gorm:"column:bar_code"`
	Status    string         `gorm:"column:status"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (GoodsSKU) TableName() string { return "biz_goods_sku" }
