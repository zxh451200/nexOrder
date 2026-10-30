package finance

import (
	"testing"
	"time"
)

// 金额与账龄分档是纯函数，不连库也必须能证——真库测试里它们被夹在业务流中间，
// 一旦算错很难看出是舍入错了还是核销错了，所以这里单独钉一遍。

func TestMulDivRoundHalfUp(t *testing.T) {
	cases := []struct {
		a, b, denom int64
		want        int64
	}{
		{1, 1, 2, 1},   // 0.5 -> 远离零进 1
		{-1, 1, 2, -1}, // -0.5 -> -1（不是 0，也不是 banker 舍入的 0）
		{3, 1, 2, 2},   // 1.5 -> 2
		{5, 1, 10, 1},  // 0.5 -> 1
		{4999999, 1, 10000000, 0},
		{5000000, 1, 10000000, 1},
		{10_000, 1_000, priceToCentDenom, 100}, // 1 元/个(1e-4) × 1 个(1e-3) = 100 分
		{0, 12345, 7, 0},
		// 大数：int64 直接相乘会溢出，big.Int 路径必须给正确答案
		{9_223_372_036_854, 1_000_000, microScale, 9_223_372_036_854},
	}
	for _, c := range cases {
		if got := mulDivRoundHalfUp(c.a, c.b, c.denom); got != c.want {
			t.Errorf("mulDivRoundHalfUp(%d,%d,%d) = %d，期望 %d", c.a, c.b, c.denom, got, c.want)
		}
	}
}

func TestAmountFromLineAndTax(t *testing.T) {
	// 单价 41.70 元 = 417_000（1e-4 元/个），数量 2 = 2000 毫 -> 83.40 元 = 8340 分
	if got := amountFromLine(417_000, 2_000); got != 8_340 {
		t.Errorf("单价×数量应为 8340 分，实际 %d", got)
	}
	// 最小量级：单价 1（=1e-4 元）× 1 毫 = 1e-7 元 = 0.00001 分 -> 舍到 0
	if got := amountFromLine(1, 1); got != 0 {
		t.Errorf("1e-4 元单价 × 1 毫应舍到 0 分，实际 %d", got)
	}
	// 13% 税：100 元 -> 13 元 = 1300 分
	if got := taxCent(10_000, 130_000); got != 1_300 {
		t.Errorf("税额应为 1300 分，实际 %d", got)
	}
	// 半分的税额要进位
	if got := taxCent(1, 500_000); got != 1 {
		t.Errorf("0.5 分应按 half-up 进 1 分，实际 %d", got)
	}
	if got := addCents(10_000, -200, 1_300); got != 11_100 {
		t.Errorf("10000-200+1300 应为 11100，实际 %d", got)
	}
}

func TestAgingBucketBoundaries(t *testing.T) {
	asOf := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		due  time.Time
		want string
		why  string
	}{
		{time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC), bucketNotDue, "还没到期"},
		{asOf, bucketNotDue, "到期日就是截止日，不算逾期"},
		{time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC), bucket1To30, "逾期 1 天"},
		{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), bucket1To30, "逾期 30 天"},
		{time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), bucket31To60, "逾期 31 天"},
		{time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), bucket31To60, "逾期 60 天"},
		{time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC), bucket61To90, "逾期 61 天"},
		{time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC), bucket61To90, "逾期 90 天"},
		{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), bucketOver90, "逾期 91 天"},
	}
	for _, c := range cases {
		d := c.due
		if got := agingBucket(&d, asOf); got != c.want {
			t.Errorf("%s（%s）应落 %s，实际 %s", d.Format("2006-01-02"), c.why, c.want, got)
		}
	}
	if got := agingBucket(nil, asOf); got != bucketNotDue {
		t.Errorf("无到期日应按未到期，实际 %s", got)
	}
}
