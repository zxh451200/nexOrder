package purchase

import (
	"context"
	"fmt"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// PriceHint 是某供应商卖过某商品的最近一次成交价（录单参考）。
type PriceHint struct {
	PriceMicro int64  `json:"priceMicro"`
	DocDate    string `json:"docDate"`
	Code       string `json:"code"`
}

// PriceHint 查最近采购成交价：只看已生效的采购单，按业务日期倒序取第一行。
// 日期在 Go 侧格式化，不把 MySQL/PG 的日期函数方言带进业务查询。
func (s *Service) PriceHint(ctx context.Context, supplier idgen.ID, goods idgen.ID) (*PriceHint, error) {
	if supplier == 0 || goods == 0 {
		return nil, badCalc("需要指定供应商与商品")
	}
	tid, ok := tenant.From(ctx)
	if !ok {
		return nil, badCalc("缺少租户上下文")
	}
	var row struct {
		PriceMicro int64
		DocDate    time.Time
		Code       string
	}
	err := s.db.WithContext(ctx).Raw(
		`SELECT i.unit_price_micro AS price_micro, d.doc_date, d.code
		 FROM biz_purchase_item i
		 JOIN biz_purchase d ON d.id = i.doc_id AND d.tenant_id = i.tenant_id
		 WHERE i.tenant_id = ? AND d.supplier_id = ? AND i.goods_id = ?
		   AND d.deleted_at IS NULL AND d.status IN ?
		 ORDER BY d.doc_date DESC, d.id DESC, i.line_no ASC LIMIT 1`,
		int64(tid), int64(supplier), int64(goods), docflow.EffectiveStatuses).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("purchase: 查最近成交价失败: %w", err)
	}
	if row.Code == "" {
		return nil, nil
	}
	return &PriceHint{PriceMicro: row.PriceMicro, DocDate: row.DocDate.Format("2006-01-02"), Code: row.Code}, nil
}
