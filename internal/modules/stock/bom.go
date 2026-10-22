package stock

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// ListBOMs 分页查物料清单。关键字匹配 BOM 编码/名称或成品编码/名称。
func (s *Service) ListBOMs(ctx context.Context, keyword string, page, pageSize int) ([]BOMView, int64, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := s.db.WithContext(ctx).Model(&GoodsBOM{}).Where("tenant_id = ?", tid)
	if kw := strings.TrimSpace(keyword); kw != "" {
		var ids []idgen.ID
		if err := s.db.WithContext(ctx).Model(&goodsRow{}).Select("id").
			Where("name LIKE ? OR code LIKE ?", likeArg(kw), likeArg(kw)).Limit(500).Scan(&ids).Error; err != nil {
			return nil, 0, fmt.Errorf("stock: 按关键字查成品失败: %w", err)
		}
		if len(ids) > 0 {
			base = base.Where("(code LIKE ? OR name LIKE ? OR goods_id IN ?)", likeArg(kw), likeArg(kw), idList(ids))
		} else {
			base = base.Where("(code LIKE ? OR name LIKE ?)", likeArg(kw), likeArg(kw))
		}
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 统计物料清单失败: %w", err)
	}
	var rows []GoodsBOM
	if err := base.Session(&gorm.Session{}).Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查物料清单失败: %w", err)
	}
	return s.bomViews(ctx, s.db, tid, rows)
}

// GetBOM 返回单张物料清单。
func (s *Service) GetBOM(ctx context.Context, id idgen.ID) (*BOMView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	var row GoodsBOM
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), tid).First(&row).Error; err != nil {
		if isNotFound(err) {
			return nil, errDocGone()
		}
		return nil, fmt.Errorf("stock: 查物料清单失败: %w", err)
	}
	views, _, err := s.bomViews(ctx, s.db, tid, []GoodsBOM{row})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, errDocGone()
	}
	return &views[0], nil
}

