// Package category 由 nexadmin add module 生成：Category 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package category

import (
	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// Category 对应表 biz_category。软删除，唯一性由服务层按 (kind,name) 校验。
type Category struct {
	database.TenantModel
	Name      string         `gorm:"column:name"`
	Kind      string         `gorm:"column:kind"`
	ParentID  idgen.ID       `gorm:"column:parent_id"`
	Status    string         `gorm:"column:status"`
	Sort      int            `gorm:"column:sort"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Category) TableName() string { return "biz_category" }
