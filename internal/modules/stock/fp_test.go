package stock

import (
	"testing"
	"time"

	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 本文件是纯函数用例，不需要 DSN，任何时候都必须跑绿。
// 它们守住的是「定点运算与规则表」这一层：真库用例证不了 half-up，真库用例也证不了方向映射。

func TestDivRoundHalfUp(t *testing.T) {
	cases := []struct {
		numer, denom, want int64
		why                string
	}{
		{5, 2, 3, "正数 0.5 向上进位"},
		{4, 2, 2, "整除"},
		{-5, 2, -3, "负数按绝对值 half-up 再补符号（远离零）"},
		{-4, 2, -2, "负数整除"},
		{1, 3, 0, "不足半除数不进位"},
		{2, 3, 1, "过半进位"},
		{-1, 3, 0, "负数不足半除数"},
		{-2, 3, -1, "负数过半进位"},
		{0, 5, 0, "零"},
		{10, 0, 0, "除零按 0，不 panic"},
		{1_000_000_000_000, 100_000, 10_000_000, "金额换算量级"},
	}
	for _, c := range cases {
		if got := divRoundHalfUp(c.numer, c.denom); got != c.want {
			t.Errorf("%s: divRoundHalfUp(%d,%d) = %d，期望 %d", c.why, c.numer, c.denom, got, c.want)
		}
	}
}

// TestAmountCentOfScale 盯住三个定点标度之间不能混：
// amount_cent = qty_milli * unit_price_micro / 1e5。
func TestAmountCentOfScale(t *testing.T) {
	cases := []struct {
		qty, price, want int64
		why              string
	}{
		{1_000, 10_000, 100, "1 个 * 1.0000 元 = 1.00 元 = 100 分"},
		{10_000, 1_000_000, 100_000, "10 个 * 100.0000 元 = 1000.00 元 = 100000 分"},
		{1, 1, 0, "0.001 个 * 0.0001 元 = 0.0000001 元，落到分是 0"},
		{500, 1, 0, "0.5 个 * 0.0001 元 -> 0 分"},
		{5_000, 100_000, 5_000, "5 个 * 10.0000 元 = 50.00 元 = 5000 分"},
		{-15_000, 1_066_667, -160_000, "出库红字：15 个 @106.6667 元 = -1600.00 元"},
		{25_000, 1_060_000, 265_000, "FIFO 出库 25 个 @106.0000 元 = 2650.00 元"},
	}
	for _, c := range cases {
		if got := amountCentOf(c.qty, c.price); got != c.want {
			t.Errorf("%s: amountCentOf(%d,%d) = %d，期望 %d", c.why, c.qty, c.price, got, c.want)
		}
	}
}

// TestTaxCentScale 税额 = 金额(分) * 税率(1e-4) / 1e4。13% 的税率写作 1300。
func TestTaxCentScale(t *testing.T) {
	got := divRoundHalfUp(11_300*1_300, microPrice)
	if got != 1_469 {
		t.Errorf("113.00 元的 13%% 税应为 1469 分（14.69 元），实际 %d", got)
	}
	if g := divRoundHalfUp(10_000*1_300, microPrice); g != 1_300 {
		t.Errorf("100.00 元 * 13%% 应为 1300 分，实际 %d", g)
	}
	// 半进位边界：1 分 * 0.00005 之类不会出现，这里验 0.5 分向上进
	if g := divRoundHalfUp(1*5_000, microPrice); g != 1 {
		t.Errorf("0.5 分应 half-up 进成 1 分，实际 %d", g)
	}
}

func TestWeightedAvg(t *testing.T) {
	cases := []struct {
		oq, oc, iq, ic, want int64
		why                  string
	}{
		{0, 0, 10_000, 1_000_000, 1_000_000, "空库存入一批，单价就是这批的成本"},
		{10_000, 1_000_000, 20_000, 1_100_000, 1_066_667, "10@100 + 20@110 -> 106.6667 元（half-up）"},
		{10_000, 1_000_000, 10_000, 1_000_000, 1_000_000, "同价入库单价不变"},
		{15_000, 1_066_667, 0, 0, 1_066_667, "入库量为 0 时单价不动"},
	}
	for _, c := range cases {
		if got := weightedAvg(c.oq, c.oc, c.iq, c.ic); got != c.want {
			t.Errorf("%s: weightedAvg(%d,%d,%d,%d) = %d，期望 %d", c.why, c.oq, c.oc, c.iq, c.ic, got, c.want)
		}
	}
}

// TestWeightedAvgMinusNeverGoesNegative 冲回一笔入库时倒推单价。
// 入参 leftQty 是**退出之后**剩下的数量，所以退出前总量 = left + out。
func TestWeightedAvgMinusNeverGoesNegative(t *testing.T) {
	// 退出前 2 个 @1.0000 元（总 200 分），退掉 1 个 @2.0000 元 -> 剩 1 个但金额已倒挂 -> 归零，不写负单价
	if got := weightedAvgMinus(1_000, 100_000, 1_000, 200_000); got != 0 {
		t.Errorf("退出金额大于现存金额时应归零，实际 %d", got)
	}
	// 剩 0 个：单价留给下一笔入库重算，这里原样返回
	if got := weightedAvgMinus(0, 100_000, 1_000, 100_000); got != 100_000 {
		t.Errorf("现存数量为 0 时保留原单价，实际 %d", got)
	}
	// 原有 11 个 @100.0000 元，退掉其中一笔 3 个 @50.0000 元 -> 剩 8 个
	// 新单价 = (11*100 - 3*50)/8 = (1100-150)/8 = 118.75 元 = 1187500 micro
	if got := weightedAvgMinus(8_000, 1_000_000, 3_000, 500_000); got != 1_187_500 {
		t.Errorf("倒推单价应为 1187500（118.7500 元），实际 %d", got)
	}
	// 整笔退出（剩 0）时不动单价，等下一笔入库重新加权
	if got := weightedAvgMinus(0, 1_000_000, 10_000, 1_000_000); got != 1_000_000 {
		t.Errorf("全部退出时应保留原单价，实际 %d", got)
	}
}

func TestSpecOfDirections(t *testing.T) {
	// 入库类：明细正数 -> 台账加
	for _, dt := range []string{docPurchaseIn, docOtherIn, docGain, docOpening} {
		sp := specOf(dt)
		if !sp.Known || sp.Sign != 1 || sp.Transfer {
			t.Errorf("%s 应为入库方向，实际 %+v", dt, sp)
		}
		if got := sp.deltaOf(1_000, false); got != 1_000 {
			t.Errorf("%s delta 应为 +1000，实际 %d", dt, got)
		}
	}
	// 出库类：明细正数 -> 台账减
	for _, dt := range []string{docSalesOut, docOtherOut, docLoss} {
		sp := specOf(dt)
		if !sp.Known || sp.Sign != -1 {
			t.Errorf("%s 应为出库方向，实际 %+v", dt, sp)
		}
		if got := sp.deltaOf(1_000, false); got != -1_000 {
			t.Errorf("%s delta 应为 -1000，实际 %d", dt, got)
		}
	}
	// 调拨：一行两次作用，两端互抵
	tr := specOf(docTransfer)
	if !tr.Transfer {
		t.Fatal("调拨必须标记为两端作用")
	}
	if src, dst := tr.deltaOf(2_000, false), tr.deltaOf(2_000, true); src+dst != 0 {
		t.Errorf("调拨两端 delta 必须互抵，实际 %d + %d", src, dst)
	}
	// 未知类型三个方向位全 false，调用方必须拒绝
	for _, bad := range []string{"", "sales_order", "purchase_order", "stocktake", "bill"} {
		if specOf(bad).Known {
			t.Errorf("%q 不属于字典 biz_stock_doc_type，必须按未知拒绝", bad)
		}
	}
}

func TestOpeningSpecRejectsNegative(t *testing.T) {
	if !specOf(docOpening).Opening {
		t.Fatal("期初必须带 Opening 标记，否则开账前校验会整个失效")
	}
}

func TestValidCostMethod(t *testing.T) {
	for _, m := range []string{costMovingAvg, costMonthAvg, costFIFO, costManual} {
		if !validCostMethod(m) {
			t.Errorf("%s 应在字典 biz_cost_method 内", m)
		}
	}
	// LIFO 明确不做（合规风险项），字典里也不该出现
	for _, m := range []string{"lifo", "LIFO", "", "avg", "moving"} {
		if validCostMethod(m) {
			t.Errorf("%q 不该被认作合法计价方法", m)
		}
	}
	if useLayers(costMovingAvg) || useLayers(costMonthAvg) {
		t.Errorf("加权类方法不该走成本层，否则台账与层会双轨")
	}
	if !useLayers(costFIFO) || !useLayers(costManual) {
		t.Errorf("FIFO 与个别计价必须走成本层")
	}
}

func TestDateValueAndScan(t *testing.T) {
	d := MakeDate(time.Date(2026, 10, 19, 13, 45, 0, 0, time.UTC))
	v, err := d.Value()
	if err != nil || v != "2026-10-19" {
		t.Fatalf("落库值应为 2026-10-19 文本，实际 %#v err=%v", v, err)
	}
	if d.String() != "2026-10-19" {
		t.Errorf("String 应为 2026-10-19，实际 %q", d.String())
	}
	b, err := d.MarshalJSON()
	if err != nil || string(b) != `"2026-10-19"` {
		t.Errorf("JSON 应为带引号的日期，实际 %s err=%v", b, err)
	}
	zero := Date{}
	if v, err := zero.Value(); err != nil || v != nil {
		t.Errorf("零值日期必须落 NULL，实际 %#v err=%v", v, err)
	}
	if b, _ := zero.MarshalJSON(); string(b) != "null" {
		t.Errorf("零值日期 JSON 应为 null，实际 %s", b)
	}

	// 三种驱动载体都要能读回来：MySQL(parseTime) 给 time.Time，无 parseTime 给 []byte，PG 给 time.Time
	var got Date
	for _, src := range []any{
		time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC),
		[]byte("2026-10-19"),
		"2026-10-19",
		"2026-10-19 08:00:00",
		nil,
	} {
		if err := got.Scan(src); err != nil {
			t.Errorf("Scan(%T %v) 失败: %v", src, src, err)
			continue
		}
		if src == nil {
			if !got.IsZero() {
				t.Errorf("nil 应读成零值，实际 %q", got.String())
			}
			continue
		}
		if got.String() != "2026-10-19" {
			t.Errorf("从 %#v 读回应为 2026-10-19，实际 %q", src, got.String())
		}
	}
	if err := got.Scan(12345); err == nil {
		t.Errorf("int 不是合法日期载体，必须报错")
	}
	var nd Date
	if err := nd.UnmarshalJSON([]byte(`"2027-01-31"`)); err != nil || nd.String() != "2027-01-31" {
		t.Errorf("从 JSON 字符串解析日期失败: %v %q", err, nd.String())
	}
	if err := nd.UnmarshalJSON([]byte("null")); err != nil || !nd.IsZero() {
		t.Errorf("JSON null 应读成零值: %v", err)
	}
}

