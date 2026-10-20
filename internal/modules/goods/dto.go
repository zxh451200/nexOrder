package goods

import (
	"encoding/json"

	"time"

	"nextorder--git/pkg/idgen"
)

// View 是接口返回的表示（ID 一律是字符串）。
type View struct {
	ID               idgen.ID        `json:"id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	Spec             string          `json:"spec"`
	BarCode          string          `json:"barCode"`
	Unit             string          `json:"unit"`
	CategoryID       idgen.ID        `json:"categoryId"`
	CostMethod       string          `json:"costMethod"`
	ShelfLifeDays    int             `json:"shelfLifeDays"`
	SafetyStockMilli int64           `json:"safetyStockMilli"`
	Status           string          `json:"status"`
	Remark           string          `json:"remark"`
	Image            json.RawMessage `json:"image"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。
type Form struct {
	Code             string          `json:"code" binding:"required,max=255"`
	Name             string          `json:"name" binding:"max=255"`
	Spec             string          `json:"spec" binding:"max=255"`
	BarCode          string          `json:"barCode" binding:"max=255"`
	Unit             string          `json:"unit" binding:"max=64"`
	CategoryID       idgen.ID        `json:"categoryId"`
	CostMethod       string          `json:"costMethod" binding:"max=64"`
	ShelfLifeDays    int             `json:"shelfLifeDays"`
	SafetyStockMilli int64           `json:"safetyStockMilli"`
	Status           string          `json:"status" binding:"max=64"`
	Remark           string          `json:"remark"`
	Image            json.RawMessage `json:"image"`
}

// ListQuery 是列表查询条件；Filters 的键是固定的列名（来自生成代码，不来自请求）。
type ListQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}

// SKUView 是商品规格返回体。
type SKUView struct {
	ID      idgen.ID `json:"id"`
	GoodsID idgen.ID `json:"goodsId"`
	Code    string   `json:"code"`
	Spec    string   `json:"spec"`
	BarCode string   `json:"barCode"`
	Status  string   `json:"status"`
}

// SKUForm 是规格新增/修改入参；同一商品下编码唯一。
type SKUForm struct {
	GoodsID idgen.ID `json:"goodsId"`
	Code    string   `json:"code"`
	Spec    string   `json:"spec"`
	BarCode string   `json:"barCode"`
	Status  string   `json:"status"`
}
