package flow

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID        idgen.ID  `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	DocType   string    `json:"docType"`
	Mode      string    `json:"mode"`
	Enabled   bool      `json:"enabled"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Code    string `json:"code" binding:"required,max=255"`
	Name    string `json:"name" binding:"max=255"`
	DocType string `json:"docType" binding:"max=64"`
	Mode    string `json:"mode" binding:"max=64"`
	Enabled bool   `json:"enabled"`
	Remark  string `json:"remark"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}
