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
