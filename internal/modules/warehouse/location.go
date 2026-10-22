package warehouse

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// WarehouseLocation 对应表 biz_warehouse_location：仓库下的库位（区 / 架 / 位）。
// 库位只做存放位置与单据留痕，库存台账的唯一键仍是 (tenant_id, warehouse_id, goods_id, batch_id)；
// 按库位结存由 biz_stock_ledger.location_id 聚合得出（见 stock 模块）。
type WarehouseLocation struct {
	database.TenantModel
	WarehouseID idgen.ID       `gorm:"column:warehouse_id"`
	Code        string         `gorm:"column:code"`
	Name        string         `gorm:"column:name"`
	Zone        string         `gorm:"column:zone"`
	Sort        int            `gorm:"column:sort"`
	Status      string         `gorm:"column:status"`
	Remark      string         `gorm:"column:remark"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (WarehouseLocation) TableName() string { return "biz_warehouse_location" }

// 库位状态沿用框架字典 sys_status 的两个取值：1 启用、0 停用。
const (
	locationStatusOn  = "1"
	locationStatusOff = "0"
)
