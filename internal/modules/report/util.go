package report

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// statusOf 取业务错误的 HTTP 状态码（非业务错误按 500）。
// 异步任务里用它把「报表不存在 / 配置非法」变成能原样展示给用户的失败原因。
func statusOf(err error) int {
	var re *response.Error
	if errors.As(err, &re) {
		return re.Status
	}
	return http.StatusInternalServerError
}

// codeRe 是报表编码的格式：编码会作为运行接口的路径段，只允许能安全出现在 URL 与文件名里的字符。
var codeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// likeArg 转义 LIKE 通配符（不转义的话 keyword 里的 % 会变成「全匹配」）。
func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

func parseID(s string) (idgen.ID, bool) {
	id, err := idgen.Parse(strings.TrimSpace(s))
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func parseIDs(list []string) ([]idgen.ID, bool) {
	ids := make([]idgen.ID, 0, len(list))
	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		id, ok := parseID(s)
		if !ok {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

func isOn(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return false
}

// boolPtr 把查询参数里的三态（未给 / 真 / 假）表达成 *bool。
func boolPtr(v string) *bool {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	b := isOn(v)
	return &b
}

func safeFilePart(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r > 127:
			b.WriteRune(r) // 中文等非 ASCII 交给 excel 的 cleanText 与存储层处理
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}
