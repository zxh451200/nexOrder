package docprint

import (
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// PrintTemplate 对应 biz_print_template（表结构见 migrations/business/015_print.sql，已冻结）。
// 坐标与尺寸都是毫米，存在 elements 里的数组 JSON 中；列名与类型不许自行增删。
type PrintTemplate struct {
	database.TenantModel
	Code           string         `gorm:"column:code"`
	Name           string         `gorm:"column:name"`
	DocType        string         `gorm:"column:doc_type"`
	PageSize       string         `gorm:"column:page_size"`
	Orientation    string         `gorm:"column:orientation"`
	MarginTopMM    int            `gorm:"column:margin_top_mm"`
	MarginBottomMM int            `gorm:"column:margin_bottom_mm"`
	MarginLeftMM   int            `gorm:"column:margin_left_mm"`
	MarginRightMM  int            `gorm:"column:margin_right_mm"`
	HeaderText     string         `gorm:"column:header_text"`
	FooterText     string         `gorm:"column:footer_text"`
	ShowLogo       bool           `gorm:"column:show_logo"`
	Elements       string         `gorm:"column:elements"`
	Enabled        bool           `gorm:"column:enabled"`
	Remark         string         `gorm:"column:remark"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (PrintTemplate) TableName() string { return "biz_print_template" }

// PrintLog 对应 biz_print_log：每次打印/重印都记一行，事后可追溯（仓库发货纠纷要的就是这个）。
// 表没有 deleted_at：留痕不能软删，也不给删除接口。
type PrintLog struct {
	database.TenantModel
	DocType      string    `gorm:"column:doc_type"`
	DocID        idgen.ID  `gorm:"column:doc_id"`
	DocCode      string    `gorm:"column:doc_code"`
	TemplateCode string    `gorm:"column:template_code"`
	OperatorID   idgen.ID  `gorm:"column:operator_id"`
	Copies       int       `gorm:"column:copies"`
	FileID       idgen.ID  `gorm:"column:file_id"`
	PrintedAt    time.Time `gorm:"column:printed_at"`
	Remark       string    `gorm:"column:remark"`
}

func (PrintLog) TableName() string { return "biz_print_log" }
