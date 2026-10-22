package warehouse

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// 库位字段长度与 migrations/business/*/030_warehouse_location.sql 的列宽一致。
const (
	locationCodeMax = 64
	locationNameMax = 120
	locationZoneMax = 64
)

// normalizeLocationForm 做与数据库无关的规整与校验：去首尾空白、必填、长度、状态取值。
// 单独抽出来是为了能不起库直接单测。
func normalizeLocationForm(f LocationForm) (LocationForm, error) {
	f.Code = strings.TrimSpace(f.Code)
	f.Name = strings.TrimSpace(f.Name)
	f.Zone = strings.TrimSpace(f.Zone)
	f.Remark = strings.TrimSpace(f.Remark)
	if f.WarehouseID == 0 {
		return f, badReq("请选择仓库")
	}
	if f.Code == "" {
		return f, badReq("请填写库位编码")
	}
	if f.Name == "" {
		return f, badReq("请填写库位名称")
	}
	if utf8.RuneCountInString(f.Code) > locationCodeMax || utf8.RuneCountInString(f.Name) > locationNameMax ||
		utf8.RuneCountInString(f.Zone) > locationZoneMax {
		return f, badReq("库位字段超过长度限制")
	}
	switch f.Status {
	case "":
		f.Status = locationStatusOn
	case locationStatusOn, locationStatusOff:
	default:
		return f, badReq("库位状态取值不合法：" + f.Status)
	}
	return f, nil
}

func locationView(m *WarehouseLocation, warehouseName string) LocationView {
	return LocationView{
		ID:            m.ID,
		WarehouseID:   m.WarehouseID,
		WarehouseName: warehouseName,
		Code:          m.Code,
		Name:          m.Name,
		Zone:          m.Zone,
		Sort:          m.Sort,
		Status:        m.Status,
		Remark:        m.Remark,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

// getLocation 读一条库位；租户条件由 TenantModel 自动追加。
func (s *Service) getLocation(ctx context.Context, id idgen.ID) (*WarehouseLocation, error) {
	var m WarehouseLocation
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// requireWarehouse 校验仓库存在（软删的不算）；tenant 条件由 TenantModel 自动追加。
func (s *Service) requireWarehouse(ctx context.Context, id idgen.ID) error {
	if id == 0 {
		return badReq("请选择仓库")
	}
	var n int64
	if err := s.db.WithContext(ctx).Model(&Warehouse{}).Where("id = ?", int64(id)).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return response.NotFound("error.not_found").WithMsg("仓库不存在：" + id.String())
	}
	return nil
}

// warehouseNames 批量取仓库名（一次 IN，不做 N+1）。包含已软删的仓库：
// 库位仍挂在它下面时要能显示名称，而不是空白。
func (s *Service) warehouseNames(ctx context.Context, ids []idgen.ID) (map[idgen.ID]string, error) {
	out := map[idgen.ID]string{}
	uniq := make([]idgen.ID, 0, len(ids))
	seen := make(map[idgen.ID]bool, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}
	var rows []Warehouse
	if err := s.db.WithContext(ctx).Unscoped().Select("id", "name").Where("id IN ?", ids64(uniq)).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].ID] = rows[i].Name
	}
	return out, nil
}

// ListLocations 分页列表，支持仓库 / 关键字 / 状态筛选；按 sort 升序、id 升序（排序稳定）。
func (s *Service) ListLocations(ctx context.Context, q LocationQuery) ([]LocationView, int64, error) {
	base := s.db.WithContext(ctx).Model(&WarehouseLocation{})
	if q.WarehouseID != 0 {
		base = base.Where("warehouse_id = ?", int64(q.WarehouseID))
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(code LIKE ? OR name LIKE ? OR zone LIKE ? OR remark LIKE ?)", like, like, like, like)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		base = base.Where("status = ?", st)
	}
	base = base.Session(&gorm.Session{}) // 先 Count 再 Find，需要可重复使用
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []WarehouseLocation
	err := base.Order("sort ASC, id ASC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	whIDs := make([]idgen.ID, len(rows))
	for i := range rows {
		whIDs[i] = rows[i].WarehouseID
	}
	names, err := s.warehouseNames(ctx, whIDs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]LocationView, len(rows))
	for i := range rows {
		out[i] = locationView(&rows[i], names[rows[i].WarehouseID])
	}
	return out, total, nil
}

// GetLocation 返回库位详情（带仓库名）。
func (s *Service) GetLocation(ctx context.Context, id idgen.ID) (*LocationView, error) {
	m, err := s.getLocation(ctx, id)
	if err != nil {
		return nil, err
	}
	names, err := s.warehouseNames(ctx, []idgen.ID{m.WarehouseID})
	if err != nil {
		return nil, err
	}
	v := locationView(m, names[m.WarehouseID])
	return &v, nil
}

// SaveLocation 新增（id 为 0）或修改库位；同一仓库内编码唯一（软删的行不算）。
func (s *Service) SaveLocation(ctx context.Context, id idgen.ID, f LocationForm) (*LocationView, error) {
	f, err := normalizeLocationForm(f)
	if err != nil {
		return nil, err
	}
	if err := s.requireWarehouse(ctx, f.WarehouseID); err != nil {
		return nil, err
	}

	var m WarehouseLocation
	if id != 0 {
		cur, err := s.getLocation(ctx, id)
		if err != nil {
			return nil, err
		}
		m = *cur
	}
	// biz_warehouse_location 带软删除，DB 层不建唯一索引，重复在此拦截。
	var dup int64
	if err := s.db.WithContext(ctx).Model(&WarehouseLocation{}).
		Where("warehouse_id = ? AND code = ? AND id <> ?", int64(f.WarehouseID), f.Code, int64(id)).
		Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, response.Conflict("error.conflict").WithMsg("同一仓库下库位编码已存在：" + f.Code)
	}

	m.WarehouseID = f.WarehouseID
	m.Code = f.Code
	m.Name = f.Name
	m.Zone = f.Zone
	m.Sort = f.Sort
	m.Status = f.Status
	m.Remark = f.Remark
	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	} else if err := db.Save(&m).Error; err != nil {
		return nil, err
	}
	names, err := s.warehouseNames(ctx, []idgen.ID{m.WarehouseID})
	if err != nil {
		return nil, err
	}
	v := locationView(&m, names[m.WarehouseID])
	return &v, nil
}

// DeleteLocations 删除（不存在的 ID 忽略；软删）。
func (s *Service) DeleteLocations(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&WarehouseLocation{}).Error
}
