package docprint

import (
	"strings"
	"testing"
)

// 大写金额是财务单据上最容易出错的一段：错一个字就是钱错。
// 这里全是纯函数断言，不需要数据库也不需要字体，所以每条都必须真跑。
func TestMoneyToCNUpper(t *testing.T) {
	cases := []struct {
		name string
		cent int64
		want string
	}{
		{"零", 0, "零元整"},
		{"一元", 100, "壹元整"},
		{"角", 10, "零元壹角"},
		{"分", 1, "零元零壹分"},
		{"角分", 1234, "壹拾贰元叁角肆分"},
		{"有角无分", 1230, "壹拾贰元叁角"},
		{"有元有分无角补零", 100005, "壹仟元零伍分"},
		{"进位", 999999, "玖仟玖佰玖拾玖元玖角玖分"},
		{"万", 100000000, "壹佰万元整"},
		{"连续零", 100000001, "壹佰万元零壹分"},
		{"亿级", 12345678901, "壹亿贰仟叁佰肆拾伍万陆仟柒佰捌拾玖元零壹分"},
		{"亿零一", 10000000100, "壹亿零壹元整"},
		{"万亿", 100000000000000, "壹万亿元整"},
		{"负数", -12345, "负壹佰贰拾叁元肆角伍分"},
		{"任务里给的样例", 12345600, "壹拾贰万叁仟肆佰伍拾陆元整"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := MoneyToCNUpper(c.cent); got != c.want {
				t.Errorf("MoneyToCNUpper(%d) = %q, want %q", c.cent, got, c.want)
			}
		})
	}
}

func TestMoneyToCNUpperRejectsOverflow(t *testing.T) {
	if got := MoneyToCNUpper(-9223372036854775808); got != "" {
		t.Errorf("最小的 int64 取反会溢出，应返回空串而不是编造金额，实得 %q", got)
	}
	// int64 分能表示的最大金额仍在可读区间内（亿亿 = 1e16 元），不该出现空串
	if got := MoneyToCNUpper(9223372036854775807); got == "" {
		t.Error("最大金额被判定为不可读，说明节权表短了")
	}
}

func TestFormatMoney(t *testing.T) {
	cases := []struct {
		cent int64
		want string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{100, "1.00"},
		{123456789, "1,234,567.89"},
		{-1234, "-12.34"},
	}
	for _, c := range cases {
		if got := FormatMoney(c.cent); got != c.want {
			t.Errorf("FormatMoney(%d) = %q, want %q", c.cent, got, c.want)
		}
	}
	// 分位必须是整数运算：0.1+0.2 那类误差不能出现在纸上
	if FormatMoney(10+20) != "0.30" {
		t.Errorf("1 分 + 2 分应得 0.30，实得 %s", FormatMoney(30))
	}
}

func TestFormatQtyAndPrice(t *testing.T) {
	if got := FormatQty(1234567); got != "1,234.567" {
		t.Errorf("FormatQty = %q, want 1,234.567", got)
	}
	if got := FormatQty(1000); got != "1" {
		t.Errorf("整数数量不该带小数点，实得 %q", got)
	}
	if got := FormatQty(-2500); got != "-2.5" {
		t.Errorf("FormatQty(-2500) = %q, want -2.5", got)
	}
	// 单价是 1e-4 元口径（unit_price_micro），要能看见四位小数
	if got := FormatPrice(12345678); got != "1,234.5678" {
		t.Errorf("FormatPrice = %q, want 1,234.5678", got)
	}
	if got := FormatPrice(10000); got != "1" {
		t.Errorf("FormatPrice(10000) = %q, want 1", got)
	}
}

func TestFormatRate(t *testing.T) {
	// tax_rate_micro 是 1e-6 比率：13% = 130000（见 internal/modules/sales/amount.go）
	if got := FormatRate(130000); got != "13%" {
		t.Errorf("FormatRate(130000) = %q, want 13%%", got)
	}
	if got := FormatRate(123400); got != "12.34%" {
		t.Errorf("FormatRate(123400) = %q, want 12.34%%", got)
	}
	if got := FormatRate(0); got != "0%" {
		t.Errorf("FormatRate(0) = %q, want 0%%", got)
	}
}

func TestTruncateRunesKeepsChinese(t *testing.T) {
	if got := TruncateRunes("单据编号", 2); got != "单据" {
		t.Errorf("TruncateRunes 应按字符截断，实得 %q", got)
	}
	if got := TruncateRunes("AB", 5); got != "AB" {
		t.Errorf("不足上限时不该改动，实得 %q", got)
	}
}

func TestFitTextTruncatesWideContent(t *testing.T) {
	got := fitText("这是一段很长的商品名称用来验证列宽不足时会被截断", 20, 10.5)
	if !strings.HasSuffix(got, "...") {
		t.Errorf("列宽不足应截断加省略号，实得 %q", got)
	}
	if fitText("短", 20, 10.5) != "短" {
		t.Errorf("放得下时不该改动文本")
	}
}

func TestPageSizeAndOrientation(t *testing.T) {
	if w, h := PageSize("A4", "portrait"); w != 210 || h != 297 {
		t.Errorf("A4 竖版应为 210x297mm，实得 %vx%v", w, h)
	}
	if w, h := PageSize("A4", "landscape"); w != 297 || h != 210 {
		t.Errorf("A4 横版应交换宽高，实得 %vx%v", w, h)
	}
	if w, h := PageSize("未知", ""); w != 210 || h != 297 {
		t.Errorf("未知纸张应回落 A4，实得 %vx%v", w, h)
	}
}
