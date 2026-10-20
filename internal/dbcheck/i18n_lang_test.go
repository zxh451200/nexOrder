package dbcheck

// 语言包里的「混排」是二开最常见的低级缺陷：脚手架生成的文案是「新增Stock」「Code不能为空」，
// 中英夹杂，页面上看起来像没翻译完。这类问题不会让编译或类型检查失败，只有人肉看截图才会发现。
// 这里把口径写成断言：
//   - zh-CN：含中文的条目里不允许出现「英文单词」（插值 {{x}} 与少量通用缩写除外）；
//   - en-US：不允许出现中文（说明某条中文被误抄进了英文包）。
//
// 例外必须登记理由，而不是把规则放宽成「有中文就跳过」。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	cjkRe     = regexp.MustCompile(`[\p{Han}]`)
	latinWord = regexp.MustCompile(`[A-Za-z]{2,}`)
	interpRe  = regexp.MustCompile(`\{\{?[^}]*\}?\}`)
	htmlTagRe = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
)

// latinAllowedInZh 是允许出现在中文文案里的英文串（通用缩写/单位/专有名词）。
var latinAllowedInZh = map[string]bool{
	"ID": true, "JSON": true, "URL": true, "PDF": true, "Excel": true, "SKU": true,
	"elements": true, "jobId": true, "mm": true, "MB": true, "xlsx": true,
	"CNY": true, "cm": true, "kg": true, "API": true, "HTTP": true,
	"NexOrder": true, "NexAdmin": true, "i18n": true, "md": true,
}

func flattenValues(prefix string, v any, out map[string]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, sub := range t {
			flattenValues(prefix+"."+k, sub, out)
		}
	case string:
		out[prefix] = t
	}
}

// localeFiles 只扫**用户区**的语言包（pages/*/locales + web/src/locales）：
// 框架自带语言包里大量 AI/IP/QPS 这类技术缩写是正常的，框架区也不允许我们改，
// 把它们算进来只会逼着把规则放宽成没牙的摆设。
func localeFiles(t *testing.T, lang string) []string {
	t.Helper()
	root := repoRoot(t)
	var files []string
	pages := filepath.Join(root, "web", "src", "pages")
	dirs, err := os.ReadDir(pages)
	if err != nil {
		t.Fatalf("读 web/src/pages 失败: %v", err)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		p := filepath.Join(pages, d.Name(), "locales", lang+".json")
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		}
	}
	if g := filepath.Join(root, "web", "src", "locales", lang+".json"); has(t, root, "web/src/locales/"+lang+".json") {
		files = append(files, g)
	}
	if len(files) == 0 {
		t.Fatalf("没找到用户区 %s 语言包", lang)
	}
	return files
}

func scanLocaleValues(t *testing.T) (zh map[string]string, en map[string]string) {
	t.Helper()
	load := func(lang string) map[string]string {
		out := map[string]string{}
		for _, f := range localeFiles(t, lang) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("读 %s 失败: %v", f, err)
			}
			var raw map[string]any
			if err := json.Unmarshal(b, &raw); err != nil {
				t.Fatalf("%s 不是合法 JSON: %v", f, err)
			}
			for k, v := range raw {
				flattenValues(k, v, out)
			}
		}
		return out
	}
	return load("zh-CN"), load("en-US")
}

func TestChineseLocaleHasNoLatinLeftovers(t *testing.T) {
	zh, _ := scanLocaleValues(t)
	if len(zh) < 400 {
		t.Fatalf("只读到 %d 条中文文案，扫描范围明显不对（闸不能空转）", len(zh))
	}
	var bad []string
	for key, val := range zh {
		if !cjkRe.MatchString(val) {
			continue // 纯英文的条目（如产品名）不在这条规则里
		}
		clean := interpRe.ReplaceAllString(val, " ")
		clean = htmlTagRe.ReplaceAllString(clean, " ")
		for _, w := range latinWord.FindAllString(clean, -1) {
			if latinAllowedInZh[w] {
				continue
			}
			bad = append(bad, key+" = "+val+"（英文片段 \""+w+"\"）")
			break
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf("中文文案里混进英文（脚手架未翻译完？）：\n  %s", strings.Join(bad, "\n  "))
	}
}

func TestEnglishLocaleHasNoChinese(t *testing.T) {
	_, en := scanLocaleValues(t)
	if len(en) < 400 {
		t.Fatalf("只读到 %d 条英文文案（闸不能空转）", len(en))
	}
	var bad []string
	for key, val := range en {
		if cjkRe.MatchString(val) {
			bad = append(bad, key+" = "+val)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf("英文语言包里出现中文：\n  %s", strings.Join(bad, "\n  "))
	}
}
