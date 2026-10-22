package warehouse

import (
	"time"

	"nextorder--git/pkg/idgen"
)

// LocationView 是库位接口返回体；warehouseName 由服务层批量补齐（不做 N+1）。
type LocationView struct {
	ID            idgen.ID  `json:"id"`
	WarehouseID   idgen.ID  `json:"warehouseId"`
	WarehouseName string    `json:"warehouseName"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Zone          string    `json:"zone"`
	Sort          int       `json:"sort"`
	Status        string    `json:"status"`
	Remark        string    `json:"remark"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// LocationForm 是库位新增 / 修改的请求体；状态留空按启用处理。
type LocationForm struct {
	WarehouseID idgen.ID `json:"warehouseId"`
	Code        string   `json:"code" binding:"max=64"`
	Name        string   `json:"name" binding:"max=120"`
	Zone        string   `json:"zone" binding:"max=64"`
	Sort        int      `json:"sort"`
	Status      string   `json:"status" binding:"max=16"`
	Remark      string   `json:"remark"`
}

// LocationQuery 是库位列表的查询条件；WarehouseID 为 0 表示不按仓库筛选。
type LocationQuery struct {
	WarehouseID idgen.ID
	Keyword     string
	Status      string
	Page        int
	PageSize    int
}
