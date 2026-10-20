package stock

import (
	"bytes"
	"fmt"
	"strings"

	"nextorder--git/pkg/excel"
)

// 期初导入的列顺序即协议：改顺序必须同步改解析与说明页。
var openingHeader = []string{"仓库编码", "商品编码", "数量", "成本单价(元)", "业务日期(YYYY-MM-DD，可空)", "备注"}

const openingMaxRows = 5000

// OpeningTemplateXLSX 生成期初建账导入模板：第一页只有表头，示例与说明另放。
func OpeningTemplateXLSX() ([]byte, error) {
	var buf bytes.Buffer
	w := excel.NewWriter(&buf)
	if _, err := w.NewSheet("期初库存", excel.SheetOptions{Header: openingHeader}); err != nil {
		return nil, fmt.Errorf("stock: 建模板失败: %w", err)
	}
	demo, err := w.NewSheet("示例", excel.SheetOptions{Header: openingHeader})
	if err != nil {
		return nil, fmt.Errorf("stock: 建示例页失败: %w", err)
	}
	if err := demo.WriteRow("WH-001", "G-001", "10", "12.5", "2026-01-01", "示例行不会被导入"); err != nil {
		return nil, fmt.Errorf("stock: 写示例失败: %w", err)
	}
	note, err := w.NewSheet("填写说明", excel.SheetOptions{Header: []string{"列", "说明"}})
	if err != nil {
		return nil, fmt.Errorf("stock: 建说明页失败: %w", err)
	}
	for _, line := range [][2]string{
		{"仓库编码/商品编码", "必须是系统里已存在的编码"},
		{"数量", "大于 0，最多 3 位小数；同一 (仓库, 商品) 只能导入一次"},
		{"成本单价(元)", "最多 4 位小数，作为期初成本层的单价"},
		{"业务日期", "可空，空则用今天；所属期间必须未结账"},
		{"导入语义", "按仓库+日期合并成一张「期初建账」单据，导入后自动提交并审核；期初只能在开账前使用"},
	} {
		if err := note.WriteRow(line[0], line[1]); err != nil {
			return nil, fmt.Errorf("stock: 写说明失败: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("stock: 关闭模板失败: %w", err)
	}
	return buf.Bytes(), nil
}

// OpeningImportError / OpeningImportDoc / OpeningImportResult 是导入的对外结果。
type OpeningImportError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type OpeningImportDoc struct {
	Code        string `json:"code"`
	WarehouseID string `json:"warehouseId"`
	Lines       int    `json:"lines"`
	Approved    bool   `json:"approved"`
}

type OpeningImportResult struct {
	Docs   []OpeningImportDoc   `json:"docs"`
	Errors []OpeningImportError `json:"errors"`
}

type openingRow struct {
	row                      int
	warehouseCode, goodsCode string
	qtyMilli, costMicro      int64
	dateStr, remark          string
}

// ParseOpeningImport 解析并校验 xlsx；行级问题进 errs，整体问题返回 error。
func ParseOpeningImport(data []byte) ([]openingRow, []OpeningImportError, error) {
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
	if !openingHeaderOK(rows[0]) {
		return nil, nil, fmt.Errorf("表头不匹配：请用系统提供的模板（第一行应为 %s）", strings.Join(openingHeader, "、"))
	}
	if len(rows)-1 > openingMaxRows {
		return nil, nil, fmt.Errorf("一次最多导入 %d 行，当前 %d 行；请拆分文件", openingMaxRows, len(rows)-1)
	}

	var out []openingRow
	var errs []OpeningImportError
	for i, cells := range rows[1:] {
		line := i + 2
		vals := make([]string, len(openingHeader))
		for j := range openingHeader {
			vals[j] = openingCell(cells, j)
		}
		if strings.Join(vals, "") == "" {
			continue
		}
		r := openingRow{row: line, warehouseCode: vals[0], goodsCode: vals[1], dateStr: vals[4], remark: vals[5]}
		qty, okQ := openingParseScaled(vals[2], 3)
		cost, okC := openingParseScaled(vals[3], 4)
		switch {
		case r.warehouseCode == "":
			errs = append(errs, OpeningImportError{Row: line, Message: "仓库编码不能为空"})
		case r.goodsCode == "":
			errs = append(errs, OpeningImportError{Row: line, Message: "商品编码不能为空"})
		case !okQ || qty <= 0:
			errs = append(errs, OpeningImportError{Row: line, Message: "数量必须是大于 0 的数字（最多 3 位小数）"})
		case !okC || cost < 0:
			errs = append(errs, OpeningImportError{Row: line, Message: "成本单价必须是非负数（最多 4 位小数）"})
		default:
			r.qtyMilli, r.costMicro = qty, cost
			out = append(out, r)
		}
	}
	return out, errs, nil
}

func openingHeaderOK(cells []string) bool {
	for i, want := range openingHeader {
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

func openingCell(cells []string, i int) string {
	if i < len(cells) {
		return strings.TrimSpace(cells[i])
	}
	return ""
}

// openingParseScaled 解析定点小数（如 12.5 → 125000），不接受符号与多余精度。
func openingParseScaled(s string, decimals int) (int64, bool) {
	if s == "" {
		return 0, false
	}
	intPart, frac := s, ""
	if i := strings.Index(s, "."); i >= 0 {
		intPart, frac = s[:i], s[i+1:]
	}
	if len(frac) > decimals {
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
	for len(frac) < decimals {
		frac += "0"
	}
	var f int64
	for _, ru := range frac {
		if ru < '0' || ru > '9' {
			return 0, false
		}
		f = f*10 + int64(ru-'0')
	}
	return whole*int64(pow10(decimals)) + f, true
}

func pow10(n int) int {
	v := 1
	for i := 0; i < n; i++ {
		v *= 10
	}
	return v
}
