package goods

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// Import 逐行落库（每行一个事务）。语义与往来单位导入一致：按编码新建或更新非空列。
func (s *Service) Import(ctx context.Context, rows []importRow, parseErrs []ImportError) *ImportResult {
	res := &ImportResult{Errors: make([]ImportError, 0, len(parseErrs))}
	res.Errors = append(res.Errors, parseErrs...)
	for _, r := range rows {
		created, err := s.importOne(ctx, r)
		if err != nil {
			res.Errors = append(res.Errors, ImportError{Row: r.row, Message: err.Error()})
			continue
		}
		if created {
			res.Created++
		} else {
			res.Updated++
		}
	}
	return res
}

func (s *Service) importOne(ctx context.Context, r importRow) (bool, error) {
	// 分类先解析：给出「第 N 行的分类编码不存在」这种能直接改的错误，而不是外键报错。
	var catID idgen.ID
	if r.filled[importHeader[5]] {
		id, err := s.categoryByName(ctx, r.categoryName)
		if err != nil {
			return false, err
		}
		catID = id
	}

	created := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur Goods
		err := tx.Unscoped().Where("code = ?", r.code).First(&cur).Error
		switch {
		case err == nil && cur.DeletedAt.Valid:
			return fmt.Errorf("编码 %s 已存在但处于删除状态，请先恢复或换一个编码", r.code)
		case err == nil:
			upd := map[string]any{"updated_at": time.Now().UTC()}
			setIf := func(col string, idx int, v any) {
				if r.filled[importHeader[idx]] {
					upd[col] = v
				}
			}
			setIf("name", 1, r.name)
			setIf("spec", 2, r.spec)
			setIf("bar_code", 3, r.barCode)
			setIf("unit", 4, r.unit)
			setIf("category_id", 5, int64(catID))
			setIf("cost_method", 6, r.costMethod)
			setIf("shelf_life_days", 7, r.shelfLifeDays)
			setIf("safety_stock_milli", 8, r.safetyStockMilli)
			setIf("status", 9, r.status)
			setIf("remark", 10, r.remark)
			return tx.Model(&Goods{}).Where("id = ?", int64(cur.ID)).Updates(upd).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			cost := r.costMethod
			if cost == "" {
				cost = "moving_avg"
			}
			m := Goods{Code: r.code, Name: r.name, Spec: r.spec, BarCode: r.barCode, Unit: r.unit,
				CategoryID: catID, CostMethod: cost, ShelfLifeDays: r.shelfLifeDays,
				SafetyStockMilli: r.safetyStockMilli, Status: r.status, Remark: r.remark}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
			created = true
			return nil
		default:
			return err
		}
	})
	return created, err
}

// categoryByName 按名称找分类（分类表没有编码列，唯一可对外的标识就是名称）。
// 重名时不替用户猜，直接报错让他在表里写分类 id 之外的办法——目前导入不支持按 id，先保持简单。
func (s *Service) categoryByName(ctx context.Context, name string) (idgen.ID, error) {
	var rows []struct{ ID int64 }
	q := s.db.WithContext(ctx).Table("biz_category").Select("id").Where("name = ? AND deleted_at IS NULL", name)
	if tid, ok := tenant.From(ctx); ok {
		q = q.Where("tenant_id = ?", int64(tid))
	}
	if err := q.Limit(2).Scan(&rows).Error; err != nil {
		return 0, fmt.Errorf("查分类失败: %w", err)
	}
	switch len(rows) {
	case 0:
		return 0, fmt.Errorf("分类「%s」不存在", name)
	case 1:
		return idgen.ID(rows[0].ID), nil
	default:
		return 0, fmt.Errorf("分类「%s」有重名，导入无法确定是哪一个，请先在分类里改名", name)
	}
}
