package docprint

import (
	"path/filepath"
	"strings"
	"time"
)

// apiTimeLayouts 接受前端日期控件与常见 ISO 形态。
var apiTimeLayouts = []string{
	time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05",
	"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02",
}

// parseAPITime 解析查询参数里的时间。
func parseAPITime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, l := range apiTimeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, &time.ParseError{Value: s, Message: "unsupported time format"}
}

// sanitizeName 只用于响应头的文件名：剥掉目录与可能破坏 Header 结构的字符。
// 对象键与此无关（由 storage.ObjectKey 用租户 + 雪花 ID 生成）。
func sanitizeName(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.NewReplacer(`"`, "", "\r", "", "\n", "", ";", "", "\x00", "").Replace(n)
	if strings.TrimSpace(n) == "" {
		return "print.pdf"
	}
	return n
}
