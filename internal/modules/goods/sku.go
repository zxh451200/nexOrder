package goods

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// ListSKUs 返回规格：按商品过滤；enabled=true 时只返回启用的（录单下拉用）。
func (s *Service) ListSKUs(ctx context.Context, goodsID idgen.ID, keyword string, enabled bool) ([]SKUView, error) {
	tx := s.db.WithContext(ctx).Model(&GoodsSKU{})
	if goodsID != 0 {
		tx = tx.Where("goods_id = ?", int64(goodsID))
	}
	if enabled {
		tx = tx.Where("status = ?", "1")
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("code LIKE ? OR spec LIKE ? OR bar_code LIKE ?", like, like, like)
	}
	var rows []GoodsSKU
	if err := tx.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]SKUView, 0, len(rows))
	for _, r := range rows {
		out = append(out, skuView(r))
	}
	return out, nil
}

// SaveSKU 新增或修改规格；同一商品下编码唯一（软删的不算）。
func (s *Service) SaveSKU(ctx context.Context, id idgen.ID, f SKUForm) (*SKUView, error) {
	if f.GoodsID == 0 {
		return nil, badReq("缺少商品")
	}
	if _, err := s.get(ctx, f.GoodsID); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(f.Code)
	if code == "" {
		return nil, badReq("规格编码不能为空")
	}
	if len(code) > 64 || len(strings.TrimSpace(f.Spec)) > 255 || len(strings.TrimSpace(f.BarCode)) > 64 {
		return nil, badReq("规格字段超过长度限制")
	}
	var dup int64
	if err := s.db.WithContext(ctx).Model(&GoodsSKU{}).
		Where("goods_id = ? AND code = ? AND id <> ?", int64(f.GoodsID), code, int64(id)).
		Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, badReq("同一商品下规格编码不能重复")
	}

	var row GoodsSKU
	if id != 0 {
		if err := s.db.WithContext(ctx).Where("id = ? AND goods_id = ?", int64(id), int64(f.GoodsID)).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, response.NotFound("error.not_found")
			}
			return nil, err
		}
	} else {
		row.GoodsID = f.GoodsID
	}
	row.Code, row.Spec, row.BarCode = code, strings.TrimSpace(f.Spec), strings.TrimSpace(f.BarCode)
	status := strings.TrimSpace(f.Status)
	if status == "" {
		status = "1"
	}
	row.Status = status
	if row.ID == 0 {
		if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
			return nil, err
		}
	} else if err := s.db.WithContext(ctx).Model(&row).Select("code", "spec", "bar_code", "status").Updates(&row).Error; err != nil {
		return nil, err
	}
	v := skuView(row)
	return &v, nil
}

// DeleteSKU 软删一条规格。
func (s *Service) DeleteSKU(ctx context.Context, id idgen.ID) error {
	var row GoodsSKU
	if err := s.db.WithContext(ctx).First(&row, "id = ?", int64(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NotFound("error.not_found")
		}
		return err
	}
	return s.db.WithContext(ctx).Delete(&row).Error
}

func skuView(r GoodsSKU) SKUView {
	return SKUView{ID: r.ID, GoodsID: r.GoodsID, Code: r.Code, Spec: r.Spec, BarCode: r.BarCode, Status: r.Status}
}
