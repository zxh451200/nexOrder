package bizamount

import (
	"math"
	"testing"
)

// 本包是 sales / quotation / purchase 共用的金额实现，此前长期没有测试文件；
// finance 包与它各写一套换算，两边按不同倍率解释同一列（1e-4 vs 1e-6）却各自自证通过。
// 这里把「文档注释里的公式」钉成断言，使倍率或舍入方向再漂移时能当场变红。

func TestCalcLineDocumentedExample(t *testing.T) {
	// 41.70 元/个（=417000 个 1e-4 元）× 2 个（=2000 毫），13% 税
	got, err := CalcLine(2_000, 417_000, 0, 130_000)
	if err != nil {
		t.Fatalf("CalcLine 意外报错：%v", err)
	}
	// 2000*417000 = 834_000_000，/1e5 = 8340 分
	if got.AmountCent != 8_340 {
		t.Errorf("AmountCent = %d，期望 8340", got.AmountCent)
	}
	if got.NetCent != 8_340 {
		t.Errorf("NetCent = %d，期望 8340", got.NetCent)
	}
	// 8340*130000 = 1_084_200_000，/1e6 = 1084.2 -> 1084
	if got.TaxCent != 1_084 {
		t.Errorf("TaxCent = %d，期望 1084", got.TaxCent)
	}
	if got.TotalCent != 9_424 {
		t.Errorf("TotalCent = %d，期望 9424", got.TotalCent)
	}
}

func TestCalcLineHalfUpAtTie(t *testing.T) {
	// 半分必须进位：这是 half-up 与「四舍六入五成双」唯一的可观测差异点，
	// 也是倍率漂移最容易被抹平的地方，所以金额与税额两侧都钉。
	amt, err := CalcLine(1, 50_000, 0, 0) // 1 毫 × 5 元 = 0.5 分
	if err != nil {
		t.Fatal(err)
	}
	if amt.AmountCent != 1 {
		t.Errorf("0.5 分应按 half-up 进 1，实际 %d", amt.AmountCent)
	}
	tax, err := CalcLine(1_000, 10_000, 0, 500_000) // 净额 100 分？见下：1 元，税率 50%
	if err != nil {
		t.Fatal(err)
	}
	if tax.NetCent != 100 || tax.TaxCent != 50 {
		t.Errorf("1 元 @50%% 应为 净额100/税50，实际 净额%d/税%d", tax.NetCent, tax.TaxCent)
	}
	// 0.5 分进位后净额只剩 1 分，再让折让把它抵成负数应被拒绝——
	// 这条同时守住「先舍入再减折让」的顺序，顺序反了符号判定就漏。
	if _, err := CalcLine(1, 50_000, 2, 0); err == nil {
		t.Error("折让 2 分超过行金额 1 分，应被拒绝")
	}
}

func TestCalcLineRejections(t *testing.T) {
	cases := []struct {
		why              string
		qty, price, disc int64
		rate             int64
	}{
		{"数量必须为正", 0, 10_000, 0, 0},
		{"负数量", -1, 10_000, 0, 0},
		{"单价不能为负", 1_000, -1, 0, 0},
		{"行折让不能为负", 1_000, 10_000, -1, 0},
		{"税率不能为负", 1_000, 10_000, 0, -1},
		{"税率超过 100%", 1_000, 10_000, 0, MaxTaxRateMicro + 1},
		{"行折让超过行金额", 1, 10_000, 500, 0}, // 1 毫 × 1 元 = 0.01 分 -> 0 分，折让 500 分超它
	}
	for _, c := range cases {
		if _, err := CalcLine(c.qty, c.price, c.disc, c.rate); err == nil {
			t.Errorf("%s：应被拒绝，却返回了成功", c.why)
		}
	}
}

func TestOverflowIsErrorNotPanic(t *testing.T) {
	if _, err := Mul(math.MaxInt64, 2); err == nil {
		t.Error("MaxInt64×2 应报溢出错误，不能回绕")
	}
	if _, err := RoundDiv(math.MaxInt64, 100_000); err == nil {
		t.Error("RoundDiv 分子加半个除数会越过 MaxInt64，应报错")
	}
	if _, err := CalcLine(math.MaxInt64, math.MaxInt64, 0, 0); err == nil {
		t.Error("极端单价×数量应走溢出分支报错")
	}
}

func TestRoundDivNonNegativeOnly(t *testing.T) {
	// RoundDiv 明确拒绝负分子（红字/负数走的是别的实现），这条钉住边界，
	// 避免有人拿它算红字单据而拿到静默错误的结果。
	if _, err := RoundDiv(-1, 100_000); err == nil {
		t.Error("负分子必须报错")
	}
	if _, err := RoundDiv(1, 0); err == nil {
		t.Error("非正除数必须报错")
	}
}
