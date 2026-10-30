package finance

import (
	"testing"

	"nextorder--git/internal/pkg/bizamount"
)

// 本包与 internal/pkg/bizamount 对同一批 *_cent / *_milli / 单价 / 税率列各自有一套换算实现。
// 历史上两包的单价倍率不一致（本包 1e-6、bizamount 1e-4，除数差 100 倍），
// 账单行不传 amount_cent 时由本包回算，会静默缩水 100 倍。
// 下面的用例是「两包不许再各算一套」的探针：任一侧改倍率或舍入都会红。

func TestScaleConstantsAgreeWithBizamount(t *testing.T) {
	if priceToCentDenom != int64(bizamount.QtyPriceToCent) {
		t.Errorf("单价除数与本包 %d 不一致，bizamount 用 %d —— 同一列会被算成两个金额", priceToCentDenom, bizamount.QtyPriceToCent)
	}
	if microScale != int64(bizamount.RateToCent) {
		t.Errorf("税率倍率不一致：本包 %d，bizamount %d", microScale, bizamount.RateToCent)
	}
}

func TestUnitPriceAmountAgreesWithBizamount(t *testing.T) {
	cases := []struct {
		why            string
		qtyMilli       int64
		unitPriceMicro int64
	}{
		{"常规：41.70 元/个 × 2 个", 2_000, 417_000},
		{"半分整点：单价 5 元 × 1 毫 = 0.5 分，half-up 必须进 1", 1, 50_000},
		{"最小量级：1e-4 元 × 1 毫 -> 0 分", 1, 1},
		{"零头：1 元 × 3 毫 = 0.3 分 -> 0", 3, 10_000},
		{"零头进位：1 元 × 8 毫 = 0.8 分 -> 1", 8, 10_000},
		{"大额：1234.5678 元 × 1000 个", 1_000_000, 12_345_678},
	}
	for _, c := range cases {
		want, err := bizamount.CalcLine(c.qtyMilli, c.unitPriceMicro, 0, 0)
		if err != nil {
			t.Fatalf("%s：bizamount.CalcLine 报错 %v", c.why, err)
		}
		got := amountFromLine(c.unitPriceMicro, c.qtyMilli)
		if got != want.AmountCent {
			t.Errorf("%s：本包 amountFromLine=%d，bizamount AmountCent=%d", c.why, got, want.AmountCent)
		}
	}
}

func TestTaxCentAgreesWithBizamount(t *testing.T) {
	// CalcLine 的税额按「净额」算，本包 taxCent 收的是不含税金额，所以拿 NetCent 回灌比对。
	cases := []struct {
		why          string
		qtyMilli     int64
		unitPrice    int64
		discountCent int64
		taxRateMicro int64
	}{
		{"13% 整税额", 2_000, 417_000, 0, 130_000},
		{"半分税额进位", 1_000, 10_000, 0, 500_000},
		{"带行折让", 5_000, 33_333, 120, 90_000},
		{"零税率", 1_000, 10_000, 0, 0},
	}
	for _, c := range cases {
		want, err := bizamount.CalcLine(c.qtyMilli, c.unitPrice, c.discountCent, c.taxRateMicro)
		if err != nil {
			t.Fatalf("%s：bizamount.CalcLine 报错 %v", c.why, err)
		}
		got := taxCent(want.NetCent, c.taxRateMicro)
		if got != want.TaxCent {
			t.Errorf("%s：本包 taxCent(%d,%d)=%d，bizamount TaxCent=%d", c.why, want.NetCent, c.taxRateMicro, got, want.TaxCent)
		}
	}
}