func TestParseDate(t *testing.T) {
	for _, ok := range []string{"2026-10-19", " 2026-10-19 ", "2026-10-19T00:00:00Z", "2026-10-19 10:00:00"} {
		if _, err := ParseDate(ok); err != nil {
			t.Errorf("%q 应能解析，实际 %v", ok, err)
		}
	}
	for _, bad := range []string{"", "2026/10/19", "19-10-2026", "2026-13-01"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("%q 必须解析失败", bad)
		}
	}
}

func TestCheckSerialQty(t *testing.T) {
	if err := checkSerialQty(3_000, 3); err != nil {
		t.Errorf("3 个数量配 3 个 SN 应通过: %v", err)
	}
	if err := checkSerialQty(-2_000, 2); err != nil {
		t.Errorf("红字出库按绝对值匹配，应通过: %v", err)
	}
	if err := checkSerialQty(3_000, 2); err == nil {
		t.Errorf("数量与 SN 个数不符必须拒绝")
	}
	if err := checkSerialQty(1_500, 1); err == nil {
		t.Errorf("半个单位不能用序列号管理")
	}
	if err := checkSerialQty(1_000, 0); err != nil {
		t.Errorf("没提交 SN 等于不管序列号，应通过: %v", err)
	}
}

func TestExpiryStatus(t *testing.T) {
	now := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	day := func(n int) *Date { d := MakeDate(now.AddDate(0, 0, n)); return &d }

	if lv, dl, ex := ExpiryStatus(nil, now, 30); lv != expiryNone || dl != 0 || ex {
		t.Errorf("没有到期日应为不预警，实际 %v/%d/%v", lv, dl, ex)
	}
	if lv, dl, _ := ExpiryStatus(day(100), now, 30); lv != expiryNormal || dl != 100 {
		t.Errorf("100 天后到期应为正常，实际 %v/%d", lv, dl)
	}
	if lv, dl, _ := ExpiryStatus(day(15), now, 30); lv != expiryWarning || dl != 15 {
		t.Errorf("15 天后到期应为临期，实际 %v/%d", lv, dl)
	}
	if lv, _, _ := ExpiryStatus(day(5), now, 30); lv != expiryCritical {
		t.Errorf("5 天后到期应为紧急，实际 %v", lv)
	}
	if lv, dl, ex := ExpiryStatus(day(0), now, 30); lv != expiryExpired || !ex || dl != 0 {
		t.Errorf("到期日当天按过期处理，实际 %v/%d/%v", lv, dl, ex)
	}
	if lv, dl, ex := ExpiryStatus(day(-3), now, 30); lv != expiryExpired || !ex || dl != -3 {
		t.Errorf("已过期 3 天，实际 %v/%d/%v", lv, dl, ex)
	}
	// warningDays <= 0 时回落到 30，不给「全部临期」的假告警
	if lv, _, _ := ExpiryStatus(day(20), now, 0); lv != expiryWarning {
		t.Errorf("warningDays 为 0 应按 30 天档，实际 %v", lv)
	}
}

