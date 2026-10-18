// Package warehouse 由 nexadmin add module 生成：Warehouse 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package warehouse

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Warehouse 对应表 biz_warehouse。软删除，编码唯一性由服务层校验。
type Warehouse struct {
	database.TenantModel
	Code      string         `gorm:"column:code"`
	Name      string         `gorm:"column:name"`
	ManagerID idgen.ID       `gorm:"column:manager_id"`
	Address   string         `gorm:"column:address"`
	Status    string         `gorm:"column:status"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Warehouse) TableName() string { return "biz_warehouse" }
