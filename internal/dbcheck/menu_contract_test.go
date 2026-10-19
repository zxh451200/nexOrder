package dbcheck

// 本文件守的是「一件产物两个主人」这条最容易漏的集成缺陷：
// 后端菜单种子（internal/modules/*/seed.go）声明了页面路径与标题 key，
// 前端（web/src/pages/*/route.tsx 与 locales/*.json）才是路径与文案的主人。
// 两边各写各的时，编译、单测、类型检查全都照样绿，线上表现却是：
//   - 框架以「前端没有这个页面」为由把整个菜单目录隐藏（菜单在库里、界面上看不见）；
//   - 菜单标题显示成裸 i18n key（stock.action.submit 直接给人看）。
// 这两条都是这次盘点里真实发现的，所以这里把它焊成闸，而不是只改一轮数据。

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// docActionLabels 与前端 web/src/pages/_shared/doc.ts 的 docActions 一一对应：
// 按钮文案按 <命名空间>.action.<动作> 取，少一个就会在界面上露出裸 key。
var docActionLabels = []string{"submit", "approve", "reject", "unapprove", "finish", "void", "reverse"}

// repoRoot 从测试工作目录向上找到仓库根（要同时有 go.mod、web/src/pages、internal/modules）。
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	for {
		if has(t, dir, "go.mod") && has(t, dir, "web/src/pages") && has(t, dir, "internal/modules") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("找不到仓库根（要同时有 go.mod、web/src/pages、internal/modules）")
		}
		dir = parent
	}
}

func has(t *testing.T, root, rel string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

type seedEntry struct {
	Module, Type, Code, Title, Path string
}

var (
	reType  = regexp.MustCompile(`Type:\s*"([a-z]+)"`)
	reCode  = regexp.MustCompile(`Code:\s*"([^"]+)"`)
	reTitle = regexp.MustCompile(`Title:\s*"([^"]+)"`)
	rePath  = regexp.MustCompile(`Path:\s*"([^"]+)"`)
)

// seedMenus 解析全部业务模块的菜单种子。用花括号配对扫描而不是按行正则：
// 种子条目经常跨两三行，按行读会把 Path 归到上一个条目上去。
func seedMenus(t *testing.T) []seedEntry {
	t.Helper()
	root := repoRoot(t)
	dirs, err := os.ReadDir(filepath.Join(root, "internal", "modules"))
	if err != nil {
		t.Fatalf("读 internal/modules 失败: %v", err)
	}
	var out []seedEntry
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, "internal", "modules", d.Name(), "seed.go"))
		if err != nil {
			continue // 没有 seed.go 的模块不种菜单
		}
		for _, obj := range objectsAfter(string(b), "[]seed.MenuItem{") {
			e := seedEntry{Module: d.Name()}
			e.Type = first(reType, obj)
			e.Code = first(reCode, obj)
			e.Title = first(reTitle, obj)
			e.Path = first(rePath, obj)
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		t.Fatal("一条菜单种子都没解析出来：解析器或种子写法变了，这个闸等于没装")
	}
	return out
}

func first(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

// objectsAfter 返回 anchor 那个切片字面量内部的所有顶层 {...} 片段。
// 从 anchor 末尾的 { 之后开始扫：条目自身的 { 让深度变 1，嵌套结构只会临时抬高深度；
// 深度回到 0 是条目结束，而在深度 0 上再遇到 } 就是整个切片结束。
func objectsAfter(text, anchor string) []string {
	i := strings.Index(text, anchor)
	if i < 0 {
		return nil
	}
	var out []string
	depth, start := 0, -1
	for j := i + len(anchor); j < len(text); j++ {
		switch text[j] {
		case '{':
			depth++
			if depth == 1 {
				start = j
			}
		case '}':
			if depth == 0 {
				return out
			}
			depth--
			if depth == 0 && start >= 0 {
				out = append(out, text[start:j+1])
				start = -1
			}
		}
	}
	return out
}

// frontendRoutes 返回前端真实注册的路径（不带前导斜杠）与它们的 route.tsx 文件。
func frontendRoutes(t *testing.T) map[string]string {
	t.Helper()
	root := repoRoot(t)
	pages := filepath.Join(root, "web", "src", "pages")
	dirs, err := os.ReadDir(pages)
	if err != nil {
		t.Fatalf("读 web/src/pages 失败: %v", err)
	}
	rePath := regexp.MustCompile(`path:\s*'([^']+)'`)
	out := map[string]string{}
	n := 0
	for _, d := range dirs {
		b, err := os.ReadFile(filepath.Join(pages, d.Name(), "route.tsx"))
		if err != nil {
			continue
		}
		for _, m := range rePath.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = d.Name()
			n++
		}
	}
	if n == 0 {
		t.Fatal("一条前端路由都没解析出来：route.tsx 写法变了，这个闸等于没装")
	}
	return out
}

