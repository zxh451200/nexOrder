package docprint

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 金额与数量的存储口径（见 migrations/business 里的注释）：
// 金额 = 分（BIGINT），数量 = 1e-3，单价/税率 = 1e-6 / 1e-4。
// 打印时一律从定点整数换算，不经 float，避免「0.1 + 0.2」式的尾差上纸。
const (
	centPerYuan  = 100
	milliPerUnit = 1000
)

// Kind 是字段的数据类型，决定定点整数的倍率与默认渲染方式。
type Kind string

const (
	KindText  Kind = "text"
	KindDate  Kind = "date"
	KindTime  Kind = "datetime"
	KindMoney Kind = "money" // 分（1e-2 元）
	KindQty   Kind = "qty"   // 1e-3
	KindPrice Kind = "price" // 1e-4 元（unit_price_micro / unit_cost_micro 的口径）
	KindInt   Kind = "int"
	KindRate  Kind = "rate" // 1e-6 比率，13% = 130000（tax_rate_micro 的口径）
	KindBool  Kind = "bool"
)

// Value 是一个已取值的打印字段。
type Value struct {
	Kind  Kind
	Str   string
	Time  time.Time
	Int   int64
	Empty bool // 取不到值（NULL / 空）：渲染成空白，不能渲染成 0
}

func textValue(s string) Value    { return Value{Kind: KindText, Str: s} }
func moneyValue(c int64) Value    { return Value{Kind: KindMoney, Int: c} }
func qtyValue(m int64) Value      { return Value{Kind: KindQty, Int: m} }
func intValue(i int64) Value      { return Value{Kind: KindInt, Int: i} }
func dateValue(t time.Time) Value { return Value{Kind: KindDate, Time: t} }

func emptyValue() Value { return Value{Kind: KindText, Empty: true} }

// Text 按字段的 Kind 渲染成人读字符串。align/bold 是元素级样式，不在这里管。
func (v Value) Text() string {
	if v.Empty {
		return ""
	}
	switch v.Kind {
	case KindMoney:
		return FormatMoney(v.Int)
	case KindPrice:
		return FormatPrice(v.Int)
	case KindQty:
		return FormatQty(v.Int)
	case KindInt:
		return FormatInt(v.Int)
	case KindRate:
		return FormatRate(v.Int)
	case KindDate:
		if v.Time.IsZero() {
			return ""
		}
		return v.Time.Format("2006-01-02")
	case KindTime:
		if v.Time.IsZero() {
			return ""
		}
		return v.Time.Format("2006-01-02 15:04")
	default:
		return v.Str
	}
}

// FormatMoney 把「分」渲染成千分位金额（两位小数），负数带负号。
func FormatMoney(cent int64) string {
	neg := cent < 0
	if neg {
		cent = -cent
	}
	s := FormatInt(cent/centPerYuan) + "." + fmt.Sprintf("%02d", cent%centPerYuan)
	if neg {
		return "-" + s
	}
	return s
}

// FormatPrice 把 1e-4 元的单价渲染成最多四位小数（千分位，末尾零去掉）。
// 单价不是金额：财务上单价要看到 4 位才摊得平，所以不能像金额那样固定两位。
func FormatPrice(micro int64) string {
	neg := micro < 0
	if neg {
		micro = -micro
	}
	s := FormatInt(micro/10000) + "." + fmt.Sprintf("%04d", micro%10000)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if neg {
		return "-" + s
	}
	return s
}

// FormatQty 把 1e-3 定点数量渲染成最多三位小数（末尾零去掉）。
func FormatQty(milli int64) string {
	neg := milli < 0
	if neg {
		milli = -milli
	}
	s := FormatInt(milli/milliPerUnit) + "." + fmt.Sprintf("%03d", milli%milliPerUnit)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if neg {
		return "-" + s
	}
	return s
}

