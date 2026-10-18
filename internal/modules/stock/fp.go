package stock

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// 定点标度：数量 1e-3、金额 1e-2（分）、单价/成本 1e-4 元。
// 三个标度相乘会溢出 int64 的边界要单独算，这里用 big.Int 做一次精确乘除再回到 int64。
const (
	milliScale    = int64(1000)                         // qty_milli：1 单位 = 1000
	centScale     = int64(100)                          // amount_cent：1 元 = 100
	microPrice    = int64(10000)                        // unit_price_micro / unit_cost_micro：1 元 = 10000
	qtyTimesPrice = milliScale * microPrice / centScale // = 1e5：qty_milli*price_micro -> amount_cent 的除数
)

// divRoundHalfUp 计算 numer/denom，按「远离零的 half-up」取整。
// 会计口径是 0.5 进位而不是银行家舍入，所以负数先取绝对值再补符号：
// -7/2 = -4（truncate）而 half-up 要给 -4，-5/2 half-up 要给 -3。
func divRoundHalfUp(numer, denom int64) int64 {
	if denom == 0 {
		return 0
	}
	neg := numer < 0
	d := denom
	if d < 0 {
		d = -d
		neg = !neg
	}
	n := numer
	if neg {
		n = -numer
	}
	// n + d/2 可能溢出，用 big.Int 兜住（金额最大到 1e14 级，乘上标度后仍在 int64 内，
	// 但 half-up 的 +d/2 在 n 接近上限时会溢出，这里统一走 big 更省心）。
	sum := new(big.Int).SetInt64(n)
	sum.Add(sum, new(big.Int).SetInt64(d/2))
	q := new(big.Int).Div(sum, new(big.Int).SetInt64(d))
	if neg {
		return -q.Int64()
	}
	return q.Int64()
}

// amountCentOf 由数量与单价算金额（分）：qty_milli * price_micro / 1e5，half-up 一次。
func amountCentOf(qtyMilli, unitMicro int64) int64 {
	return divRoundHalfUp(qtyMilli*unitMicro, qtyTimesPrice)
}

// divRoundHalfUpBig 是 divRoundHalfUp 的大数版，供 qty*cost 可能溢出 int64 的场合使用。
func divRoundHalfUpBig(numer *big.Int, denom int64) int64 {
	if denom == 0 {
		return 0
	}
	d := new(big.Int).SetInt64(denom)
	if d.Sign() < 0 {
		d.Neg(d)
	}
	n := new(big.Int).Set(numer)
	neg := n.Sign() < 0
	if neg {
		n.Neg(n)
	}
	n.Add(n, new(big.Int).Rsh(d, 1))
	q := new(big.Int).Div(n, d)
	if neg {
		return -q.Int64()
	}
	return q.Int64()
}

// mulDivQtyCost 算单笔 qty_milli * cost_micro 的金额（分），中间量走 big 防溢出。
func mulDivQtyCost(qtyMilli, costMicro int64) int64 {
	p := new(big.Int).SetInt64(qtyMilli)
	p.Mul(p, big.NewInt(costMicro))
	return divRoundHalfUpBig(p, qtyTimesPrice)
}

// bigMulSub 算 a*b - c*d，全程整数，返回 big.Int 供后续除法一次舍入。
func bigMulSub(a, b, c, d int64) *big.Int {
	l := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	r := new(big.Int).Mul(big.NewInt(c), big.NewInt(d))
	return l.Sub(l, r)
}

// Date 是 DATE 列（biz_stock_doc.doc_date / biz_batch.prod_date 等）的 Go 表示。
//
// 为什么不用 time.Time 或 string：
//   - time.Time 写进 DATE 列，MySQL 要截断时间部分、PG 会报参数类型不匹配（timestamp -> date 不隐式转）；
//   - string 读不回来：MySQL DSN 开了 parseTime，DATE 列会以 time.Time 返回，扫进 string 直接 unsupported Scan。
//
// 所以自己实现 Valuer/Scanner：写出去是 'YYYY-MM-DD' 文本（两引擎都接受），
// 读回来兼容 time.Time / []byte / string 三种载体。
type Date struct{ t time.Time }

// MakeDate 取时间的 UTC 日期部分。
func MakeDate(t time.Time) Date { return Date{t: t.UTC().Truncate(24 * time.Hour)} }

// ParseDate 解析 YYYY-MM-DD。
func ParseDate(s string) (Date, error) {
	v := strings.TrimSpace(s)
	if len(v) >= 10 {
		v = v[:10]
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return Date{}, fmt.Errorf("stock: 日期格式应为 YYYY-MM-DD，当前为 %q", s)
	}
	return Date{t: t}, nil
}

// Time 返回日期零点（UTC）。零值原样返回，由调用方判 IsZero。
func (d Date) Time() time.Time { return d.t }

// IsZero 报告日期是否为空。
func (d Date) IsZero() bool { return d.t.IsZero() }

// String 是 YYYY-MM-DD。
func (d Date) String() string {
	if d.t.IsZero() {
		return ""
	}
	return d.t.Format("2006-01-02")
}

// Value 落库为 'YYYY-MM-DD' 文本；零值落 NULL（NOT NULL 列由服务层先校验掉）。
func (d Date) Value() (driver.Value, error) {
	if d.t.IsZero() {
		return nil, nil
	}
	return d.t.UTC().Format("2006-01-02"), nil
}

// Scan 读库：接受 time.Time / *time.Time / []byte / string / nil。
func (d *Date) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		d.t = time.Time{}
	case time.Time:
		d.t = v.UTC().Truncate(24 * time.Hour)
	case *time.Time:
		if v == nil {
			d.t = time.Time{}
		} else {
			d.t = v.UTC().Truncate(24 * time.Hour)
		}
	case []byte:
		return d.scanText(string(v))
	case string:
		return d.scanText(v)
	default:
		return fmt.Errorf("stock: 无法把 %T 当作日期读入", src)
	}
	return nil
}

func (d *Date) scanText(s string) error {
	if strings.TrimSpace(s) == "" {
		d.t = time.Time{}
		return nil
	}
	t, err := ParseDate(s)
	if err != nil {
		return err
	}
	d.t = t.t
	return nil
}

// MarshalJSON 输出 "YYYY-MM-DD"，空日期输出 null（与生成骨架的 *time.Time 行为一致）。
func (d Date) MarshalJSON() ([]byte, error) {
	if d.t.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.t.UTC().Format("2006-01-02"))
}

// UnmarshalJSON 接受 "YYYY-MM-DD"、RFC3339 与 null。
func (d *Date) UnmarshalJSON(b []byte) error {
	var s *string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == nil || strings.TrimSpace(*s) == "" {
		d.t = time.Time{}
		return nil
	}
	if len(*s) >= 10 && (*s)[4] == '-' {
		t, err := ParseDate(*s)
		if err != nil {
			return err
		}
		d.t = t.t
		return nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return fmt.Errorf("stock: 无法解析日期 %q", *s)
	}
	d.t = t.UTC().Truncate(24 * time.Hour)
	return nil
}

// GormDataType 让 GORM 把本类型当日期列处理。
func (Date) GormDataType() string { return "date" }

// days 返回两个日期相差的整天数（b - a），用于保质期/临期判断。
func days(a, b time.Time) int64 {
	return int64(b.UTC().Truncate(24*time.Hour).Sub(a.UTC().Truncate(24*time.Hour)).Hours() / 24)
}