func TestSeededMenusHaveFrontendPages(t *testing.T) {
	menus := seedMenus(t)
	routes := frontendRoutes(t)
	var missing []string
	for _, e := range menus {
		if e.Type != "menu" {
			continue // 目录只做分组，按钮没有路径
		}
		p := strings.TrimPrefix(e.Path, "/")
		if p == "" {
			t.Errorf("%s 模块的菜单 %s 是 menu 却没有 Path", e.Module, e.Code)
			continue
		}
		if _, ok := routes[p]; !ok {
			missing = append(missing, fmt.Sprintf("%s：菜单 %s 指向 /%s，前端 pages/ 里没有这条路由", e.Module, e.Code, p))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("后端菜单指向了不存在的页面（框架会按「前端没有这个页面」把它们全部隐藏）：\n  %s",
			strings.Join(missing, "\n  "))
	}
}

// ---- i18n 文案 ----

func flatten(prefix string, v any, into map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, sub := range t {
			flatten(prefix+"."+k, sub, into)
		}
	default:
		into[prefix] = true
	}
}

func readDict(t *testing.T, path string) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败: %v", path, err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("%s 不是合法 JSON: %v", path, err)
	}
	out := map[string]bool{}
	for k, v := range raw {
		flatten(k, v, out)
	}
	return out
}