// FormatInt 加千分位分隔。
func FormatInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// FormatRate 把 1e-4 定点渲染成百分比，如 13000 -> 13%、12340 -> 12.34%。
func FormatRate(rateMicro int64) string {
	// 1e-4 的基点：13000 = 13.0000%
	whole := rateMicro / 10000
	frac := rateMicro % 10000
	s := strconv.FormatInt(whole, 10)
	if frac != 0 {
		t := strings.TrimRight(fmt.Sprintf("%04d", abs64(frac)), "0")
		if t != "" {
			s += "." + t
		}
	}
	return s + "%"
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// ---- 人民币大写 ----

const cnSecCount = 5 // 与 cnSecs 等长；数组长度要常量，不能用 len()

var (
	cnDigits = []string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}
	cnUnits  = []string{"", "拾", "佰", "仟"}        // 节内位权
	cnSecs   = []string{"", "万", "亿", "万亿", "亿亿"} // 节权（1e4 / 1e8 / 1e12 / 1e16）
	cnPow10  = []int64{1000, 100, 10, 1}
)

// MoneyToCNUpper 把「分」渲染成人民币大写，如 12345678901 -> 壹亿贰仟叁佰肆拾伍万陆仟柒佰捌拾玖元零壹分。
//
// 规则按财务习惯：
//   - 整元加「整」；有角无分只写角；无角有分且前面有元时补「零」再写分；
//   - 连续的零只读一个「零」；节为 0 时不读节权，但要为后面的非零节留一个「零」；
//   - 零元写成「零元整」；负数前置「负」，绝对值照常读。
//
// 纯函数、不碰数据库也不碰字体，所以能单独测全（含 0、进位、连续零、亿级、角分）。
func MoneyToCNUpper(cent int64) string {
	if cent == math.MinInt64 {
		// 取相反数会溢出，宁可拒绝也不要给出一张印错金额的单据
		return ""
	}
	sign := ""
	if cent < 0 {
		sign = "负"
		cent = -cent
	}
	yuan, jiao, fen := cent/centPerYuan, (cent%centPerYuan)/10, cent%10

	var b strings.Builder
	b.WriteString(sign)
	if yuan == 0 {
		b.WriteString(cnDigits[0])
	} else {
		b.WriteString(yuanToCN(yuan))
	}
	b.WriteString("元")

	switch {
	case jiao == 0 && fen == 0:
		b.WriteString("整")
	case jiao > 0:
		b.WriteString(cnDigits[jiao] + "角")
		if fen > 0 {
			b.WriteString(cnDigits[fen] + "分")
		}
	default: // jiao == 0 && fen > 0
		b.WriteString("零" + cnDigits[fen] + "分")
	}
	return b.String()
}

// yuanToCN 读整数元（不为 0）。
func yuanToCN(yuan int64) string {
	var groups [cnSecCount]int64
	i := 0
	for yuan > 0 && i < len(groups) {
		groups[i] = yuan % 10000
		yuan /= 10000
		i++
	}
	if yuan > 0 {
		// 超出可读音区间（亿亿 = 1e16 元）：宁可留空让上层报错，也不印一个错金额
		return ""
	}
	var b strings.Builder
	needZero := false
	for g := i - 1; g >= 0; g-- {
		if groups[g] == 0 {
			if b.Len() > 0 {
				needZero = true
			}
			continue
		}
		// 补「零」的两种情形：中间整节为 0；或本节不足四位（千位是 0，如 100 万 01 元）。
		if needZero || (b.Len() > 0 && groups[g] < 1000) {
			b.WriteString(cnDigits[0])
		}
		needZero = false
		b.WriteString(groupToCN(groups[g]))
		b.WriteString(cnSecs[g])
	}
	return b.String()
}

// groupToCN 把 1..9999 读成中文，内部的连续零合成一个「零」，末尾零不读。
func groupToCN(n int64) string {
	var b strings.Builder
	zero := false
	for pos, p := range cnPow10 {
		// cnPow10 从高位到低位，cnUnits 从低位到高位，所以位权要反过来取
		d := n / p % 10
		if d == 0 {
			if b.Len() > 0 {
				zero = true
			}
			continue
		}
		if zero {
			b.WriteString(cnDigits[0])
			zero = false
		}
		b.WriteString(cnDigits[d])
		b.WriteString(cnUnits[len(cnUnits)-1-pos])
	}
	return b.String()
}

// ---- 通用文本处理 ----

// TruncateRunes 按 rune 截断，避免把一个汉字符号从中间劈开（PDF 里会出现半个字形）。
func TruncateRunes(s string, n int) string {
	if n <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// SortStrings 升序（字段名给设计器展示时要稳定顺序）。
func SortStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// splitCSV 拆「a,b,c」形式的查询参数。
func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
