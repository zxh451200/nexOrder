package stock

import "strings"

// likeArg 转义 LIKE 通配符，避免关键字里的 % 与 _ 变成通配。
func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}
