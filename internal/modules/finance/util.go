package finance

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"nextorder--git/core/database"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"}

// parseDate 解析日期入参。required 为 true 时空值报错；否则返回 nil（如账单到期日可空）。
// 统一归一到 UTC 零点：DATE 列的比较与 period 键的换算都靠它，避免时区把单据算进上一个月。
func parseDate(s *string, required bool) (time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		if required {
			return time.Time{}, badReq("单据日期不能为空")
		}
		return time.Time{}, nil
	}
	v := strings.TrimSpace(*s)
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, v); err == nil {
			if !required {
				// 可空字段用 *time.Time 承载，这里仍返回零点，由调用方转指针
				return dayStart(t), nil
			}
			return dayStart(t), nil
		}
	}
	return time.Time{}, badReq("日期格式无法解析：" + v)
}

func datePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	v := t
	return &v
}

func trim(s string) string { return strings.TrimSpace(s) }

// upper3 把币种规整成 ISO 三位大写，空值按 CNY（列是 CHAR(3) NOT NULL DEFAULT 'CNY'）。
func upper3(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return "CNY"
	}
	if len(s) != 3 {
		return "CNY"
	}
	return s
}

func strconv64(v int64) string { return strconv.FormatInt(v, 10) }

// databaseTenant 给明细行显式带上租户：事务里批量插入时不依赖上下文注入，少一个 ErrNoTenant 的坑。
func databaseTenant(tid int64) database.TenantModel {
	m := database.TenantModel{}
	m.TenantID = idgen.ID(tid)
	return m
}

// allowedActions 把状态机矩阵翻成前端按钮可用列表（前端只做展示，权限与合法性以后端为准）。
func allowedActions(status string) []string {
	list := docflow.Allowed(status)
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = string(a)
	}
	return out
}

// likeArg 转义 LIKE 通配符（关键字里带 % 时不许变成全表匹配）。
func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

func escapeLike(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return likeArg(strings.TrimSpace(s))
}

// jsonText 把 JSON 数组文本规整成合法值（供其它文件复用）。
func jsonText(raw json.RawMessage) string {
	v := strings.TrimSpace(string(raw))
	if v == "" || v == "null" || !json.Valid(raw) || !strings.HasPrefix(v, "[") {
		return "[]"
	}
	return v
}
