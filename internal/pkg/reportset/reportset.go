// Package reportset 是报表数据集的注册表：把「用户在页面上勾选的维度 / 度量 / 过滤条件」
// 翻译成一条可以安全执行的聚合 SQL。
//
// 为什么要有这个包：报表配置的 group_by / metrics / filters 来自用户输入，
// 而 SQL 里**没有占位符能放标识符**（列名、表达式只能拼进语句）。
// 一旦把请求里的字符串直接拼进 SELECT，就是注入口。
// 唯一守得住的做法是白名单：这里以注册制声明每个数据集的表、维度、度量、过滤列，
// 运行时只接受注册名，任何未注册的标识符（哪怕只改了一个字母）立刻返回 BadRequest ——
// 不做「清洗后放行」，因为清洗规则永远比攻击面少一条。
//
// 三条硬规矩（改动本包前先读懂）：
//  1. 只有注册代码里的字面量能进 SQL；请求值一律走 ? 占位符。
//  2. 金额/数量的聚合必须是整数运算（分、1e-3 数量、1e-4 单价），
//     除法用引擎各自的整数除（MySQL 的 `/` 返回 decimal，必须用 DIV；PostgreSQL 的 `/` 对整数就是整除）。
//  3. 方言差异只允许出现在注册项的 Expr 里（按引擎给两份），不许在运行时拼字符串猜引擎。
package reportset

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nextorder--git/core/response"
)

// Engine 是 SQL 方言名。取值来自 gorm 的 Dialector().Name()。
// mariadb 在 Go 侧走 mysql 驱动，Dialector 名字也是 mysql，因此不需要单独的引擎常量
// （本仓库也没有 migrations/business/mariadb，core/migrate 的 EngineDir 会回退 mysql）。
type Engine string

const (
	EngineMySQL    Engine = "mysql"
	EnginePostgres Engine = "postgres"
)

// EngineOf 把方言名/配置值归一成 Engine。
// 认不出来的按 mysql 处理：注册表只有这两份表达式，宁可走默认分支也不要在报表里引入第三种方言。
// 但「认不出来」必须是真认不出来 —— 同一个引擎的常见别名要一起吃下，
// 否则 config 里写 postgresql 就会拿到 mysql 的 DATE_FORMAT，报表静默算错日期分桶。
func EngineOf(dialectorName string) Engine {
	switch strings.ToLower(strings.TrimSpace(dialectorName)) {
	case "postgres", "postgresql", "pg", "gormpostgres":
		return EnginePostgres
	default:
		return EngineMySQL
	}
}

// Expr 给出一个 SQL 片段（聚合表达式 / 分桶表达式 / 计算列）。
// 参数只可能是 Engine 常量，实现里不许读任何请求数据。
type Expr func(Engine) string

// Kind 决定过滤值如何做类型转换（值永远走占位符，转换只是为了把「12abc」这种脏输入挡在查询之前）。
type Kind string

const (
	KindInt    Kind = "int"    // 雪花 ID / 整数列（只做等值与集合匹配）
	KindNum    Kind = "num"    // 数值列（金额分、数量 1e-3）：支持区间比较
	KindText   Kind = "text"   // 字符串列（精确匹配）
	KindCode   Kind = "code"   // 编码类字符串（字典值 / 期间 / 方向）
	KindDate   Kind = "date"   // 日期或日期时间，接受 2006-01-02、'2006-01-02 15:04:05'、RFC3339
	KindBucket Kind = "bucket" // 分桶表达式产出的文本（只作为维度出现，不作为过滤列）
)

// Unit 是度量的量纲，前端据此换算显示；后端不做任何浮点换算。
const (
	UnitCent   = "cent"   // 分（1e-2 元）
	UnitMilli  = "milli"  // 1e-3 数量
	UnitMicro  = "micro"  // 1e-4 元单价
	UnitCount  = "count"  // 计数（单数 / 行数）
	UnitInt    = "int"    // 无量纲整数
	UnitBucket = "bucket" // 分桶文本
)

// LookupKinds 是能把裸 ID 解析成名称的种类。种类写死在这里：
// 注册表不能凭空造一个种类，那等于让报表去猜一张没登记的表。
var LookupKinds = map[string]bool{
	"partner": true, "warehouse": true, "goods": true, "user": true, "dept": true, "batch": true,
}

