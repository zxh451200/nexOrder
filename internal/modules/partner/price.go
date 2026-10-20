package partner

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// ListPrices 返回协议价（可按往来单位 / 商品 / 商品关键字过滤），带商品名称与编码。
func (s *Service) ListPrices(ctx context.Context, q PriceQuery) ([]PriceView, error) {
	tx := s.db.WithContext(ctx).Model(&PartnerPrice{})
	if q.PartnerID != 0 {
		tx = tx.Where("partner_id = ?", int64(q.PartnerID))
	}
	if q.GoodsID != 0 {
		tx = tx.Where("goods_id = ?", int64(q.GoodsID))
	}
	var rows []PartnerPrice
	if err := tx.Order("updated_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return s.priceViews(ctx, rows, strings.TrimSpace(q.Keyword))
}

// SavePrice 新增或更新一条协议价：同一 (partner, goods) 只保留一行。
func (s *Service) SavePrice(ctx context.Context, f PriceForm) (*PriceView, error) {
	if f.PartnerID == 0 || f.GoodsID == 0 {
		return nil, badReq("请选择往来单位与商品")
	}
	if f.PriceMicro < 0 {
		return nil, badReq("协议价不能为负数")
	}
	if _, err := s.get(ctx, f.PartnerID); err != nil {
		return nil, err
	}
	if err := s.ensureGoods(ctx, f.GoodsID); err != nil {
		return nil, err
	}
	remark := strings.TrimSpace(f.Remark)
	if len(remark) > 500 {
		return nil, badReq("备注不能超过 500 个字符")
	}

	var m PartnerPrice
	err := s.db.WithContext(ctx).Where("partner_id = ? AND goods_id = ?", int64(f.PartnerID), int64(f.GoodsID)).First(&m).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		m = PartnerPrice{PartnerID: f.PartnerID, GoodsID: f.GoodsID, PriceMicro: f.PriceMicro, Remark: remark}
		if err := s.db.WithContext(ctx).Create(&m).Error; err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err := s.db.WithContext(ctx).Model(&m).
			Updates(map[string]any{"price_micro": f.PriceMicro, "remark": remark}).Error; err != nil {
			return nil, err
		}
		m.PriceMicro, m.Remark = f.PriceMicro, remark
	}

	views, err := s.priceViews(ctx, []PartnerPrice{m}, "")
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, response.NotFound("error.not_found")
	}
	return &views[0], nil
}

// DeletePrice 软删一条协议价。
func (s *Service) DeletePrice(ctx context.Context, id idgen.ID) error {
	var m PartnerPrice
	if err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NotFound("error.not_found")
		}
		return err
	}
	return s.db.WithContext(ctx).Delete(&m).Error
}

// priceViews 批量回带商品编码/名称；keyword 对商品编码与名称做 LIKE（参数化）。
func (s *Service) priceViews(ctx context.Context, rows []PartnerPrice, keyword string) ([]PriceView, error) {
	out := make([]PriceView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, int64(r.GoodsID))
	}
	var goods []struct {
		ID   int64
		Code string
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_goods").Select("id, code, name").
		Where("id IN ?", ids).Scan(&goods).Error; err != nil {
		return nil, err
	}
	byID := map[int64]struct{ Code, Name string }{}
	for _, g := range goods {
		byID[g.ID] = struct{ Code, Name string }{Code: g.Code, Name: g.Name}
	}
	for _, r := range rows {
		g := byID[int64(r.GoodsID)]
		if keyword != "" && !strings.Contains(strings.ToLower(g.Code), strings.ToLower(keyword)) &&
			!strings.Contains(strings.ToLower(g.Name), strings.ToLower(keyword)) {
			continue
		}
		out = append(out, PriceView{
			ID: r.ID, PartnerID: r.PartnerID, GoodsID: r.GoodsID,
			GoodsCode: g.Code, GoodsName: g.Name, PriceMicro: r.PriceMicro,
			Remark: r.Remark, UpdatedAt: r.UpdatedAt,
		})
	}
	return out, nil
}

// ensureGoods 确认商品存在；biz_goods 是原生表查询，租户条件要显式带。
func (s *Service) ensureGoods(ctx context.Context, id idgen.ID) error {
	tid, ok := tenant.From(ctx)
	if !ok || tid == 0 {
		return response.Unauthorized("error.unauthorized").WithMsg("缺少租户上下文")
	}
	var n int64
	if err := s.db.WithContext(ctx).Table("biz_goods").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", int64(id), int64(tid)).
		Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return badReq("商品不存在")
	}
	return nil
}
