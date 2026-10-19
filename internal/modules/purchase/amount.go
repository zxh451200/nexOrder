package purchase

import (
	"math"

	"nextorder--git/core/response"
)

// 定点数换算与金额重算。全部整数运算，不用浮点：
// 0.1+0.2 != 0.3 这种误差在单据上就是「合计对不上明细」，财务会被这一条卡死。
//
// 口径（与 migrations/business/mysql/010_purchase.sql 的列名一一对应）：
//
//	amount_cent = round_half_up(qty_milli * unit_price_micro / 100000)
//	净额        = amount_cent - discount_cent            （行折让从金额里扣，税按净额计）
//	tax_cent    = round_half_up(净额 * tax_rate_micro / 1000000)
//	行合计      = 净额 + tax_cent
//	整单合计     = Σ 行合计 - 主表 discount_cent
//
// 主表 discount_cent 是整单折让，发生在行合计之后，所以不进税基。
const (
	// qty_milli(1e-3) * unit_price_micro(1e-4 元) = 1e-7 元 = 1e-5 分，所以除 100000 得分。
	qtyPriceToCent = 100000
	// tax_rate_micro 是 1e-6 的比率（13% = 130000），乘在「分」上要再除 1e6。
	rateToCent = 1000000
	// maxTaxRateMicro = 100%。再高就是录错，不放行。
	maxTaxRateMicro = rateToCent

	// maxItems 是单张单据的行数上限，同时是行号的上界。
	// 它必须小于 lineNoOffset，否则 syncItems 的「行号平移到够不着的区间」这个前提就不成立。
	maxItems = 1000
	// lineNoOffset 是明细行号重排时的临时平移量（见 syncItems）。
	lineNoOffset = 1000000
)

func badCalc(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

// roundDiv 是「非负整数除法 + 四舍五入（half up）」。
// 显式加半个除数再截断，避免依赖浮点或 Go 的向零取整：
// 150/1000 -> 0.15 -> (150+500)/1000 = 0；999/1000 -> (999+500)/1000 = 1；500/1000 = 1（正好一半也进）。
func roundDiv(n, d int64) (int64, error) {
	if n < 0 || d <= 0 {
		return 0, badCalc("金额计算出现负数分子或非正除数")
	}
	if n > math.MaxInt64-d/2 {
		return 0, badCalc("金额超出可计算范围，请拆单或降低单价/数量")
	}
	return (n + d/2) / d, nil
}

// mul 带溢出检查地相乘。两个 int64 相乘在 Go 里是回绕而不是报错，
// 单价录成 1e12 时静默算出一个负金额比直接拒绝危险得多。
func mul(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	if a > math.MaxInt64/b || a < math.MinInt64/b {
		return 0, badCalc("金额超出可计算范围，请拆单或降低单价/数量")
	}
	return a * b, nil
}

// lineAmount 是一行的重算结果。
type lineAmount struct {
	AmountCent int64 // 数量 * 单价（未扣行折让）
	NetCent    int64 // 扣完行折让
	TaxCent    int64
	TotalCent  int64 // NetCent + TaxCent，进整单合计
}

// calcLine 重算一行。qty 必须为正：0 数量的行没有业务含义，留着只会让合计与明细对不上。
func calcLine(qtyMilli, unitPriceMicro, discountCent, taxRateMicro int64) (lineAmount, error) {
	var out lineAmount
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
	if taxRateMicro > maxTaxRateMicro {
		return out, badCalc("税率不能超过 100%")
	}

	p, err := mul(qtyMilli, unitPriceMicro)
	if err != nil {
		return out, err
	}
	amount, err := roundDiv(p, qtyPriceToCent)
	if err != nil {
		return out, err
	}
	out.AmountCent = amount
	out.NetCent = amount - discountCent
	if out.NetCent < 0 {
		return out, badCalc("行折让不能超过行金额")
	}
	tp, err := mul(out.NetCent, taxRateMicro)
	if err != nil {
		return out, err
	}
	tax, err := roundDiv(tp, rateToCent)
	if err != nil {
		return out, err
	}
	out.TaxCent = tax
	out.TotalCent = out.NetCent + tax
	return out, nil
}
