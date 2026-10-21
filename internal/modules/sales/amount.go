package sales

import (
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/bizamount"
)

// 定点数换算与金额重算。全部整数运算，不用浮点：
// 0.1+0.2 != 0.3 这种误差在单据上就是「合计对不上明细」，财务会被这一条卡死。
//
// 口径（与 migrations/business/mysql/009_sales.sql 的列名一一对应）：
//
//	amount_cent = round_half_up(qty_milli * unit_price_micro / 100000)
//	净额        = amount_cent - discount_cent            （行折让从金额里扣，税按净额计）
//	tax_cent    = round_half_up(净额 * tax_rate_micro / 1000000)
//	行合计      = 净额 + tax_cent
//	整单合计     = Σ 行合计 - 主表 discount_cent
//
// 主表 discount_cent 是整单折让，发生在行合计之后，所以不进税基。
const (
	// maxItems 是单张单据的行数上限，同时是行号的上界。
	// 它必须小于 lineNoOffset，否则 syncItems 的「行号平移到够不着的区间」这个前提就不成立。
	maxItems = 1000
	// lineNoOffset 是明细行号重排时的临时平移量（见 syncItems）。
	lineNoOffset = 1000000
)

func badCalc(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

// lineAmount 是一行的重算结果（字段名沿用 sales 包内既有叫法）。
type lineAmount struct {
	AmountCent int64
	NetCent    int64
	TaxCent    int64
	TotalCent  int64
}

// calcLine 重算一行：口径与报价单共用 bizamount.CalcLine，本包只做类型映射。
func calcLine(qtyMilli, unitPriceMicro, discountCent, taxRateMicro int64) (lineAmount, error) {
	l, err := bizamount.CalcLine(qtyMilli, unitPriceMicro, discountCent, taxRateMicro)
	if err != nil {
		return lineAmount{}, err
	}
	return lineAmount{AmountCent: l.AmountCent, NetCent: l.NetCent, TaxCent: l.TaxCent, TotalCent: l.TotalCent}, nil
}