func TestNormalizeIdemScope(t *testing.T) {
	if v, err := normalizeIdemScope(""); err != nil || v != "" {
		t.Errorf("空幂等键应原样返回空串: %q %v", v, err)
	}
	if v, err := normalizeIdemScope("  abc-123_X.9  "); err != nil || v != "abc-123_X.9" {
		t.Errorf("合法键应被 trim 后保留: %q %v", v, err)
	}
	if _, err := normalizeIdemScope("有中文的键"); err == nil {
		t.Errorf("非 ASCII 键必须拒绝（会撑爆 VARCHAR(64) 并影响索引比较）")
	}
	if _, err := normalizeIdemScope("a b"); err == nil {
		t.Errorf("含空格必须拒绝")
	}
	long := make([]byte, idemScopeMax+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := normalizeIdemScope(string(long)); err == nil {
		t.Errorf("超长键必须拒绝")
	}
	// 键必须能装进 VARCHAR(64)：前缀 + : + tag + 雪花 id（最长 19 位）
	line := idgen.ID(7_200_000_000_000_000_000) // 19 位雪花量级
	k := lineIdemKey(string(long[:idemScopeMax]), line, "r1")
	if k == nil {
		t.Fatal("lineIdemKey 在合法长度下不应返回 nil")
	}
	if len(*k) > 64 {
		t.Errorf("幂等键长度 %d 超过列宽 64：%s", len(*k), *k)
	}
	if lineIdemKey("", line, "") != nil {
		t.Errorf("空前缀必须返回 nil（写 NULL，允许多行并存）")
	}
}

func TestCostFromNumerAndPeriodKey(t *testing.T) {
	if got := costFromNumer(nil, 0); got != 0 {
		t.Errorf("数量 <= 0 时单价应为 0，实际 %d", got)
	}
	d := MakeDate(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if got := periodKeyOf(d.Time()); got != "2026-12" {
		t.Errorf("期间键应为 2026-12，实际 %q", got)
	}
	if got := periodStart(d.Time()).Format("2006-01-02"); got != "2026-12-01" {
		t.Errorf("期初应为当月 1 号，实际 %q", got)
	}
	if got := periodStart(time.Date(2026, 2, 28, 23, 0, 0, 0, time.UTC)).Format("2006-01-02"); got != "2026-02-01" {
		t.Errorf("跨时区边界仍应归 2 月，实际 %q", got)
	}
}

func TestActionNamesComeFromDocflowMatrix(t *testing.T) {
	// 按钮可用性只有 docflow 一处定义，这里盯住本模块没有另写一套状态机
	if got := actionNames(docflow.StatusSubmitted); len(got) != 2 {
		t.Errorf("submitted 应有 approve/reject 两个动作，实际 %v", got)
	}
	if got := actionNames(docflow.StatusReversed); len(got) != 0 {
		t.Errorf("已红冲的单据不该还有可用动作，实际 %v", got)
	}
	if got := actionNames(docflow.StatusApproved); len(got) != 3 {
		t.Errorf("approved 应有 unapprove/finish/reverse，实际 %v", got)
	}
	// 权限码由 docflow.PermFor 拼，模块名只有一个来源
	if got := ActionPerm(docflow.ActionApprove); got != "stock:approve" {
		t.Errorf("审核权限码应为 stock:approve，实际 %q", got)
	}
	if got := ActionPerm(docflow.ActionReverse); got != "stock:reverse" {
		t.Errorf("红冲权限码应为 stock:reverse，实际 %q", got)
	}
}

func TestTrimSN(t *testing.T) {
	got := trimSN([]string{" a ", "", "a", "b", "  "})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("去空格去重失败，实际 %q", got)
	}
}
