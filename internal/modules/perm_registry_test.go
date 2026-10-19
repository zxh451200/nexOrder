package modules

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 这道闸管的是一个测试永远发现不了的缺陷：路由上挂了权限点，却没有任何菜单种子把它授出去。
// 单元/真库测试都直接调 service，不经过 HTTP 权限中间件，所以那条路由在真实部署里永远 403，
// 而整套测试依然全绿。
//
// 判据按**语境**取，不按文件位置猜：
//   core.Perm(<参数>) 里出现的 = 挂在路由上的要求；
//   Perm: <字段>   里出现的 = 菜单种子授予的。
// 三种写法都要认：字面量、包内常量、`perm("list")` 助手（助手名必须核对上，
// 否则 col("goods") 这类无关单参调用会被折成权限码）。
//
// 已知限制：权限码若在运行时拼接，源码里没有可匹配的形状。兜底是
// TestEveryModuleDeclaresPerms —— 模块一条都扫不到就直接失败，让"看不见"变成报错。

var (
	routeArgRe = regexp.MustCompile(`core\.Perm\(((?:[^()]|\([^()]*\))*)\)`)
	seedArgRe  = regexp.MustCompile(`\bPerm:\s*("[a-z0-9_:]+"|\w+(?:\("[a-z0-9_]+"\))?)`)

	// 助手前缀允许写成 "report:" 这种带尾冒号的形状（report 的真实写法），
	// 严格要求引号紧跟标识符会让整个模块的权限解析不出来，被误判成"接口没鉴权"。
	helperDefRe = regexp.MustCompile(`func (\w+)\(suffix string\) string \{[^}]*?"([a-z0-9_]+):?"`)
	// 常量表：`const PermEdit = "goods:edit"`、块内裸 `PermList = "..."`、带类型的
	// `X string = "a:b"`。const/var 必须是非捕获组，否则 (\w+) 抓到的是关键字本身，
	// 整张常量表都废（实测踩过：报的是"扫不到 goods:edit"）。
	constRe      = regexp.MustCompile(`(?m)^[ \t]*(?:(?:const|var)[ \t]+)?([A-Za-z]\w*)[ \t]+(?:[A-Za-z_][\w\[\]]*[ \t]+)?=[ \t]*"([a-z0-9_]+:[a-z0-9_]+)"`)
	litRe        = regexp.MustCompile(`"([a-z0-9_]+:[a-z0-9_]+)"`)
	helperCallRe = regexp.MustCompile(`^(\w+)\("([a-z0-9_]+)"\)$`)

	skipPermCheck = map[string]bool{"example": true}                   // 出厂演示模块
	noRoutePerms  = map[string]bool{"bizdict": true, "bizqueue": true, "bizalerts": true} // 纯数据 / 纯 worker 模块，不挂路由
)

type scan struct {
	route  map[string]string // 权限码 -> 出处
	seeded map[string]string
}

func moduleDirs(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读模块目录失败: %v", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !skipPermCheck[e.Name()] {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func readSources(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("读 %s 失败: %v", dir, err)
	}
	for _, f := range matches {
		if strings.HasSuffix(f, "_test.go") {
			continue // 测试里的假权限码不算契约
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读 %s 失败: %v", f, err)
		}
		files[filepath.Base(f)] = string(raw)
	}
	return files
}

type facts struct {
	consts       map[string]string
	helperName   string
	helperPrefix string
}

func factsOf(files map[string]string) facts {
	f := facts{consts: map[string]string{}}
	for _, src := range files {
		for _, c := range constRe.FindAllStringSubmatch(src, -1) {
			f.consts[c[1]] = c[2]
		}
		if h := helperDefRe.FindStringSubmatch(src); h != nil {
			f.helperName, f.helperPrefix = h[1], h[2]
		}
	}
	return f
}

// resolve 把一个参数位置折成权限码；解不出来返回空串。
// 宁可漏一条（由"模块一条都没扫到"兜底报错），也不要猜错方向造出误报。
func (f facts) resolve(arg string) string {
	arg = strings.TrimSpace(arg)
	if m := litRe.FindStringSubmatch(arg); m != nil {
		return m[1]
	}
	if m := helperCallRe.FindStringSubmatch(arg); m != nil && f.helperName != "" && m[1] == f.helperName {
		return f.helperPrefix + ":" + m[2]
	}
	if v, ok := f.consts[arg]; ok {
		return v
	}
	return ""
}

func scanModule(dir string, files map[string]string) scan {
	s := scan{route: map[string]string{}, seeded: map[string]string{}}
	f := factsOf(files)
	for name, src := range files {
		for _, m := range routeArgRe.FindAllStringSubmatch(src, -1) {
			if p := f.resolve(m[1]); p != "" {
				s.route[p] = dir + "/" + name
			}
		}
		for _, m := range seedArgRe.FindAllStringSubmatch(src, -1) {
			if p := f.resolve(m[1]); p != "" {
				s.seeded[p] = dir + "/" + name
			}
		}
	}
	return s
}

