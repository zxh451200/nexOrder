package goods

import (
	"bytes"
	"fmt"
	"strings"

	"nextorder--git/pkg/excel"
)

// 导入模板列顺序即协议：改列顺序必须同步改 ParseImport 与说明页。
var importHeader = []string{
	"编码", "名称", "规格", "条码", "单位", "分类名称",
	"成本计价(fifo/moving_avg/month_avg/manual)", "保质期(天)", "安全库存", "状态(1/0)", "备注",
}

const importMaxRows = 5000

// 与字典 biz_cost_method 一致（字典是给人看的，这里是代码的判定集合，同步由测试盯住）。
var importCostMethods = map[string]bool{"fifo": true, "moving_avg": true, "month_avg": true, "manual": true}

// TemplateXLSX 生成导入模板：第一个 sheet 只有表头；示例与说明放在另外两个 sheet。
func TemplateXLSX() ([]byte, error) {
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	if _, err := w.NewSheet("商品", excel.SheetOptions{Header: importHeader}); err != nil {
		return nil, fmt.Errorf("goods: 建模板失败: %w", err)
	}
	demo, err := w.NewSheet("示例", excel.SheetOptions{Header: importHeader})
	if err != nil {
		return nil, fmt.Errorf("goods: 建示例页失败: %w", err)
	}
	if err := demo.WriteRow("G-001", "示例商品", "500ml", "6900000000001", "pcs", "示例分类",
		"moving_avg", 365, 10, 1, "示例行不会被导入"); err != nil {
		return nil, fmt.Errorf("goods: 写示例失败: %w", err)
	}
	note, err := w.NewSheet("填写说明", excel.SheetOptions{Header: []string{"列", "说明"}})
	if err != nil {
		return nil, fmt.Errorf("goods: 建说明页失败: %w", err)
	}
	for _, line := range [][2]string{
		{"编码", "必填，同租户内唯一；已存在则更新其它非空列"},
		{"分类名称", "可选；填了就必须是已存在且不重名的分类名称，否则该行报错"},
		{"成本计价", "fifo=先进先出，moving_avg=移动加权，month_avg=全月一次，manual=个别计价；空默认 moving_avg"},
		{"安全库存", "可带 3 位小数（数量）；空表示不预警"},
		{"状态", "1=启用，0=停用；空默认 1"},
		{"导入语义", "逐行事务：某行失败不影响其它行，错误带 Excel 行号"},
	} {
		if err := note.WriteRow(line[0], line[1]); err != nil {
			return nil, fmt.Errorf("goods: 写说明失败: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("goods: 关闭模板失败: %w", err)
	}
	return buf.Bytes(), nil
}

// ImportError / ImportResult 与往来单位导入同形，前端两处可以共用展示逻辑。
type ImportError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type ImportResult struct {
	Created int           `json:"created"`
	Updated int           `json:"updated"`
	Skipped int           `json:"skipped"`
	Errors  []ImportError `json:"errors"`
}

type importRow struct {
	row                             int
	code, name, spec, barCode, unit string
	categoryName, costMethod        string
	shelfLifeDays                   int
	safetyStockMilli                int64
	status, remark                  string
	filled                          map[string]bool
}

// ParseImport 解析并校验 xlsx：整体性问题返回 error，行级问题进 errs。
func ParseImport(data []byte) ([]importRow, []ImportError, error) {
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("文件是空的")
	}
	rows, err := excel.ReadAll(bytes.NewReader(data), int64(len(data)), excel.ReadOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("不是可读的 xlsx：%w", err)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("第一个 sheet 没有内容")
	}
	if !headerOK(rows[0]) {
		return nil, nil, fmt.Errorf("表头不匹配：请用系统提供的模板（第一行应为 %s）", strings.Join(importHeader, "、"))
	}
	if len(rows)-1 > importMaxRows {
		return nil, nil, fmt.Errorf("一次最多导入 %d 行，当前 %d 行；请拆分文件", importMaxRows, len(rows)-1)
	}

	var out []importRow
	var errs []ImportError
	seen := map[string]int{}
	for i, cells := range rows[1:] {
		line := i + 2
		r, ok := parseRow(cells)
		if !ok {
			continue
		}
		r.row = line
		if msg := validateRow(r); msg != "" {
			errs = append(errs, ImportError{Row: line, Message: msg})
			continue
		}
		if prev, dup := seen[r.code]; dup {
			errs = append(errs, ImportError{Row: line, Message: fmt.Sprintf("编码 %s 与第 %d 行重复", r.code, prev)})
			continue
		}
		seen[r.code] = line
		out = append(out, r)
	}
	return out, errs, nil
}

func headerOK(cells []string) bool {
	for i, want := range importHeader {
		got := ""
		if i < len(cells) {
			got = strings.TrimSpace(cells[i])
		}
		if got != want {
			return false
		}
	}
	return true
}

func cellAt(cells []string, i int) string {
	if i < len(cells) {
		return strings.TrimSpace(cells[i])
	}
	return ""
}

func parseRow(cells []string) (importRow, bool) {
	vals := make([]string, len(importHeader))
	for i := range importHeader {
		vals[i] = cellAt(cells, i)
	}
	r := importRow{filled: map[string]bool{}}
	for i, v := range vals {
		if v != "" {
			r.filled[importHeader[i]] = true
		}
	}
	if len(r.filled) == 0 {
		return r, false
	}
	r.code, r.name, r.spec, r.barCode, r.unit = vals[0], vals[1], vals[2], vals[3], vals[4]
	r.categoryName = vals[5]
	r.costMethod = strings.ToLower(vals[6])
	if vals[7] != "" {
		r.shelfLifeDays = parseNonNegInt(vals[7])
	} else {
		r.shelfLifeDays = 0
	}
	if vals[8] != "" {
		if v, ok := parseMilli(vals[8]); ok {
			r.safetyStockMilli = v
		} else {
			r.safetyStockMilli = -1
		}
	}
	r.status = vals[9]
	if r.status == "" {
		r.status = "1"
	}
	r.remark = vals[10]
	return r, true
}

func parseNonNegInt(s string) int {
	n := 0
	for _, ru := range s {
		if ru < '0' || ru > '9' {
			return -1
		}
		n = n*10 + int(ru-'0')
		if n > 36500 {
			return -1
		}
	}
	return n
}

// parseMilli 把「1.234」这类数量文本转成 1e-3 整数；最多 3 位小数，多于 3 位直接判错
// （导入批处理不做静默舍入，免得「导进去的数量和表格里看到的不一样」）。
func parseMilli(s string) (int64, bool) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	}
	intPart, frac := s, ""
	if i := strings.Index(s, "."); i >= 0 {
		intPart, frac = s[:i], s[i+1:]
	}
	if len(frac) > 3 {
		return 0, false
	}
	if intPart == "" {
		intPart = "0"
	}
	var whole int64
	for _, ru := range intPart {
		if ru < '0' || ru > '9' {
			return 0, false
		}
		whole = whole*10 + int64(ru-'0')
		if whole > 1e15 {
			return 0, false
		}
	}
	for len(frac) < 3 {
		frac += "0"
	}
	var f int64
	for _, ru := range frac {
		if ru < '0' || ru > '9' {
			return 0, false
		}
		f = f*10 + int64(ru-'0')
	}
	v := whole*1000 + f
	if neg {
		v = -v
	}
	return v, true
}

func validateRow(r importRow) string {
	if r.code == "" {
		return "编码不能为空"
	}
	if len(r.code) > 255 {
		return "编码超过 255 个字符"
	}
	if r.costMethod != "" && !importCostMethods[r.costMethod] {
		return "成本计价应为 fifo / moving_avg / month_avg / manual，当前为 " + r.costMethod
	}
	if r.shelfLifeDays < 0 {
		return "保质期必须是非负整数（不超过 36500 天）"
	}
	if r.safetyStockMilli < 0 {
		return "安全库存必须是非负数（最多 3 位小数）"
	}
	if r.status != "0" && r.status != "1" {
		return "状态应为 1 或 0，当前为 " + r.status
	}
	return ""
}
