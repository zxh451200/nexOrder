package docprint

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// 元素类型（写在元素的 format 字段上）。
//
// 为什么用 format 而不是再加一个 type 字段：biz_print_template.elements 的结构已冻结
// （key/x/y/w/h/font_size/bold/align/format/source），加字段要改迁移，而迁移只增不改。
// format 既是渲染分支也是数据格式，取「money」时两者本来就是同一件事。
const (
	FmtText      = "text"
	FmtNumber    = "number"
	FmtDate      = "date"
	FmtMoney     = "money"
	FmtMoneyCN   = "money_cn_upper"
	FmtBarcode   = "barcode"
	FmtQRCode    = "qrcode"
	FmtTableRows = "table_rows"
)

// source 命名空间。
const (
	NSMain  = "main"
	NSLines = "lines"
	NSAgg   = "agg"
)

// 页面与元素的取值边界。数字不是审美，是「别把渲染器打死」：
// 一张 A4 上塞一万个元素、字体写 5000pt，都会让 PDF 变成几十 MB 的砖。
const (
	maxElements     = 200
	minFontSize     = 4.0
	maxFontSize     = 100.0
	defaultFontSize = 10.5
	maxSourceLen    = 120
)

// Element 是模板里的一个打印元素，坐标与尺寸单位都是毫米（mm），原点左上角。
//
// table_rows 的 source 有两种写法：
//   - "lines.<任意字段>"：兼容旧模板，打印注册表里的全部明细列；
//   - "line_no,goods_name,sku_spec,uom,qty,unit_price,amount"：只打印列出的列（按此顺序），
//     列名必须是明细注册表里的 key。A4 上十几列会被挤成一字宽，模板应显式挑列。
type Element struct {
	Key      string  `json:"key"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	FontSize float64 `json:"font_size"`
	Bold     bool    `json:"bold"`
	Align    string  `json:"align"`
	Format   string  `json:"format"`
	Source   string  `json:"source"`
}

func (e Element) size() float64 {
	if e.FontSize <= 0 {
		return defaultFontSize
	}
	return e.FontSize
}

// Namespace/Field 拆开 "main.code" 这种引用。
func (e Element) ref() (ns, key string, err error) {
	s := strings.TrimSpace(e.Source)
	if s == "" {
		return "", "", fmt.Errorf("元素 %q 缺 source", e.Key)
	}
	if len(s) > maxSourceLen {
		return "", "", fmt.Errorf("元素 %q 的 source 过长", e.Key)
	}
	ns, key, ok := strings.Cut(s, ".")
	if !ok || strings.Contains(key, ".") {
		return "", "", fmt.Errorf("元素 %q 的 source %q 要写成 main.<字段> / lines.<字段> / agg.<字段>", e.Key, s)
	}
	ns = strings.ToLower(strings.TrimSpace(ns))
	key = strings.TrimSpace(key)
	switch ns {
	case NSMain, NSLines, NSAgg:
	default:
		return "", "", fmt.Errorf("元素 %q 的命名空间 %q 不存在（只有 main / lines / agg）", e.Key, ns)
	}
	return ns, key, nil
}

// ParseElements 解析模板的 elements 列（数组 JSON）。空文本 = 没有元素，不是错误。
func ParseElements(text string) ([]Element, error) {
	t := strings.TrimSpace(text)
	if t == "" || t == "null" {
		return nil, nil
	}
	var els []Element
	if err := json.Unmarshal([]byte(t), &els); err != nil {
		return nil, fmt.Errorf("elements 不是合法的数组 JSON: %w", err)
	}
	return els, nil
}

// PageSize 返回纸张尺寸（mm）。支持标准纸与「宽x高」自定义（条码标签用，如 100x60）。
// 未知名字按 A4 处理，别因为一个拼写错误让打印整单失败。
func PageSize(size, orientation string) (w, h float64) {
	var lw, lh float64
	switch strings.ToUpper(strings.TrimSpace(size)) {
	case "A3":
		lw, lh = 297, 420
	case "A5":
		lw, lh = 148, 210
	case "LETTER":
		lw, lh = 215.9, 279.4
	case "A4", "":
		lw, lh = 210, 297
	default:
		if cw, ch, ok := customPageSize(size); ok {
			lw, lh = cw, ch
		} else {
			lw, lh = 210, 297
		}
	}
	if strings.EqualFold(strings.TrimSpace(orientation), "landscape") {
		return lh, lw
	}
	return lw, lh
}

// customPageSize 解析「宽x高」（毫米，20~1000），大小写 x 与全角 × 都接受。
func customPageSize(size string) (w, h float64, ok bool) {
	s := strings.ToLower(strings.TrimSpace(size))
	s = strings.ReplaceAll(s, "×", "x")
	parts := strings.Split(s, "x")
	if len(parts) != 2 {
		return 0, 0, false
	}
	cw, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	ch, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil || cw < 20 || ch < 20 || cw > 1000 || ch > 1000 {
		return 0, 0, false
	}
	return cw, ch, true
}

// ValidateElements 校验元素清单：数量、坐标落在版心内、类型与引用可解析。
// meta 是该模板 doc_type 的字段注册表，字段名不在注册表里就直接拒绝——
// 元素引用的 key 是用户填的，这里是唯一一处能把错字段挡在渲染之前的地方。
func ValidateElements(els []Element, meta DocMeta, pageW, pageH float64, margins Margins) error {
	if len(els) > maxElements {
		return fmt.Errorf("元素数量 %d 超过上限 %d", len(els), maxElements)
	}
	tables := 0
	seen := map[string]bool{}
	for i, e := range els {
		where := fmt.Sprintf("第 %d 个元素", i+1)
		if strings.TrimSpace(e.Key) != "" {
			if seen[e.Key] {
				return fmt.Errorf("%s：key %q 重复", where, e.Key)
			}
			seen[e.Key] = true
			where = "元素 " + e.Key
		}
		f := strings.TrimSpace(e.Format)
		if f == "" {
			f = FmtText
		}
		switch f {
		case FmtText, FmtNumber, FmtDate, FmtMoney, FmtMoneyCN, FmtBarcode, FmtQRCode, FmtTableRows:
		default:
			return fmt.Errorf("%s：类型 %q 不支持（可用 %s）", where, f, strings.Join(FormatNames(), " / "))
		}
		switch strings.ToLower(strings.TrimSpace(e.Align)) {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("%s：对齐方式 %q 不支持", where, e.Align)
		}
		if e.FontSize != 0 && (e.FontSize < minFontSize || e.FontSize > maxFontSize) {
			return fmt.Errorf("%s：字号 %v 超出 %v~%v", where, e.FontSize, minFontSize, maxFontSize)
		}
		if math.IsNaN(e.X) || math.IsNaN(e.Y) || math.IsNaN(e.W) || math.IsNaN(e.H) ||
			math.IsInf(e.X, 0) || math.IsInf(e.Y, 0) || math.IsInf(e.W, 0) || math.IsInf(e.H, 0) {
			return fmt.Errorf("%s：坐标必须是有限数值", where)
		}
		if e.X < 0 || e.Y < 0 {
			return fmt.Errorf("%s：x/y 不能为负（原点左上角，单位 mm）", where)
		}
		if f == FmtTableRows {
			if meta.Lines == nil {
				return fmt.Errorf("%s：%s 没有明细行，不能用 table_rows", where, meta.DocType)
			}
			tables++
			if e.W <= 0 || e.H <= 0 {
				return fmt.Errorf("%s：明细表必须给宽和高（mm）", where)
			}
			if err := validateTableSource(e.Source, meta); err != nil {
				return fmt.Errorf("%s：%w", where, err)
			}
		} else {
			if e.W < 0 || e.H < 0 {
				return fmt.Errorf("%s：宽高不能为负", where)
			}
			ns, key, err := e.ref()
			if err != nil {
				return err
			}
			if !meta.HasField(ns, key) {
				return fmt.Errorf("%s：字段 %s.%s 不在 %s 的可打印字段里", where, ns, key, meta.DocType)
			}
			if ns == NSLines && f != FmtTableRows {
				return fmt.Errorf("%s：lines.* 只能由 table_rows 使用（明细是多行的，静态元素放哪一行都得猜）", where)
			}
			if e.X+e.W > pageW+0.01 || e.Y > pageH {
				return fmt.Errorf("%s：元素落在纸外（纸宽 %vmm，x+w=%v）", where, pageW, e.X+e.W)
			}
		}
	}
	if tables > 1 {
		return fmt.Errorf("一张单据只能有一个明细表元素，当前 %d 个", tables)
	}
	return nil
}

// validateTableSource 校验 table_rows 的列来源：旧写法 lines.* 走命名空间校验；
// 新写法是逗号分隔的明细字段 key，每个都必须在注册表里。
func validateTableSource(source string, meta DocMeta) error {
	src := strings.TrimSpace(source)
	if src == "" {
		return fmt.Errorf("table_rows 缺 source（用 lines.<字段> 打印全部列，或逗号分隔列出要打印的列）")
	}
	if strings.Contains(src, ".") {
		ns, _, err := Element{Source: src}.ref()
		if err != nil {
			return err
		}
		if ns != NSLines && ns != NSAgg {
			return fmt.Errorf("table_rows 的 source 用 lines.* 或字段列表（当前 %q）", source)
		}
		return nil
	}
	seen := map[string]bool{}
	for _, k := range strings.Split(src, ",") {
		key := strings.TrimSpace(k)
		if key == "" {
			return fmt.Errorf("table_rows 的列列表里有空项")
		}
		if seen[key] {
			return fmt.Errorf("table_rows 的列 %q 重复", key)
		}
		seen[key] = true
		if !meta.HasField(NSLines, key) {
			return fmt.Errorf("table_rows 的列 %q 不在 %s 的明细字段里", key, meta.DocType)
		}
	}
	return nil
}

// tableFields 返回 table_rows 实际要打印的列。
func tableFields(meta DocMeta, e *Element) []Field {
	if e == nil || meta.Lines == nil {
		return nil
	}
	src := strings.TrimSpace(e.Source)
	if src == "" || strings.Contains(src, ".") {
		return meta.Lines.Fields
	}
	out := make([]Field, 0, len(meta.Lines.Fields))
	for _, k := range strings.Split(src, ",") {
		key := strings.TrimSpace(k)
		for _, f := range meta.Lines.Fields {
			if f.Key == key {
				out = append(out, f)
				break
			}
		}
	}
	if len(out) == 0 {
		return meta.Lines.Fields
	}
	return out
}

// FormatNames 是支持的元素类型清单（给接口与设计器）。
func FormatNames() []string {
	return []string{FmtText, FmtNumber, FmtDate, FmtMoney, FmtMoneyCN, FmtBarcode, FmtQRCode, FmtTableRows}
}

// HasField 判断 ns.key 是否在注册表里。
func (m DocMeta) HasField(ns, key string) bool {
	for _, f := range m.Fields {
		if f.Namespace == ns && f.Key == key {
			return true
		}
	}
	return false
}

// Margins 是页边距（mm）。
type Margins struct{ Top, Bottom, Left, Right float64 }

func (m Margins) clamp(pageW, pageH float64) Margins {
	fix := func(v, max float64) float64 {
		switch {
		case v < 0:
			return 0
		case v > max/2:
			return max / 2
		}
		return v
	}
	return Margins{Top: fix(m.Top, pageH), Bottom: fix(m.Bottom, pageH), Left: fix(m.Left, pageW), Right: fix(m.Right, pageW)}
}
