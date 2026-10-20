package partner

import (
	"bytes"
	"fmt"
	"strings"

	"nextorder--git/pkg/excel"
)

// 导入模板的列顺序即协议：改列顺序等于改接口，必须同步改 ParseImport 与说明页。
var importHeader = []string{
	"编码", "名称", "角色(customer/supplier/both)", "联系人", "电话",
	"税号", "统一社会信用代码", "账期(天)", "状态(1/0)",
}

const importMaxRows = 5000

// TemplateXLSX 生成导入模板：第一页是表头 + 填法说明，第二页给出一行示例。
// 示例行放在单独 sheet，导入只读第一个 sheet——这样「示例行被误导入」不可能发生。
func TemplateXLSX() ([]byte, error) {
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	if _, err := w.NewSheet("往来单位", excel.SheetOptions{Header: importHeader}); err != nil {
		return nil, fmt.Errorf("partner: 建模板失败: %w", err)
	}
	// 示例单独放一个 sheet：导入只读第一个 sheet，示例行不可能被误导入。
	demo, err := w.NewSheet("示例", excel.SheetOptions{Header: importHeader})
	if err != nil {
		return nil, fmt.Errorf("partner: 建示例页失败: %w", err)
	}
	if err := demo.WriteRow("CUS-001", "杭州某某有限公司", "customer", "张三", "13800000000",
		"91330100XXXXXXXX", "91330100XXXXXXXX", 30, 1); err != nil {
		return nil, fmt.Errorf("partner: 写示例行失败: %w", err)
	}
	note, err := w.NewSheet("填写说明", excel.SheetOptions{Header: []string{"列", "说明"}})
	if err != nil {
		return nil, fmt.Errorf("partner: 建说明页失败: %w", err)
	}
	for _, line := range [][2]string{
		{"编码", "必填，同租户内唯一；已存在的编码会更新其它列（空单元格不覆盖原值）"},
		{"角色", "customer=客户，supplier=供应商，both=两者都是"},
		{"账期(天)", "非负整数；空表示 0"},
		{"状态", "1=启用，0=停用；空默认 1"},
		{"导入语义", "逐行处理：某一行失败不影响其它行，错误会带行号返回"},
		{"示例", "第二个 sheet「示例」里的那一行只是示范，导入时不会被读取"},
	} {
		if err := note.WriteRow(line[0], line[1]); err != nil {
			return nil, fmt.Errorf("partner: 写说明失败: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("partner: 关闭模板失败: %w", err)
	}
	return buf.Bytes(), nil
}

// ImportError 是一行的失败原因（行号与 Excel 里的真实行号一致）。
type ImportError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// ImportResult 逐行交代结果：新建 / 更新 / 跳过（整行为空）/ 失败明细。
type ImportResult struct {
	Created int           `json:"created"`
	Updated int           `json:"updated"`
	Skipped int           `json:"skipped"`
	Errors  []ImportError `json:"errors"`
}

// importRow 是一条通过格式校验、待落库的行。
type importRow struct {
	row                           int
	code, name, roles             string
	contact, phone, taxNo, credit string
	termDays                      int
	status                        string
	// filled 记录哪些单元格非空：更新已有记录时只覆盖非空列，避免空单元格把原值抹掉。
	filled map[string]bool
}

// ParseImport 解析并校验 xlsx。返回可落库的行与逐行错误；
// 只有「文件本身不可读 / 表头不对 / 超行数」这类整体性问题才返回 error。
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
	if got := rows[0]; !headerOK(got) {
		return nil, nil, fmt.Errorf("表头不匹配：请用系统提供的模板（第一行应为 %s）", strings.Join(importHeader, "、"))
	}
	if len(rows)-1 > importMaxRows {
		return nil, nil, fmt.Errorf("一次最多导入 %d 行，当前 %d 行；请拆分文件", importMaxRows, len(rows)-1)
	}

	var out []importRow
	var errs []ImportError
	seen := map[string]int{}
	for i, cells := range rows[1:] {
		line := i + 2 // Excel 行号：第 1 行是表头
		r, ok := parseRow(cells)
		if !ok {
			continue // 整行为空，跳过不报错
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
	r := importRow{filled: map[string]bool{}}
	vals := []string{
		cellAt(cells, 0), cellAt(cells, 1), cellAt(cells, 2), cellAt(cells, 3), cellAt(cells, 4),
		cellAt(cells, 5), cellAt(cells, 6), cellAt(cells, 7), cellAt(cells, 8),
	}
	for i, v := range vals {
		if v != "" {
			r.filled[importHeader[i]] = true
		}
	}
	if len(r.filled) == 0 {
		return r, false
	}
	r.code, r.name, r.roles = vals[0], vals[1], strings.ToLower(vals[2])
	r.contact, r.phone, r.taxNo, r.credit = vals[3], vals[4], vals[5], vals[6]
	if vals[7] != "" {
		r.termDays = parseNonNegInt(vals[7])
	}
	r.status = vals[8]
	if r.status == "" {
		r.status = "1"
	}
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

func validateRow(r importRow) string {
	if r.code == "" {
		return "编码不能为空"
	}
	if len(r.code) > 255 {
		return "编码超过 255 个字符"
	}
	// 空角色只对「更新已有记录」合法（空单元格表示不改）；新建时由 importOne 再拦一次。
	switch r.roles {
	case "", "customer", "supplier", "both":
	default:
		return "角色应为 customer / supplier / both，当前为 " + r.roles
	}
	if r.status != "0" && r.status != "1" {
		return "状态应为 1 或 0，当前为 " + r.status
	}
	if r.termDays < 0 {
		return "账期必须是非负整数（不超过 36500 天）"
	}
	return ""
}
