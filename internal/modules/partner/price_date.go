package partner

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
)

// PriceDate 是 biz_partner_price.valid_from / valid_to 这类 DATE 列的 Go 表示。
//
// 为什么不用 time.Time 或 string（与 internal/modules/stock.Date 同因）：
//   - time.Time 写进 DATE 列，PostgreSQL 要 timestamp -> date 的隐式转换，会报类型不匹配；
//   - string 读不回来：MySQL DSN 开了 parseTime，DATE 列会以 time.Time 返回，
//     扫进 string 直接 unsupported Scan。
//
// 自己实现 Valuer / Scanner：写出去是 'YYYY-MM-DD' 文本（两引擎都接受），
// 读回来兼容 time.Time / []byte / string / nil。
type PriceDate struct{ t time.Time }

// ParsePriceDate 解析日期；空串返回 nil（表示不限）。也接受带时间的值，只取日期部分。
func ParsePriceDate(s string) (*PriceDate, error) {
	v := strings.TrimSpace(s)
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{
		"2006-01-02",
		time.RFC3339Nano,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
	} {
		if t, err := time.Parse(layout, v); err == nil {
			u := t.UTC()
			return &PriceDate{t: time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)}, nil
		}
	}
	return nil, fmt.Errorf("partner: 日期格式应为 YYYY-MM-DD，当前为 %q", s)
}

// Time 返回日期零点（UTC）。
func (d PriceDate) Time() time.Time { return d.t }

// IsZero 报告日期是否为空。
func (d PriceDate) IsZero() bool { return d.t.IsZero() }

// After 报告 d 是否晚于 o。
func (d PriceDate) After(o PriceDate) bool { return d.t.After(o.t) }

// String 是 YYYY-MM-DD；零值返回空串。
func (d PriceDate) String() string {
	if d.t.IsZero() {
		return ""
	}
	return d.t.Format("2006-01-02")
}

// Value 落库为 'YYYY-MM-DD' 文本；零值落 NULL。
func (d PriceDate) Value() (driver.Value, error) {
	if d.t.IsZero() {
		return nil, nil
	}
	return d.t.UTC().Format("2006-01-02"), nil
}

// Scan 读库：接受 time.Time / *time.Time / []byte / string / nil。
func (d *PriceDate) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		d.t = time.Time{}
	case time.Time:
		u := v.UTC()
		d.t = time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	case *time.Time:
		if v == nil {
			d.t = time.Time{}
		} else {
			u := v.UTC()
			d.t = time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
		}
	case []byte:
		return d.scanText(string(v))
	case string:
		return d.scanText(v)
	default:
		return fmt.Errorf("partner: 无法把 %T 当作日期读入", src)
	}
	return nil
}

func (d *PriceDate) scanText(s string) error {
	v := strings.TrimSpace(s)
	if len(v) >= 10 {
		v = v[:10]
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return fmt.Errorf("partner: 无法解析日期 %q", s)
	}
	d.t = t
	return nil
}
