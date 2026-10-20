package dbcheck

// 共用行编辑器 LineItemsEditor 的文案 key 是按命名空间拼出来的（<ns>.items.* / <ns>.field.*）。
// 少一条 i18next 不会报错，界面会直接显示 "finance.items.title" 这类裸 key——
// sales/purchase 有、finance 漏掉的那批就是这么漏出去的（2026-10-21 实机截图发现）。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var lineItemsKeys = []string{
	"items.title", "items.add", "items.goods", "items.rowNo",
	"items.lineTotal", "items.tax", "items.remove", "items.previewTotal", "items.empty",
	"field.uom", "field.qtyMilli", "field.unitPriceMicro",
	"field.discountCent", "field.amountCent", "field.taxRateMicro",
}

// LineItemsEditor 目前被这三个命名空间使用。
var lineItemsNamespaces = []string{"sales", "purchase", "finance"}

func TestLineItemsLocaleContract(t *testing.T) {
	root := repoRoot(t)
	for _, ns := range lineItemsNamespaces {
		for _, lang := range []string{"zh-CN", "en-US"} {
			path := filepath.Join(root, "web", "src", "pages", ns, "locales", lang+".json")
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("读 %s 失败: %v", path, err)
			}
			var raw map[string]map[string]any
			if err := json.Unmarshal(b, &raw); err != nil {
				t.Fatalf("%s 不是合法 JSON: %v", path, err)
			}
			block, ok := raw[ns]
			if !ok {
				t.Fatalf("%s 缺少 %q 命名空间", path, ns)
			}
			for _, key := range lineItemsKeys {
				if _, ok := lookupPath(block, key); !ok {
					t.Errorf("%s 缺少 %s.%s（行编辑器会显示裸 key）", path, ns, key)
				}
			}
		}
	}
}

func lookupPath(m map[string]any, path string) (any, bool) {
	var cur any = m
	start := 0
	for i := 0; i <= len(path); i++ {
		if i != len(path) && path[i] != '.' {
			continue
		}
		key := path[start:i]
		next, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = next[key]
		if !ok {
			return nil, false
		}
		start = i + 1
	}
	return cur, true
}