func scanAll(t *testing.T) (map[string]scan, []string) {
	t.Helper()
	dirs := moduleDirs(t)
	out := map[string]scan{}
	for _, d := range dirs {
		out[d] = scanModule(d, readSources(t, d))
	}
	return out, dirs
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func has(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// TestScannerReadsTheRealShapes 给解析器配正反样本。
// 扫描型闸最常见的假绿是正则匹配不到东西，于是"零违规"其实是"零检查"。
func TestScannerReadsTheRealShapes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// 形状一：助手（sales/purchase/report 的真实写法）
	write("module.go", `func perm(suffix string) string { return docflow.PermFor("goods", suffix) }
	r.GET("/x", core.Perm(perm("list")), h.List)`)
	write("seed.go", `{Perm: perm("list"), Code: "goods:list"}`)
	// 形状二：包内常量（docprint 的真实写法）
	write("const.go", `const PermEdit = "goods:edit"`)
	write("route2.go", `r.POST("/x", core.Perm(PermEdit), h.Save)`)
	write("seed2.go", `{Perm: PermEdit}`)
	// 反样本：语境不像权限码的字符串，一个都不许收
	write("noise.go", `middleware.RateLimit(d.Cache, d.Log, "goods:decide", middleware.ByUser(), 60, time.Minute)
const tbl = "goods:item"
r.GET("/y", core.Perm(otherPkgConst))`)

	s := scanModule(dir, readSources(t, dir))
	for _, want := range []string{"goods:list", "goods:edit"} {
		if !has(keys(s.route), want) {
			t.Errorf("路由侧扫不到 %s，实际 %v", want, keys(s.route))
		}
		if !has(keys(s.seeded), want) {
			t.Errorf("种子侧扫不到 %s，实际 %v", want, keys(s.seeded))
		}
	}
	for _, bad := range []string{"goods:decide", "goods:item", "otherPkgConst"} {
		if has(keys(s.route), bad) || has(keys(s.seeded), bad) {
			t.Errorf("把非权限码的字符串当成了权限码：%s（%v / %v）", bad, keys(s.route), keys(s.seeded))
		}
	}
}

func TestEveryRoutePermIsSeeded(t *testing.T) {
	all, _ := scanAll(t)
	route, seeded := map[string]string{}, map[string]string{}
	for d, s := range all {
		for k, v := range s.route {
			route[d+"|"+k] = v
		}
		for k := range s.seeded {
			seeded[d+"|"+k] = ""
		}
	}
	if len(route) < 30 {
		t.Fatalf("只扫到 %d 条挂载权限，明显少于预期——解析器坏了，这道闸现在是空转的", len(route))
	}
	var missing []string
	for key, where := range route {
		if _, ok := seeded[key]; !ok {
			missing = append(missing, strings.SplitN(key, "|", 2)[1]+"（挂于 "+where+"）")
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("这些权限挂在路由上却没有菜单种子授予，真实环境里点进去就是 403：%v", missing)
	}
	t.Logf("权限码：挂载侧 %d 条，种子侧 %d 条", len(route), len(seeded))
}

// TestEveryModuleDeclaresPerms 是已知限制的兜底：
// 业务模块一条权限都扫不到，要么接口没鉴权，要么写法绕过了扫描。两种都必须出声。
func TestEveryModuleDeclaresPerms(t *testing.T) {
	all, dirs := scanAll(t)
	var silent []string
	for _, d := range dirs {
		if noRoutePerms[d] {
			continue
		}
		if len(all[d].route) == 0 {
			silent = append(silent, d)
		}
	}
	if len(silent) > 0 {
		t.Errorf("这些模块一条权限都没扫到，必须人工确认是没鉴权还是绕过扫描：%v", silent)
	}
}

// TestNoCrossModuleReuse 抓复制粘贴：sales 的包里出现 "purchase:list"，
// 意味着授一个权限会连带开另一个模块的口子。
func TestNoCrossModuleReuse(t *testing.T) {
	dirs := moduleDirs(t)
	known := map[string]bool{}
	for _, d := range dirs {
		known[d] = true
	}
	var bad []string
	for _, d := range dirs {
		for file, src := range readSources(t, d) {
			for _, m := range litRe.FindAllStringSubmatch(src, -1) {
				perm := m[1]
				prefix := perm[:strings.Index(perm, ":")]
				// 只认「另一个已知业务模块的前缀」，否则 GORM 的 column:xxx、
				// i18n 的 a:b 键都会被当成跨模块抄权限。
				if prefix != d && known[prefix] {
					bad = append(bad, d+"/"+file+" 里出现 "+perm)
				}
			}
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		t.Errorf("权限码前缀与所在模块不符（疑似从别的模块抄来）：%v", bad)
	}
}
