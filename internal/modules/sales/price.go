package sales

import (
	"context"
	"fmt"
	"time"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// PriceHint 是某客户买过某商品的最近一次成交价（录单时的参考价）。
type PriceHint struct {
	PriceMicro int64  `json:"priceMicro"`
	DocDate    string `json:"docDate"`
	Code       string `json:"code"`
}

// PriceHint 查最近成交价：只看已生效的销售单，按业务日期倒序取第一行。
//
// 不按操作者数据范围裁剪：这是「本公司卖给这个客户的历史价」，
// 按业务员裁剪会让新人拿不到任何参考价。只返回价格与日期，不暴露单据明细。
// 日期在 Go 侧格式化，不用 DATE_FORMAT/to_char —— 两引擎的写法不同，别把方言带进业务查询。
func (s *Service) PriceHint(ctx context.Context, customer idgen.ID, goods idgen.ID) (*PriceHint, error) {
	if customer == 0 || goods == 0 {
		return nil, badCalc("需要指定客户与商品")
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
		 FROM biz_sales_item i
		 JOIN biz_sales d ON d.id = i.doc_id AND d.tenant_id = i.tenant_id
		 WHERE i.tenant_id = ? AND d.customer_id = ? AND i.goods_id = ?
		   AND d.deleted_at IS NULL AND d.status IN ?
		 ORDER BY d.doc_date DESC, d.id DESC, i.line_no ASC LIMIT 1`,
		int64(tid), int64(customer), int64(goods), docflow.EffectiveStatuses).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("sales: 查最近成交价失败: %w", err)
	}
	if row.Code == "" {
		return nil, nil
	}
	return &PriceHint{PriceMicro: row.PriceMicro, DocDate: row.DocDate.Format("2006-01-02"), Code: row.Code}, nil
}