// allLocaleFiles 复刻前端 i18n 的取数方式（web/src/framework/i18n/init.ts 里那句
// import.meta.glob('/src/**/locales/*.json')）：框架、插件、页面的语言包全都算，
// 否则 common.edit 这类框架自带文案会被误报成缺翻译。
func allLocaleFiles(t *testing.T, lang string) []string {
	t.Helper()
	root := repoRoot(t)
	var files []string
	mark := string(filepath.Separator) + "locales" + string(filepath.Separator)
	err := filepath.WalkDir(filepath.Join(root, "web", "src"), func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if filepath.Base(p) != lang+".json" || !strings.Contains(p, mark) {
			return nil
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 web/src 失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("没找到任何 %s 语言包：扫描路径变了，这个闸等于没装", lang)
	}
	return files
}

func mergedDict(t *testing.T, lang string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, f := range allLocaleFiles(t, lang) {
		for k := range readDict(t, f) {
			out[k] = true
		}
	}
	return out
}

func TestSeededMenuTitlesHaveTranslations(t *testing.T) {
	zh, en := mergedDict(t, "zh-CN"), mergedDict(t, "en-US")
	var missZh, missEn []string
	seen := map[string]bool{}
	for _, e := range seedMenus(t) {
		if e.Title == "" || seen[e.Title] {
			continue
		}
		seen[e.Title] = true
		if !zh[e.Title] {
			missZh = append(missZh, fmt.Sprintf("%s（%s 模块 %s）", e.Title, e.Module, e.Code))
		}
		if !en[e.Title] {
			missEn = append(missEn, fmt.Sprintf("%s（%s 模块 %s）", e.Title, e.Module, e.Code))
		}
	}
	if len(missZh) > 0 {
		sort.Strings(missZh)
		t.Errorf("菜单标题在 zh-CN 里没有翻译，界面会显示裸 key：\n  %s", strings.Join(missZh, "\n  "))
	}
	if len(missEn) > 0 {
		sort.Strings(missEn)
		t.Errorf("菜单标题在 en-US 里没有翻译：\n  %s", strings.Join(missEn, "\n  "))
	}
}

func TestLocaleFilesHaveKeyParity(t *testing.T) {
	root := repoRoot(t)
	pages := filepath.Join(root, "web", "src", "pages")
	dirs, err := os.ReadDir(pages)
	if err != nil {
		t.Fatalf("读 web/src/pages 失败: %v", err)
	}
	checked := 0
	for _, d := range dirs {
		zhP := filepath.Join(pages, d.Name(), "locales", "zh-CN.json")
		enP := filepath.Join(pages, d.Name(), "locales", "en-US.json")
		zhB, zhErr := os.ReadFile(zhP)
		enB, enErr := os.ReadFile(enP)
		if zhErr != nil && enErr != nil {
			continue // 该模块没有自带语言包（可能是纯目录或复用框架文案）
		}
		if zhErr != nil || enErr != nil {
			t.Errorf("%s 模块的 locales 只有一份：zh-CN 存在=%v en-US 存在=%v（两份必须同时有）",
				d.Name(), zhErr == nil, enErr == nil)
			continue
		}
		checked++
		flat := func(b []byte) map[string]bool {
			var raw map[string]any
			if err := json.Unmarshal(b, &raw); err != nil {
				t.Fatalf("%s/locales 解析失败: %v", d.Name(), err)
			}
			out := map[string]bool{}
			for k, v := range raw {
				flatten(k, v, out)
			}
			return out
		}
		zk, ek := flat(zhB), flat(enB)
		var onlyZh, onlyEn []string
		for k := range zk {
			if !ek[k] {
				onlyZh = append(onlyZh, k)
			}
		}
		for k := range ek {
			if !zk[k] {
				onlyEn = append(onlyEn, k)
			}
		}
		sort.Strings(onlyZh)
		sort.Strings(onlyEn)
		if len(onlyZh) > 0 || len(onlyEn) > 0 {
			t.Errorf("%s 模块两份 locale 的 key 不对等：只在 zh-CN=%v；只在 en-US=%v", d.Name(), onlyZh, onlyEn)
		}
	}
	if checked == 0 {
		t.Fatal("没有任何模块带 locales：扫描路径变了，这个闸等于没装")
	}
}

// reDocNS 抓 DocActionButtons 的命名空间：状态动作按钮的文案 key 是 <ns>.action.<动作>，
// 按钮渲染时按后端返回的 actions 逐个取，缺一个就在界面上露出裸 key。
var reDocNS = regexp.MustCompile(`ns="([a-z_]+)"`)

func TestDocActionLabelsAreTranslated(t *testing.T) {
	root := repoRoot(t)
	zh, en := mergedDict(t, "zh-CN"), mergedDict(t, "en-US")
	pages := filepath.Join(root, "web", "src", "pages")
	dirs, err := os.ReadDir(pages)
	if err != nil {
		t.Fatalf("读 web/src/pages 失败: %v", err)
	}
	found := 0
	for _, d := range dirs {
		// _shared 是这些按钮组件自己的定义所在，不是使用方，没有命名空间可言
		if !d.IsDir() || strings.HasPrefix(d.Name(), "_") {
			continue
		}
		namespaces := map[string]bool{}
		_ = filepath.WalkDir(filepath.Join(pages, d.Name()), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".tsx") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			if !strings.Contains(string(b), "DocActionButtons") {
				return nil
			}
			for _, m := range reDocNS.FindAllStringSubmatch(string(b), -1) {
				namespaces[m[1]] = true
			}
			return nil
		})
		if len(namespaces) == 0 {
			if used := usageOfDocButtons(t, filepath.Join(pages, d.Name())); used {
				t.Errorf("%s 模块用了 DocActionButtons 却没有 ns=\"...\" 命名空间，按钮文案无处可取", d.Name())
			}
			continue
		}
		found++
		for ns := range namespaces {
			for _, a := range docActionLabels {
				k := ns + ".action." + a
				if !zh[k] {
					t.Errorf("%s 缺 zh-CN 文案 %s（该动作的按钮会显示裸 key）", d.Name(), k)
				}
				if !en[k] {
					t.Errorf("%s 缺 en-US 文案 %s", d.Name(), k)
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("没有任何模块用 DocActionButtons：这套按钮要么被删了要么改了名，闸等于没装")
	}
}

// usageOfDocButtons 判断某个目录下是否真的引用了共享按钮（用于给出准确报错，不让上面那条漏掉）。
func usageOfDocButtons(t *testing.T, dir string) bool {
	t.Helper()
	hit := false
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".tsx") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err == nil && strings.Contains(string(b), "DocActionButtons") {
			hit = true
		}
		return nil
	})
	return hit
}
