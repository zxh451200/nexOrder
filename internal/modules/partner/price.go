package partner

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// ListPrices 返回协议价（可按往来单位 / 商品 / 商品关键字过滤），带商品名称与编码。
// 同一 (partner, goods) 可有多条阶梯，按 min_qty_milli 降序；给了 QtyMilli / OnDate
// 时只保留「数量达到阶梯且有效期覆盖该日期」的记录，第一条即当前最优价。
// 不传 QtyMilli / OnDate 时保持旧行为：返回全部阶梯。
func (s *Service) ListPrices(ctx context.Context, q PriceQuery) ([]PriceView, error) {
	tx := s.db.WithContext(ctx).Model(&PartnerPrice{})
	if q.PartnerID != 0 {
		tx = tx.Where("partner_id = ?", int64(q.PartnerID))
	}
	if q.GoodsID != 0 {
		tx = tx.Where("goods_id = ?", int64(q.GoodsID))
	}
	if q.QtyMilli != nil {
		tx = tx.Where("min_qty_milli <= ?", *q.QtyMilli)
	}
	if q.OnDate != nil {
		day := q.OnDate.String()
		// 空值视为不限；当天含（valid_from <= 当天 <= valid_to）。
		tx = tx.Where("(valid_from IS NULL OR valid_from <= ?) AND (valid_to IS NULL OR valid_to >= ?)", day, day)
	}
	var rows []PartnerPrice
	if err := tx.Order("min_qty_milli DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return s.priceViews(ctx, rows, strings.TrimSpace(q.Keyword))
}

// SavePrice 新增或更新一条阶梯价。
//
// 规则：
//   - min_qty >= 0，有效期区间合法（from <= to，同一天允许）；
//   - 带 id 时按 id 修改原行；
//   - 不带 id 时，若同一 (partner, goods, min_qty, valid_from, valid_to) 已存在，
//     更新原行而不是再插一条（四元组完全相同的视为同一条阶梯）；
//   - 带 id 修改后又与另一条阶梯完全重复时，合并到已存在的那条并软删当前行，避免重复。
func (s *Service) SavePrice(ctx context.Context, f PriceForm) (*PriceView, error) {
	if f.PartnerID == 0 || f.GoodsID == 0 {
		return nil, badReq("请选择往来单位与商品")
	}
	if f.PriceMicro < 0 {
		return nil, badReq("协议价不能为负数")
	}
	if f.MinQtyMilli < 0 {
		return nil, badReq("最小数量不能为负数")
	}
	from, err := ParsePriceDate(f.ValidFrom)
	if err != nil {
		return nil, badReq("有效期开始格式应为 YYYY-MM-DD")
	}
	to, err := ParsePriceDate(f.ValidTo)
	if err != nil {
		return nil, badReq("有效期结束格式应为 YYYY-MM-DD")
	}
	if from != nil && to != nil && from.After(*to) {
		return nil, badReq("有效期开始不能晚于结束")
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

	db := s.db.WithContext(ctx)
	var editing *PartnerPrice
	if f.ID != 0 {
		var cur PartnerPrice
		err := db.First(&cur, "id = ?", int64(f.ID)).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		if err != nil {
			return nil, err
		}
		editing = &cur
	}

	dup, err := s.findPriceTier(ctx, f.PartnerID, f.GoodsID, f.MinQtyMilli, from, to, f.ID)
	if err != nil {
		return nil, err
	}

	var m PartnerPrice
	switch {
	case dup != nil:
		// 已有完全相同的阶梯：改这一条的原行。
		if err := db.Model(dup).Updates(map[string]any{
			"price_micro": f.PriceMicro,
			"remark":      remark,
		}).Error; err != nil {
			return nil, err
		}
		dup.PriceMicro, dup.Remark = f.PriceMicro, remark
		if editing != nil && editing.ID != dup.ID {
			// 把当前编辑行并进原行后删掉，保证同一阶梯只有一条。
			if err := db.Delete(editing).Error; err != nil {
				return nil, err
			}
		}
		m = *dup
	case editing != nil:
		updates := map[string]any{
			"partner_id":    int64(f.PartnerID),
			"goods_id":      int64(f.GoodsID),
			"min_qty_milli": f.MinQtyMilli,
			"price_micro":   f.PriceMicro,
			"valid_from":    from,
			"valid_to":      to,
			"remark":        remark,
		}
		if err := db.Model(editing).Updates(updates).Error; err != nil {
			return nil, err
		}
		editing.PartnerID, editing.GoodsID = f.PartnerID, f.GoodsID
		editing.MinQtyMilli, editing.PriceMicro = f.MinQtyMilli, f.PriceMicro
		editing.ValidFrom, editing.ValidTo = from, to
		editing.Remark = remark
		m = *editing
	default:
		m = PartnerPrice{
			PartnerID:   f.PartnerID,
			GoodsID:     f.GoodsID,
			MinQtyMilli: f.MinQtyMilli,
			PriceMicro:  f.PriceMicro,
			ValidFrom:   from,
			ValidTo:     to,
			Remark:      remark,
		}
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	}

	// 更新走的是 map / 批量更新，Go 结构体上的 updated_at 不会自动刷新，
	// 返回体里给一个与库内同一时刻的值；列表页会用接口返回值即时刷新。
	m.UpdatedAt = time.Now().UTC()
	views, err := s.priceViews(ctx, []PartnerPrice{m}, "")
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, response.NotFound("error.not_found")
	}
	return &views[0], nil
}

// findPriceTier 按「伙伴 + 商品 + 最小数量 + 有效期起止」查已有阶梯；exclude 非 0 时排除该行。
// 日期为空用 IS NULL 比较（SQL 里 NULL = NULL 不成立，不能直接用等号）。
func (s *Service) findPriceTier(ctx context.Context, partnerID, goodsID idgen.ID, minQty int64, from, to *PriceDate, exclude idgen.ID) (*PartnerPrice, error) {
	q := s.db.WithContext(ctx).Model(&PartnerPrice{}).
		Where("partner_id = ? AND goods_id = ? AND min_qty_milli = ?", int64(partnerID), int64(goodsID), minQty)
	if from == nil {
		q = q.Where("valid_from IS NULL")
	} else {
		q = q.Where("valid_from = ?", from.String())
	}
	if to == nil {
		q = q.Where("valid_to IS NULL")
	} else {
		q = q.Where("valid_to = ?", to.String())
	}
	if exclude != 0 {
		q = q.Where("id <> ?", int64(exclude))
	}
	var m PartnerPrice
	err := q.Order("id ASC").First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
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
			GoodsCode: g.Code, GoodsName: g.Name,
			MinQtyMilli: r.MinQtyMilli, PriceMicro: r.PriceMicro,
			ValidFrom: priceDateText(r.ValidFrom), ValidTo: priceDateText(r.ValidTo),
			Remark: r.Remark, UpdatedAt: r.UpdatedAt,
		})
	}
	return out, nil
}

// priceDateText 把可空日期转成接口用的 YYYY-MM-DD（空值给空串）。
func priceDateText(d *PriceDate) string {
	if d == nil {
		return ""
	}
	return d.String()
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
