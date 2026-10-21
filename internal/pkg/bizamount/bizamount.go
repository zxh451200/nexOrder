// Package bizamount 是单据明细金额的唯一计算实现（销售订单、报价单共用）。
//
// 定点整数的口径与 migrations/business 的列名一一对应：
//
//	amount_cent = round_half_up(qty_milli * unit_price_micro / 100000)
//	净额        = amount_cent - discount_cent
//	tax_cent    = round_half_up(净额 * tax_rate_micro / 1000000)
//	行合计      = 净额 + tax_cent
//
// 这套公式原本只写在 sales 包里；报价单需要同一口径，复制一份迟早会算出两个结果，
// 所以把「一行怎么算」收到这里，sales 只保留自己的行类型与错误映射。
package bizamount

import (
	"math"

	"nextorder--git/core/response"
)

const (
	// qty_milli(1e-3) * unit_price_micro(1e-4 元) = 1e-7 元 = 1e-5 分。
	QtyPriceToCent = 100000
	// tax_rate_micro 是 1e-6 的比率（13% = 130000）。
	RateToCent = 1000000
	// MaxTaxRateMicro = 100%，再高就是录错。
	MaxTaxRateMicro = RateToCent
)

func badCalc(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

// RoundDiv 非负整数除法 + 四舍五入（half up）。
func RoundDiv(n, d int64) (int64, error) {
	if n < 0 || d <= 0 {
		return 0, badCalc("金额计算出现负数分子或非正除数")
	}
	if n > math.MaxInt64-d/2 {
		return 0, badCalc("金额超出可计算范围，请拆单或降低单价/数量")
	}
	return (n + d/2) / d, nil
}

// Mul 带溢出检查地相乘。
func Mul(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	if a > math.MaxInt64/b || a < math.MinInt64/b {
		return 0, badCalc("金额超出可计算范围，请拆单或降低单价/数量")
	}
	return a * b, nil
}

// Line 是一行的重算结果。
type Line struct {
	AmountCent int64 // 数量 * 单价（未扣行折让）
	NetCent    int64 // 扣完行折让
	TaxCent    int64
	TotalCent  int64
}

// CalcLine 重算一行。qty 必须为正，数量为 0 的行没有业务含义。
func CalcLine(qtyMilli, unitPriceMicro, discountCent, taxRateMicro int64) (Line, error) {
	var out Line
	if qtyMilli <= 0 {
		return out, badCalc("明细数量必须大于 0")
	}
	if unitPriceMicro < 0 {
		return out, badCalc("单价不能为负")
	}
	if discountCent < 0 {
		return out, badCalc("行折让不能为负")
	}
	if taxRateMicro < 0 {
		return out, badCalc("税率不能为负")
	}
	if taxRateMicro > MaxTaxRateMicro {
		return out, badCalc("税率不能超过 100%")
	}
	p, err := Mul(qtyMilli, unitPriceMicro)
	if err != nil {
		return out, err
	}
	amount, err := RoundDiv(p, QtyPriceToCent)
	if err != nil {
		return out, err
	}
	out.AmountCent = amount
	out.NetCent = amount - discountCent
	if out.NetCent < 0 {
		return out, badCalc("行折让不能超过行金额")
	}
	tp, err := Mul(out.NetCent, taxRateMicro)
	if err != nil {
		return out, err
	}
	tax, err := RoundDiv(tp, RateToCent)
	if err != nil {
		return out, err
	}
	out.TaxCent = tax
	out.TotalCent = out.NetCent + tax
	return out, nil
}
