package flow

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"}

// parseTime 解析日期 / 日期时间；空串或 nil 返回 nil。
func parseTime(s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	v := strings.TrimSpace(*s)
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, v); err == nil {
			return &t, nil
		}
	}
	return nil, &time.ParseError{Value: v, Message: "unsupported time format"}
}

// likeArg 转义 LIKE 通配符：关键字里带的 % 与 _ 不许变成匹配语法。
func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// parseInt64 解析整数分。
func parseInt64(s string) (int64, error) { return strconvParseInt(strings.TrimSpace(s), 10, 64) }

// yuanToCent 把「元」字符串（最多两位小数）换成整数分：
// 只允许一次字符串切分 + 整数乘法，绝不出现 float，避免出现 0.1+0.2 这类中间量。
func yuanToCent(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	neg := strings.HasPrefix(s, "-")
	if neg || strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	parts := strings.SplitN(s, ".", 3)
	if len(parts) > 2 || parts[0] == "" {
		return 0, errBadAmount
	}
	yuan, err := strconvParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, errBadAmount
	}
	cent := int64(0)
	if len(parts) == 2 {
		f := parts[1]
		if len(f) > 2 {
			return 0, errBadAmount // 超过分位的精度本包不接（要半分级舍入请显式调用金额工具）
		}
		for len(f) < 2 {
			f += "0"
		}
		cent, err = strconvParseInt(f, 10, 64)
		if err != nil {
			return 0, errBadAmount
		}
	}
	v := yuan*100 + cent
	if neg {
		v = -v
	}
	return v, nil
}

var errBadAmount = errors.New("金额格式不对")

func strconvParseInt(s string, base, bitSize int) (int64, error) {
	return strconv.ParseInt(s, base, bitSize)
}
