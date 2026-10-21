package sales

import (
	"math"
	"nextorder--git/internal/pkg/bizamount"
	"testing"
)

// 金额重算的纯函数用例。这些边界不需要数据库，但必须钉死：
// 定点数换算一旦写错，每张单据的合计都错同一个方向，而它错得「看起来很合理」。
func TestCalcLine(t *testing.T) {
	cases := []struct {
		name                           string
		qtyMilli                       int64
		unitPriceMicro                 int64
		discountCent                   int64
		taxRateMicro                   int64
		wantAmount, wantTax, wantTotal int64
	}{
		{"1件100元整", 1000, 1000000, 0, 0, 10000, 0, 10000},
		{"1.5件100元", 1500, 10000000, 0, 0, 150000, 0, 150000},
		// 恰好半分的边界：1e-5 分单位的余数是 50000（即 0.5 分）必须进位（half up）。
		{"半分进位", 1, 150000, 0, 0, 2, 0, 2},
		{"差一点半分舍去", 1, 149999, 0, 0, 1, 0, 1},
		{"刚过半分进位", 1, 150001, 0, 0, 2, 0, 2},
		{"不足半分舍去", 1, 50000, 0, 0, 1, 0, 1},
		{"49999舍为0", 1, 49999, 0, 0, 0, 0, 0},
		// 税基是「扣完行折让的净额」，不是原始金额。
		{"13%税", 1000, 1000000, 0, 130000, 10000, 1300, 11300},
		{"折后计税", 1000, 1000000, 1000, 130000, 10000, 1170, 10170},
		{"税额半分进位", 1000, 1000000, 995, 100000, 10000, 901, 9906}, // 净额 9005 * 10% = 900.5 分 -> half-up 901
		{"零税率", 1000, 1000000, 0, 0, 10000, 0, 10000},
		{"整单大额", 1000000, 99999999, 0, 130000, 999999990, 129999999, 1129999989},
	}
	for _, c := range cases {
		got, err := calcLine(c.qtyMilli, c.unitPriceMicro, c.discountCent, c.taxRateMicro)
		if err != nil {
			t.Errorf("%s: 计算失败 %v", c.name, err)
			continue
		}
		if got.AmountCent != c.wantAmount || got.TaxCent != c.wantTax || got.TotalCent != c.wantTotal {
			t.Errorf("%s: 得到 (金额,税,合计)=(%d,%d,%d)，期望 (%d,%d,%d)",
				c.name, got.AmountCent, got.TaxCent, got.TotalCent, c.wantAmount, c.wantTax, c.wantTotal)
		}
	}
}

// TestCalcLineRejectsBadInput 是入参闸：负数、零数量、税率超 100%、折让超过金额都不许过关。
func TestCalcLineRejectsBadInput(t *testing.T) {
	bad := []struct {
		name                   string
		qty, price, disc, rate int64
	}{
		{"零数量", 0, 100000, 0, 0},
		{"负数量", -1000, 100000, 0, 0},
		{"负单价", 1000, -1, 0, 0},
		{"负折让", 1000, 100000, -1, 0},
		{"负税率", 1000, 100000, 0, -1},
		{"税率超100%", 1000, 100000, 0, bizamount.MaxTaxRateMicro + 1},
		{"折让超金额", 1000, 100000, 10001, 0},
		{"乘积溢出", math.MaxInt64 / 2, math.MaxInt64 / 2, 0, 0},
	}
	for _, c := range bad {
		if _, err := calcLine(c.qty, c.price, c.disc, c.rate); err == nil {
			t.Errorf("%s 应当被拒却算通过了", c.name)
		}
	}
}

// TestRoundDivHalfUp 盯住取整方向：Go 的整数除法是向零取整，
// 直接用 / 会把 0.5 分舍掉，与财务口径（四舍五入）不一致。
func TestRoundDivHalfUp(t *testing.T) {
	cases := []struct{ n, d, want int64 }{
		{0, 100000, 0},
		{49999, 100000, 0},
		{50000, 100000, 1},
		{50001, 100000, 1},
		{150000, 100000, 2},
		{250000, 100000, 3}, // half-up 而不是银行家舍入：2.5 -> 3
		{999999, 1000000, 1},
		{500000, 1000000, 1},
		{499999, 1000000, 0},
	}
	for _, c := range cases {
		got, err := bizamount.RoundDiv(c.n, c.d)
		if err != nil {
			t.Errorf("bizamount.RoundDiv(%d,%d) 失败: %v", c.n, c.d, err)
			continue
		}
		if got != c.want {
			t.Errorf("bizamount.RoundDiv(%d,%d) = %d，期望 %d", c.n, c.d, got, c.want)
		}
	}
	if _, err := bizamount.RoundDiv(-1, 100); err == nil {
		t.Error("负数分子必须拒绝，否则取整方向不可控")
	}
	if _, err := bizamount.RoundDiv(1, 0); err == nil {
		t.Error("除数为 0 必须拒绝")
	}
}

// TestPrepareLinesTotals 合计口径：行折让行进税基，整单折让在行合计之后扣。
func TestPrepareLinesTotals(t *testing.T) {
	items := []ItemForm{
		{GoodsID: 1, QtyMilli: 1000, UnitPriceMicro: 1000000, TaxRateMicro: 130000}, // 10000 + 1300
		{GoodsID: 2, QtyMilli: 2000, UnitPriceMicro: 500000, DiscountCent: 200},     // 10000 - 200，免税
	}
	prepared, tot, err := prepareLines(items, 300)
	if err != nil {
		t.Fatalf("汇总失败: %v", err)
	}
	if len(prepared) != 2 {
		t.Fatalf("行数 = %d，期望 2", len(prepared))
	}
	// 11300 + 9800 - 300 = 20800
	if tot.amountCent != 20800 {
		t.Errorf("整单合计 = %d，期望 20800", tot.amountCent)
	}
	if tot.qtyMilli != 3000 {
		t.Errorf("总数量 = %d，期望 3000", tot.qtyMilli)
	}
	if tot.taxCent != 1300 {
		t.Errorf("总税额 = %d，期望 1300", tot.taxCent)
	}
	// 没选商品的行要在重算之前就被拦住，否则错误会变成一个莫名其妙的金额。
	if _, _, err := prepareLines([]ItemForm{{QtyMilli: 1000, UnitPriceMicro: 1000}}, 0); err == nil {
		t.Error("没选商品的行必须被拒")
	}
	if _, _, err := prepareLines(nil, 0); err == nil {
		t.Error("没有明细的单必须被拒")
	}
	if _, _, err := prepareLines(items, 999999); err == nil {
		t.Error("整单折让超过行合计必须被拒")
	}
}
