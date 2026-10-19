package finance

import "math/big"

// 金额单位约定（与迁移注释一致）：
//
//	*_cent         分        = 1e-2 元，BIGINT
//	*_milli        千分之一   = 1e-3 个，BIGINT（数量、双单位数量）
//	*_micro        百万分之一 = 1e-6，BIGINT（单价、税率：13% 存 130000）
//
// 全链路整数运算：任何一步都不出现 float，中间量用 math/big 兜住乘法溢出，
// 结果统一按「远离零的 half-up」舍入到分（财务口径：0.005 进 0.01，-0.005 退 -0.01）。
// 之所以不用 float64：一份单据要过 单价×数量 → 折扣 → 税率 → 核销额 四次换算，
// 每次 float 误差都在往账单上叠，最后就是 Σ明细 != 主表金额、核销差一分。

const (
	milliScale = int64(1_000)     // qty_milli -> 个
	microScale = int64(1_000_000) // *_micro   -> 倍率
	centScale  = int64(100)       // 元 -> 分
	// unit_price_micro(1e-6 元/个) × qty_milli(1e-3 个) = 1e-9 元 = 1e-7 分
	priceToCentDenom = microScale * milliScale / centScale // 1e7
)

// mulDivRoundHalfUp 计算 a*b/denom，四舍五入（远离零）取整，全程整数。
// denom 必须为正。
func mulDivRoundHalfUp(a, b, denom int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	d := big.NewInt(denom)
	neg := num.Sign() < 0
	if neg {
		num.Neg(num)
	}
	quot, rem := num.QuoRem(num, d, new(big.Int))
	if rem.Lsh(rem, 1).Cmp(d) >= 0 { // 2*rem >= denom 才进位，避免 rem*2 溢出与「四舍六入五成双」
		quot.Add(quot, big.NewInt(1))
	}
	if neg {
		quot.Neg(quot)
	}
	return quot.Int64()
}

// amountFromLine 由单价（微）与数量（毫）算出金额（分）。
func amountFromLine(unitPriceMicro, qtyMilli int64) int64 {
	return mulDivRoundHalfUp(unitPriceMicro, qtyMilli, priceToCentDenom)
}

// taxCent 由不含税金额（分）与税率（微，13% = 130000）算税额（分）。
func taxCent(amountCent, taxRateMicro int64) int64 {
	return mulDivRoundHalfUp(amountCent, taxRateMicro, microScale)
}

// addCents 求和，语义上就是「分相加」，收在这里是为了让调用点不出现裸的 +=。
func addCents(vals ...int64) int64 {
	var sum int64
	for _, v := range vals {
		sum += v
	}
	return sum
}