// 标识符白名单：注册时自检，防止有人把不可信字符串写进注册表。
var (
	aliasRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	qrefRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}\.[a-z][a-z0-9_]{0,63}$`)
	tableRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// Join 描述一张被连接的表。On 是注册代码里的字面量（含租户相等条件，跨租户连不上）。
type Join struct {
	Table string
	Alias string
	On    string
	// Left=true 用 LEFT JOIN（主单没有明细也要出一行）；false 用 INNER JOIN（只统计有明细的）。
	Left bool
}

// Dim 是一个维度：请求里的注册名 -> 一个安全列引用或按引擎给出的表达式。
type Dim struct {
	Name  string // 请求里用的注册名（唯一标识符，不入库不进 SQL）
	Ref   string // 已限定表名的列引用，如 "biz_sales.customer_id"；Expr 为空时用它
	Expr  Expr   // 可选：日期分桶、账龄分档等表达式
	Alias string // 输出列名（小写下划线，两引擎一致）
	Label string // 展示名（前端 i18n key）
	// Lookup 是名称解析种类（partner/warehouse/goods/user/dept/batch）。
	// 由调用方用它把裸雪花 ID 换成名字，别让前端拿 id 去猜。
	Lookup string
	// Dict 是字典编码（如 biz_doc_status）：值本身就是编码，前端用 DictTag 出中文标签。
	Dict string
	Kind Kind
}

// selectSQL 返回该维度在 SQL 里的表达式。
func (d Dim) selectSQL(e Engine) string {
	if d.Expr != nil {
		return d.Expr(e)
	}
	return d.Ref
}

// Metric 是一个度量：注册名 -> 聚合表达式（整数运算）。
type Metric struct {
	Name  string
	Expr  Expr
	Alias string
	Label string
	Unit  string
}

// Filter 是一个可过滤列：注册名 -> 安全列引用 + 值类型。
// 操作符不在注册项里枚举，而是全局白名单（见 ops 表），这样注册表不会各写一套操作符。
type Filter struct {
	Name  string
	Ref   string
	Kind  Kind
	Label string
}

// Dataset 是一个报表数据集。OwnerCol / DeptCol 给调用方做数据范围裁剪用（带表名前缀）。
// 两者为空表示这张表没有单据归属列（如库存结存快照），此时 Scoped() 返回 false，
// 调用方必须把「本数据集不按操作者范围裁剪」如实告诉使用者，不许假装裁过。
type Dataset struct {
	Name       string
	Title      string
	Main       string
	Joins      []Join
	SoftDelete bool // 主表有 deleted_at（单据类都有，快照/流水表没有）
	OwnerCol   string
	DeptCol    string
	Dims       []Dim
	Metrics    []Metric
	Filters    []Filter
}

// Scoped 报告这张表是否带单据归属列，能不能按数据范围裁剪。
func (d *Dataset) Scoped() bool { return d.OwnerCol != "" }

// Dim 按注册名取维度。
func (d *Dataset) Dim(name string) (*Dim, bool) {
	for i := range d.Dims {
		if d.Dims[i].Name == name {
			return &d.Dims[i], true
		}
	}
	return nil, false
}

// Metric 按注册名取度量。
func (d *Dataset) Metric(name string) (*Metric, bool) {
	for i := range d.Metrics {
		if d.Metrics[i].Name == name {
			return &d.Metrics[i], true
		}
	}
	return nil, false
}

// Filter 按注册名取过滤列。
func (d *Dataset) Filter(name string) (*Filter, bool) {
	for i := range d.Filters {
		if d.Filters[i].Name == name {
			return &d.Filters[i], true
		}
	}
	return nil, false
}

// ---- 注册表 ----

var (
	regMu    sync.RWMutex
	registry = map[string]*Dataset{}
)

// Register 登记一个数据集。注册表的内容全是代码字面量，
// 因此自检失败（重名、非法标识符、空列）直接 panic：这是程序员的错，
// 要它在启动时就炸，而不是等到某个用户在页面上点出 500。
func Register(ds Dataset) *Dataset {
	if !tableRe.MatchString(ds.Name) {
		panic("reportset: 数据集名非法: " + ds.Name)
	}
	if !tableRe.MatchString(ds.Main) {
		panic("reportset: 主表名非法: " + ds.Main)
	}
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := registry[ds.Name]; dup {
		panic("reportset: 数据集重名: " + ds.Name)
	}

	// 两个命名空间必须分开，混用会禁掉合法配置：
	//   outAlias —— 维度和度量产出的输出列名，全局不许重复（重复了结果集里会出现两列同名）；
	//   注册名   —— 用户在选择器里引用的名字，只要求同类内不重复。
	// 过滤列是「输入」，它不产出列，所以绝不能占输出列的名字空间：
	// 「按 period 分组 + 按 period 过滤」是最常见的用法，若按同一个 seen 判重就会在 init 里 panic，
	// 而 init panic 等于整个服务器启动即崩（不只是这个模块不可用）。
	outAlias := map[string]bool{}
	names := map[string]map[string]bool{"维度": {}, "度量": {}, "过滤列": {}}
	check := func(kind, name, ref, alias string, producesColumn bool) {
		if name == "" || !aliasRe.MatchString(name) {
			panic(fmt.Sprintf("reportset: %s 注册名非法: %q", kind, name))
		}
		if !aliasRe.MatchString(alias) {
			panic(fmt.Sprintf("reportset: %s %s 的输出列名非法: %q", kind, name, alias))
		}
		if ref != "" && !qrefRe.MatchString(ref) {
			panic(fmt.Sprintf("reportset: %s %s 的列引用非法: %q", kind, name, ref))
		}
		if producesColumn {
			if outAlias[alias] {
				panic(fmt.Sprintf("reportset: %s %s 的输出列名与其它注册项重复: %q", kind, name, alias))
			}
			outAlias[alias] = true
		}
		if names[kind][name] {
			panic(fmt.Sprintf("reportset: %s 注册名重复: %q", kind, name))
		}
		names[kind][name] = true
	}
	for _, j := range ds.Joins {
		if !tableRe.MatchString(j.Table) || !aliasRe.MatchString(j.Alias) || strings.TrimSpace(j.On) == "" {
			panic("reportset: 非法 JOIN 定义: " + j.Table)
		}
		if j.Alias == "join" || names["维度"][j.Alias] {
			panic("reportset: JOIN 别名与注册名撞车: " + j.Alias)
		}
		if outAlias["join:"+j.Alias] {
			panic("reportset: JOIN 别名重复: " + j.Alias)
		}
		outAlias["join:"+j.Alias] = true
	}
	for _, d := range ds.Dims {
		if d.Expr == nil && d.Ref == "" {
			panic("reportset: 维度既没有列引用也没有表达式: " + d.Name)
		}
		if d.Lookup != "" && !LookupKinds[d.Lookup] {
			panic("reportset: 维度名称解析种类未登记: " + d.Lookup)
		}
		if d.Dict != "" && !aliasRe.MatchString(d.Dict) {
			panic("reportset: 维度的字典编码非法: " + d.Dict)
		}
		check("维度", d.Name, d.Ref, d.Alias, true)
	}
	for _, m := range ds.Metrics {
		if m.Expr == nil {
			panic("reportset: 度量缺少表达式: " + m.Name)
		}
		if m.Unit == "" {
			panic("reportset: 度量缺少量纲: " + m.Name)
		}
		check("度量", m.Name, "", m.Alias, true)
	}
	for _, f := range ds.Filters {
		check("过滤列", f.Name, f.Ref, f.Name, false)
	}
	if ds.Dims == nil && ds.Filters == nil {
		panic("reportset: 数据集既没有维度也没有过滤列: " + ds.Name)
	}

	cp := ds
	registry[cp.Name] = &cp
	return &cp
}

// Lookup 按注册名取数据集。第二个返回值为 false 表示这个数据集根本不存在。
func Lookup(name string) (*Dataset, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	d, ok := registry[name]
	return d, ok
}

// Catalog 返回全部数据集（按注册名升序），供前端渲染可选的维度/度量/过滤列。
// 只暴露注册名、展示 key、量纲与种类，**不暴露任何列名或表达式**：
// 页面不需要知道真实列名，少一份信息就少一份可被试探的东西。
type Catalog struct {
	Name    string       `json:"name"`
	Title   string       `json:"title"`
	Scoped  bool         `json:"scoped"`
	Dims    []DimInfo    `json:"dims"`
	Metrics []MetricInfo `json:"metrics"`
	Filters []FilterInfo `json:"filters"`
}

// DimInfo 是维度的对外描述。
type DimInfo struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Kind   Kind   `json:"kind"`
	Lookup string `json:"lookup,omitempty"`
	Dict   string `json:"dict,omitempty"`
}

// MetricInfo 是度量的对外描述。
type MetricInfo struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
}

// FilterInfo 是过滤列的对外描述（含它支持的操作符，前端据此渲染控件）。
//
// Lookup / Dict 不在 Filter 注册项里再写一遍：过滤列与维度指的是同一列，
// 元数据的主人是 Dim（见 CatalogOf 里的按名/按列匹配）。
// 有了这两个字段，前端才能用 RemoteSelect / DictSelect 出下拉，
// 而不是逼使用者手敲一个 19 位雪花 ID。
type FilterInfo struct {
	Name   string   `json:"name"`
	Label  string   `json:"label"`
	Kind   Kind     `json:"kind"`
	Ops    []string `json:"ops"`
	Multi  bool     `json:"multi"`
	Lookup string   `json:"lookup,omitempty"`
	Dict   string   `json:"dict,omitempty"`
}

// CatalogOf 生成一个数据集的对外描述。
func CatalogOf(ds *Dataset) Catalog {
	c := Catalog{Name: ds.Name, Title: ds.Title, Scoped: ds.Scoped()}
	// 维度的名称解析元数据是这里唯一的主人：过滤列按注册名（其次按列引用）继承它。
	byName := make(map[string]Dim, len(ds.Dims))
	byRef := make(map[string]Dim, len(ds.Dims))
	for _, d := range ds.Dims {
		byName[d.Name] = d
		if d.Ref != "" {
			byRef[d.Ref] = d
		}
		c.Dims = append(c.Dims, DimInfo{Name: d.Name, Label: d.Label, Kind: d.Kind, Lookup: d.Lookup, Dict: d.Dict})
	}
	for _, m := range ds.Metrics {
		c.Metrics = append(c.Metrics, MetricInfo{Name: m.Name, Label: m.Label, Unit: m.Unit})
	}
	for _, f := range ds.Filters {
		info := FilterInfo{Name: f.Name, Label: f.Label, Kind: f.Kind,
			Ops: opsOf(f.Kind), Multi: f.Kind == KindInt || f.Kind == KindCode}
		if d, ok := byName[f.Name]; ok {
			info.Lookup, info.Dict = d.Lookup, d.Dict
		} else if d, ok := byRef[f.Ref]; ok {
			info.Lookup, info.Dict = d.Lookup, d.Dict
		}
		c.Filters = append(c.Filters, info)
	}
	return c
}

// Catalogs 返回全部数据集描述（按名字升序，前端下拉才稳定）。
func Catalogs() []Catalog {
	regMu.RLock()
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	regMu.RUnlock()
	sort.Strings(names)
	out := make([]Catalog, 0, len(names))
	for _, n := range names {
		d, _ := Lookup(n)
		out = append(out, CatalogOf(d))
	}
	return out
}

// ---- 查询请求与构建 ----

// Cond 是一个过滤条件。Field 与 Op 必须是注册名 / 白名单操作符；Values 只能是字符串，
// 由 Kind 决定怎么转换，转换后的值全部走占位符。
type Cond struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
}

// Query 是一次报表运行请求。
type Query struct {
	Dataset string
	GroupBy []string
	Metrics []string
	Conds   []Cond
	Limit   int
}

// Column 是结果列的元数据（前端据此渲染动态表头与图表字段）。
type Column struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Role   string `json:"role"` // dimension | metric
	Kind   Kind   `json:"kind"`
	Unit   string `json:"unit,omitempty"`
	Lookup string `json:"lookup,omitempty"`
	Dict   string `json:"dict,omitempty"`
}

// Built 是构建好的语句。DimAliases / MetricAliases 供调用方按固定顺序读结果。
type Built struct {
	SQL         string
	Args        []any
	TotalSQL    string
	TotalArgs   []any
	Columns     []Column
	DimAliases  []string
	MetricUnits map[string]string
	Limit       int
}

// 操作符白名单：请求里的 op 只能命中这张表，SQL 里的操作符来自这里的常量，不是请求文本。
type opDef struct {
	sql string
	n   int // 需要的值个数，-1 表示任意多个（>=1）
}

var opTable = map[string]opDef{
	"eq":      {sql: "=", n: 1},
	"ne":      {sql: "<>", n: 1},
	"gt":      {sql: ">", n: 1},
	"gte":     {sql: ">=", n: 1},
	"lt":      {sql: "<", n: 1},
	"lte":     {sql: "<=", n: 1},
	"between": {sql: "BETWEEN", n: 2},
	"in":      {sql: "IN", n: -1},
	"nin":     {sql: "NOT IN", n: -1},
}

// opsOf 给出某类字段允许的操作符（顺序即前端展示顺序）。
func opsOf(k Kind) []string {
	switch k {
	case KindInt, KindCode:
		return []string{"eq", "ne", "in", "nin"}
	case KindText:
		return []string{"eq", "ne", "in", "nin"}
	case KindNum:
		return []string{"gte", "lte", "between", "gt", "lt", "eq", "ne"}
	case KindDate:
		return []string{"gte", "lte", "between", "eq", "gt", "lt"}
	}
	return []string{"eq"}
}

// MaxLimit 是一次运行的行数上限。报表导出走异步任务，也不该把整张流水表拉进内存，
// 需要更多行时用维度收得更细（分桶换成按天）或加过滤条件。
const MaxLimit = 5000

// badReq 生成 400：白名单没命中就立刻到这里为止，不做任何「修正后继续」。
func badReq(format string, a ...any) error {
	return response.BadRequest("error.bad_request").WithMsg(fmt.Sprintf(format, a...))
}

// normalizeValue 按 Kind 把一个请求值转成驱动参数。转换失败即 400。
func normalizeValue(k Kind, v string) (any, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, badReq("过滤值不能为空")
	}
	switch k {
	case KindInt, KindNum:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, badReq("过滤值必须是整数：%q", v)
		}
		return n, nil
	case KindDate:
		d, err := normalizeDate(v)
		if err != nil {
			return nil, badReq("%s：%q", err.Error(), v)
		}
		// 统一成字符串写进占位符：DATE 与 DATETIME 列在两个引擎里都能吃
		// '2006-01-02' / '2006-01-02 15:04:05'，比传 time.Time 少一层时区歧义。
		return d, nil
	default: // KindText / KindCode / KindBucket
		if len(v) > 255 {
			return nil, badReq("过滤值过长：%q", v)
		}
		return v, nil
	}
}

// normalizeDate 校验并归一日期入参。
//
// 为什么不直接用 time.Parse：它对 "2026-1-2" 这类缺零的写法很宽容，
// 而报表口径要么标准要么拒绝；RFC3339 带时区的入参则必须换算成 UTC 墙上时间，
// 否则 MySQL 的 DATE 比较会拿本地时区去比，跨时区租户会筛出错一天的数。
func normalizeDate(v string) (string, error) {
	if len(v) == 10 {
		if !isDate(v) {
			return "", fmt.Errorf("日期格式应为 2006-01-02 且不能超出范围")
		}
		return v, nil
	}
	if len(v) == 19 && v[10] == ' ' {
		if !isDate(v[0:10]) || v[13] != ':' || v[16] != ':' ||
			!isDigits(v[11:13]) || !isDigits(v[14:16]) || !isDigits(v[17:19]) {
			return "", fmt.Errorf("日期时间格式应为 2006-01-02 15:04:05")
		}
		hh, mm, ss := atoi(v[11:13]), atoi(v[14:16]), atoi(v[17:19])
		if hh > 23 || mm > 59 || ss > 59 {
			return "", fmt.Errorf("时间超出范围")
		}
		return v, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return "", fmt.Errorf("日期格式不支持")
	}
	return t.UTC().Format("2006-01-02 15:04:05"), nil
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func isDate(s string) bool {
	if len(s) != 10 || !isDigits(s[0:4]) || s[4] != '-' || !isDigits(s[5:7]) || s[7] != '-' || !isDigits(s[8:10]) {
		return false
	}
	y, m, d := atoi(s[0:4]), atoi(s[5:7]), atoi(s[8:10])
	return y >= 1970 && y <= 2999 && m >= 1 && m <= 12 && d >= 1 && d <= 31
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// Build 把 Query 编译成 SQL。
//
// where / whereArgs 是调用方给的**前置裁剪条件**（租户、数据范围）：它们进 WHERE，
// 因此在聚合之前生效。顺序不能反 —— 先 SUM 再过滤等于把别人单据的金额报进合计。
func Build(ds *Dataset, eng Engine, q Query, where []string, whereArgs []any) (*Built, error) {
	if ds == nil {
		return nil, badReq("数据集未注册")
	}
	// 维度：按请求顺序去重。名字必须是注册名，改一个字母都不给过。
	dims := make([]Dim, 0, len(q.GroupBy))
	seen := map[string]bool{}
	for _, name := range q.GroupBy {
		d, ok := ds.Dim(strings.TrimSpace(name))
		if !ok {
			return nil, badReq("未注册的维度：%q（数据集 %s）", name, ds.Name)
		}
		if seen[d.Name] {
			continue
		}
		seen[d.Name] = true
		dims = append(dims, *d)
	}
	// 度量：按请求顺序去重；同名与同输出列都只保留一次。
	metrics := make([]Metric, 0, len(q.Metrics))
	usedAlias := make(map[string]bool, len(dims)+len(q.Metrics))
	for _, d := range dims {
		usedAlias[d.Alias] = true
	}
	for _, name := range q.Metrics {
		m, ok := ds.Metric(strings.TrimSpace(name))
		if !ok {
			return nil, badReq("未注册的度量：%q（数据集 %s）", name, ds.Name)
		}
		if usedAlias[m.Alias] {
			continue
		}
		usedAlias[m.Alias] = true
		metrics = append(metrics, *m)
	}
	if len(metrics) == 0 {
		return nil, badReq("至少选择一个已注册的度量")
	}

	from := ds.Main
	for _, j := range ds.Joins {
		kind := "JOIN"
		if j.Left {
			kind = "LEFT JOIN"
		}
		from += fmt.Sprintf(" %s %s AS %s ON %s", kind, j.Table, j.Alias, j.On)
	}

	conds := append([]string{}, where...)
	args := append([]any{}, whereArgs...)
	if ds.SoftDelete {
		conds = append(conds, ds.Main+".deleted_at IS NULL")
	}
	for _, c := range q.Conds {
		f, ok := ds.Filter(c.Field)
		if !ok {
			return nil, badReq("未注册的过滤列：%q（数据集 %s）", c.Field, ds.Name)
		}
		def, ok := opTable[c.Op]
		if !ok {
			return nil, badReq("不支持的操作符：%q", c.Op)
		}
		allowed := opsOf(f.Kind)
		if !contains(allowed, c.Op) {
			return nil, badReq("过滤列 %q 不支持操作符 %q", f.Name, c.Op)
		}
		if def.n >= 0 && len(c.Values) != def.n {
			return nil, badReq("操作符 %q 需要 %d 个值，收到 %d 个", c.Op, def.n, len(c.Values))
		}
		if def.n < 0 && len(c.Values) == 0 {
			return nil, badReq("操作符 %q 至少需要一个值", c.Op)
		}
		vals := make([]any, 0, len(c.Values))
		for _, raw := range c.Values {
			v, err := normalizeValue(f.Kind, raw)
			if err != nil {
				return nil, err
			}
			vals = append(vals, v)
		}
		switch c.Op {
		case "between":
			conds = append(conds, f.Ref+" BETWEEN ? AND ?")
			args = append(args, vals[0], vals[1])
		case "in", "nin":
			ph := strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",")
			conds = append(conds, fmt.Sprintf("%s %s (%s)", f.Ref, def.sql, ph))
			args = append(args, vals...)
		default:
			conds = append(conds, f.Ref+" "+def.sql+" ?")
			args = append(args, vals[0])
		}
	}

	whereSQL := ""
	if len(conds) > 0 {
		whereSQL = " WHERE " + strings.Join(conds, " AND ")
	}

	cols := make([]Column, 0, len(dims)+len(metrics))
	sel := make([]string, 0, len(dims)+len(metrics))
	group := make([]string, 0, len(dims))
	aliases := make([]string, 0, len(dims))
	units := map[string]string{}
	for _, d := range dims {
		expr := d.selectSQL(eng)
		sel = append(sel, fmt.Sprintf("%s AS %s", expr, d.Alias))
		group = append(group, expr)
		aliases = append(aliases, d.Alias)
		unit := ""
		if d.Kind == KindBucket {
			unit = UnitBucket
		}
		cols = append(cols, Column{Key: d.Alias, Label: d.Label, Role: "dimension", Kind: d.Kind, Unit: unit, Lookup: d.Lookup, Dict: d.Dict})
	}
	metricSel := make([]string, 0, len(metrics))
	for _, m := range metrics {
		expr := m.Expr(eng)
		sel = append(sel, fmt.Sprintf("%s AS %s", expr, m.Alias))
		metricSel = append(metricSel, fmt.Sprintf("COALESCE(%s, 0) AS %s", expr, m.Alias))
		units[m.Alias] = m.Unit
		cols = append(cols, Column{Key: m.Alias, Label: m.Label, Role: "metric", Kind: KindInt, Unit: m.Unit})
	}

	limit := q.Limit
	if limit <= 0 || limit > MaxLimit {
		limit = MaxLimit
	}

	// 排序：有维度按维度升序（分桶报表要的是时间序列），没有维度按第一个度量降序（Top N）。
	// ORDER BY 里只出现注册别名，不出现请求文本。
	order := " ORDER BY "
	if len(aliases) > 0 {
		order += strings.Join(aliases, " ASC, ") + " ASC"
	} else {
		order += metrics[0].Alias + " DESC"
	}

	sql := "SELECT " + strings.Join(sel, ", ") + " FROM " + from + whereSQL
	if len(group) > 0 {
		sql += " GROUP BY " + strings.Join(group, ", ")
	}
	sql += order + fmt.Sprintf(" LIMIT %d", limit)

	totalSQL := "SELECT " + strings.Join(metricSel, ", ") + " FROM " + from + whereSQL

	return &Built{
		SQL: sql, Args: args, TotalSQL: totalSQL, TotalArgs: append([]any{}, args...),
		Columns: cols, DimAliases: aliases, MetricUnits: units, Limit: limit,
	}, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ---- 引擎表达式工具 ----

// bucketFmt 把日期列按引擎格式化成文本分桶。
// MySQL 用 DATE_FORMAT，PostgreSQL 用 to_char；格式串在这里成对给出，
// 于是「同一张单在两个引擎落进同一个桶」是可核对的（见报表真库测试）。
func bucketFmt(ref string, mysqlFmt, pgFmt string) Expr {
	return func(e Engine) string {
		if e == EnginePostgres {
			return fmt.Sprintf("to_char(%s, '%s')", ref, pgFmt)
		}
		return fmt.Sprintf("DATE_FORMAT(%s, '%s')", ref, mysqlFmt)
	}
}

// MonthBucket 按自然月分桶（单据日期或时间戳列都能用）。
func MonthBucket(ref string) Expr { return bucketFmt(ref, "%Y-%m", "YYYY-MM") }

// DayBucket 按自然日分桶。
func DayBucket(ref string) Expr { return bucketFmt(ref, "%Y-%m-%d", "YYYY-MM-DD") }

// YearBucket 按自然年分桶。
func YearBucket(ref string) Expr { return bucketFmt(ref, "%Y", "YYYY") }

// intDiv 是整数除法：MySQL 的 `/` 会返回 decimal（浮点中间量的来源），必须用 DIV；
// PostgreSQL 的 `/` 作用在 bigint 上本身就是整除。
func intDiv(num string, den int64) Expr {
	return func(e Engine) string {
		if e == EnginePostgres {
			return fmt.Sprintf("(%s) / %d", num, den)
		}
		return fmt.Sprintf("(%s) DIV %d", num, den)
	}
}

// Sum 是度量的常用形状：SUM(整数列)。
func Sum(col string) Expr {
	return func(Engine) string { return "SUM(" + col + ")" }
}

// SumCase 按条件求和（出库/入库分开统计时用，条件只能是注册字面量）。
func SumCase(cond, col string) Expr {
	return func(Engine) string { return "SUM(CASE WHEN " + cond + " THEN " + col + " ELSE 0 END)" }
}

// CountDocs 统计去重单数。
func CountDocs(key string) Expr {
	return func(Engine) string { return "COUNT(DISTINCT " + key + ")" }
}

// CountRows 统计行数（key 传主键列，COUNT(key) 不计 NULL）。
func CountRows(key string) Expr {
	return func(Engine) string { return "COUNT(" + key + ")" }
}
