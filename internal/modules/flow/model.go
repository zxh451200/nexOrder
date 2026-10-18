// Package flow 由 nexadmin add module 生成：Flow 的增删改查。
// 模型嵌入 TenantModel（多租户 + 雪花 ID）；业务表不使用 sys_ 前缀。
package flow

import (
	"nextorder--git/core/database"
)

// Flow 对应表 flow。
type Flow struct {
	database.TenantModel
	Code    string `gorm:"column:code"`
	Name    string `gorm:"column:name"`
	DocType string `gorm:"column:doc_type"`
	Mode    string `gorm:"column:mode"`
	Enabled bool   `gorm:"column:enabled"`
	Remark  string `gorm:"column:remark"`
}

func (Flow) TableName() string { return "flow" }