func (s *Service) bomViews(ctx context.Context, tx *gorm.DB, tid int64, rows []GoodsBOM) ([]BOMView, int64, error) {
	out := make([]BOMView, 0, len(rows))
	if len(rows) == 0 {
		return out, 0, nil
	}
	bomIDs := make([]idgen.ID, 0, len(rows))
	goodsIDs := make([]idgen.ID, 0, len(rows))
	for _, r := range rows {
		bomIDs = append(bomIDs, r.ID)
		goodsIDs = append(goodsIDs, r.GoodsID)
	}
	var items []GoodsBOMItem
	if err := tx.WithContext(ctx).Where("bom_id IN ?", idList(bomIDs)).Order("line_no ASC").Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("stock: 查物料清单明细失败: %w", err)
	}
	for _, it := range items {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	names, err := s.loadGoodsLabels(ctx, tx, tid, dedup(goodsIDs))
	if err != nil {
		return nil, 0, err
	}
	byBOM := map[idgen.ID][]BOMItemView{}
	for _, it := range items {
		byBOM[it.BOMID] = append(byBOM[it.BOMID], BOMItemView{
			ID: it.ID, LineNo: it.LineNo, GoodsID: it.GoodsID,
			GoodsCode: names[it.GoodsID].Code, GoodsName: names[it.GoodsID].Name,
			QtyMilli: it.QtyMilli, LossRateMicro: it.LossRateMicro, Remark: it.Remark,
		})
	}
	for _, r := range rows {
		v := BOMView{
			ID: r.ID, Code: r.Code, GoodsID: r.GoodsID, GoodsName: names[r.GoodsID].Name,
			Name: r.Name, OutputQtyMilli: r.OutputQtyMilli, Enabled: r.Enabled,
			Remark: r.Remark, Items: byBOM[r.ID], CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		if v.Items == nil {
			v.Items = []BOMItemView{}
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

type goodsLabel struct{ Code, Name string }

// loadGoodsLabels 一次取商品编码与名称，供物料清单/组装单带出。
func (s *Service) loadGoodsLabels(ctx context.Context, tx *gorm.DB, tid int64, ids []idgen.ID) (map[idgen.ID]goodsLabel, error) {
	out := map[idgen.ID]goodsLabel{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   idgen.ID `gorm:"column:id"`
		Code string   `gorm:"column:code"`
		Name string   `gorm:"column:name"`
	}
	if err := tx.WithContext(ctx).Raw("SELECT id, code, name FROM biz_goods WHERE tenant_id = ? AND id IN ?",
		tid, idList(ids)).Scan(&rows).Error; err != nil {
		return out, fmt.Errorf("stock: 查商品名称失败: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = goodsLabel{Code: r.Code, Name: r.Name}
	}
	return out, nil
}

// SaveBOM 新建或修改物料清单。成品、组件都必须属于本租户且在商品档案里存在。
func (s *Service) SaveBOM(ctx context.Context, id idgen.ID, f BOMForm) (*BOMView, error) {
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}
	if f.GoodsID == 0 {
		return nil, badReq("请选择成品")
	}
	if f.OutputQtyMilli <= 0 {
		return nil, badReq("产出数量必须大于 0")
	}
	if len(f.Items) == 0 {
		return nil, badReq("物料清单至少需要一个组件")
	}
	seen := map[int64]bool{}
	for _, it := range f.Items {
		if it.GoodsID == 0 {
			return nil, badReq("组件不能为空")
		}
		if it.GoodsID == f.GoodsID {
			return nil, badReq("成品不能作为自己的组件")
		}
		if it.QtyMilli <= 0 {
			return nil, badReq("组件用量必须大于 0")
		}
		if it.LossRateMicro < 0 || it.LossRateMicro > 1_000_000 {
			return nil, badReq("损耗率应在 0~100% 之间")
		}
		if seen[int64(it.GoodsID)] {
			return nil, badReq("同一个组件在物料清单里只能出现一次")
		}
		seen[int64(it.GoodsID)] = true
	}
	ids := []idgen.ID{f.GoodsID}
	for _, it := range f.Items {
		ids = append(ids, it.GoodsID)
	}
	labels, err := s.loadGoodsLabels(ctx, s.db, tid, dedup(ids))
	if err != nil {
		return nil, err
	}
	if len(labels) != len(dedup(ids)) {
		return nil, badReq("物料清单引用了不存在或不属于本租户的商品")
	}
	code := strings.TrimSpace(f.Code)
	if code == "" {
		return nil, badReq("物料清单编码不能为空")
	}
	var savedID idgen.ID
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var dup int64
		q := tx.Model(&GoodsBOM{}).Where("tenant_id = ? AND code = ? AND deleted_at IS NULL", tid, code)
		if id != 0 {
			q = q.Where("id <> ?", int64(id))
		}
		if err := q.Count(&dup).Error; err != nil {
			return fmt.Errorf("stock: 查物料清单编码失败: %w", err)
		}
		if dup > 0 {
			return conflict("物料清单编码 " + code + " 已存在")
		}
		if f.Enabled {
			q = tx.Model(&GoodsBOM{}).Where("tenant_id = ? AND goods_id = ? AND enabled = ? AND deleted_at IS NULL",
				tid, int64(f.GoodsID), true)
			if id != 0 {
				q = q.Where("id <> ?", int64(id))
			}
			if err := q.Count(&dup).Error; err != nil {
				return fmt.Errorf("stock: 查同成品物料清单失败: %w", err)
			}
			if dup > 0 {
				return conflict("该成品已有启用的物料清单，请先停用旧版本")
			}
		}
		var cur GoodsBOM
		if id != 0 {
			if err := tx.Where("id = ? AND tenant_id = ?", int64(id), tid).First(&cur).Error; err != nil {
				if isNotFound(err) {
					return errDocGone()
				}
				return fmt.Errorf("stock: 查物料清单失败: %w", err)
			}
		}
		cur.TenantID = idgen.ID(tid)
		cur.Code = code
		cur.GoodsID = f.GoodsID
		cur.Name = strings.TrimSpace(f.Name)
		cur.OutputQtyMilli = f.OutputQtyMilli
		cur.Enabled = f.Enabled
		cur.Remark = strings.TrimSpace(f.Remark)
		if id == 0 {
			if err := tx.Create(&cur).Error; err != nil {
				return fmt.Errorf("stock: 新建物料清单失败: %w", err)
			}
		} else if err := tx.Save(&cur).Error; err != nil {
			return fmt.Errorf("stock: 保存物料清单失败: %w", err)
		}
		savedID = cur.ID
		if err := tx.Where("bom_id = ?", int64(cur.ID)).Delete(&GoodsBOMItem{}).Error; err != nil {
			return fmt.Errorf("stock: 清理物料清单明细失败: %w", err)
		}
		for i, it := range f.Items {
			row := GoodsBOMItem{
				BOMID: cur.ID, LineNo: i + 1, GoodsID: it.GoodsID, QtyMilli: it.QtyMilli,
				LossRateMicro: it.LossRateMicro, Remark: strings.TrimSpace(it.Remark),
			}
			row.TenantID = idgen.ID(tid)
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("stock: 写物料清单明细失败: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetBOM(ctx, savedID)
}

// DeleteBOMs 删除物料清单。已被组装单引用的清单拒绝删除，避免历史单据失去解释。
func (s *Service) DeleteBOMs(ctx context.Context, ids []idgen.ID) error {
	tid, err := tenantID(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return badReq("请选择要删除的物料清单")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, id := range ids {
			var n int64
			if err := tx.Model(&Assembly{}).Where("tenant_id = ? AND bom_id = ? AND deleted_at IS NULL", tid, int64(id)).Count(&n).Error; err != nil {
				return fmt.Errorf("stock: 查组装单引用失败: %w", err)
			}
			if n > 0 {
				return response.Conflict("error.conflict").WithMsg("物料清单已被组装单引用，不能删除；可停用")
			}
			if err := tx.Where("bom_id = ?", int64(id)).Delete(&GoodsBOMItem{}).Error; err != nil {
				return fmt.Errorf("stock: 删物料清单明细失败: %w", err)
			}
			if err := tx.Where("id = ? AND tenant_id = ?", int64(id), tid).Delete(&GoodsBOM{}).Error; err != nil {
				return fmt.Errorf("stock: 删物料清单失败: %w", err)
			}
		}
		return nil
	})
}
