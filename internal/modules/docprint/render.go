package docprint

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
	"github.com/signintech/gopdf"
)

// 单位：模板里的一切都是毫米（打印行业的习惯），落到 PDF 才换算成点。
const (
	mmToPt = 72.0 / 25.4
	ptToMM = 25.4 / 72.0
)

const (
	fontFamily     = "bizprint"
	fontFamilyBold = "bizprint-bold"
)

// Spec 是一次渲染需要的版式（由模板 + 纸张换算得来）。
type Spec struct {
	DocType    string
	Title      string
	PageW      float64 // mm
	PageH      float64 // mm
	Margins    Margins
	HeaderText string
	FooterText string
	Elements   []Element
	// Copies 是整份文档的打印份数（三联单 = 3）。每份都完整分页，页脚编号按份内页码。
	Copies int
}

// Renderer 用一份 TTF 渲染 PDF。字体缺失由 FontPath 在调用前拦掉，这里不再兜底。
type Renderer struct{ FontPath string }

func NewRenderer(fontPath string) *Renderer { return &Renderer{FontPath: fontPath} }

// Render 生成 PDF。明细行按可用高度分页，表头每页重复。
func (r *Renderer) Render(spec *Spec, doc *Doc) ([]byte, error) {
	meta, ok := Meta(spec.DocType)
	if !ok {
		return nil, fmt.Errorf("docprint: 单据类型 %q 不在可打印清单里", spec.DocType)
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{
		Unit:     gopdf.UnitPT,
		PageSize: gopdf.Rect{W: spec.PageW * mmToPt, H: spec.PageH * mmToPt},
	})
	if err := pdf.AddTTFFont(fontFamily, r.FontPath); err != nil {
		return nil, fmt.Errorf("docprint: 字体 %s 加载失败（gopdf 只接受 TrueType .ttf）: %w", r.FontPath, err)
	}
	// 同一份 TTF 再注册一个 Bold 样式：没有真粗体文件时，PDF 里仍会得到同一套字形，
	// 只是不加粗——比报错或丢字好，也比悄悄换成别的字族诚实。
	_ = pdf.AddTTFFontWithOption(fontFamilyBold, r.FontPath, gopdf.TtfOption{Style: gopdf.Bold})

	statics, table := splitElements(spec.Elements)
	pag := planPages(meta, spec, table, len(doc.Lines))
	copies := spec.Copies
	if copies < 1 {
		copies = 1
	}

	for copyIdx := 0; copyIdx < copies; copyIdx++ {
		for pageIdx := 0; pageIdx < pag.pages; pageIdx++ {
			pdf.AddPage()
			if err := r.drawPageHeadFoot(pdf, spec, pageIdx, pag.pages); err != nil {
				return nil, err
			}
			if copies > 1 {
				if err := r.drawCopyLabel(pdf, spec, copyIdx+1, copies); err != nil {
					return nil, err
				}
			}
			for _, e := range statics {
				if err := r.drawStatic(pdf, spec, e, doc); err != nil {
					return nil, err
				}
			}
			if table != nil {
				if err := r.drawTable(pdf, spec, meta, *table, doc, pageIdx, pag); err != nil {
					return nil, err
				}
			}
		}
	}

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("docprint: 生成 PDF 失败: %w", err)
	}
	out := buf.Bytes()
	if len(out) < 5 || string(out[:5]) != "%PDF-" {
		return nil, errors.New("docprint: 生成的内容不是 PDF（gopdf 输出异常）")
	}
	return out, nil
}

func splitElements(els []Element) ([]Element, *Element) {
	var statics []Element
	var table *Element
	for _, e := range els {
		if strings.TrimSpace(e.Format) == FmtTableRows {
			if table == nil {
				c := e
				table = &c
			}
			continue
		}
		statics = append(statics, e)
	}
	return statics, table
}

type pageInfo struct {
	pages        int
	rowsPerPage  int
	lineH        float64 // mm
	tableY       float64 // mm
	tableH       float64 // mm
	colW         []float64
	totalsRow    bool
	totalsOffset float64
}

// planPages 算出一页能放几行明细，进而决定总页数。
func planPages(meta DocMeta, spec *Spec, table *Element, totalRows int) pageInfo {
	pg := pageInfo{pages: 1, rowsPerPage: 0, lineH: 4.2}
	if table == nil {
		return pg
	}
	size := table.size()
	pg.lineH = math.Max(size*1.35*ptToMM, 3.6)
	pg.tableY = table.Y
	avail := spec.PageH - spec.Margins.Bottom - table.Y
	if table.H > 0 {
		avail = table.H
	}
	if avail < pg.lineH*2 {
		avail = pg.lineH * 2
	}
	pg.tableH = avail
	pg.rowsPerPage = int(math.Floor((avail - pg.lineH) / pg.lineH)) // 减掉表头那一行
	if pg.rowsPerPage < 1 {
		pg.rowsPerPage = 1
	}
	fields := tableFields(meta, table)
	n := len(fields)
	total := 0.0
	for _, f := range fields {
		if f.Weight > 0 {
			total += float64(f.Weight)
		}
	}
	w := table.W
	if w <= 0 {
		w = spec.PageW - spec.Margins.Left - spec.Margins.Right
	}
	if total <= 0 { // 注册表没给权重时平均分，别让列宽变成 0
		for i := 0; i < n; i++ {
			pg.colW = append(pg.colW, w/float64(n))
		}
	} else {
		for _, f := range fields {
			wt := float64(f.Weight)
			if wt <= 0 {
				wt = 1
			}
			pg.colW = append(pg.colW, w*wt/total)
		}
	}
	// 合计行只在模板自己没有大写金额元素时补，避免同一张纸上出现两遍大写金额
	pg.totalsRow = true
	for _, e := range spec.Elements {
		if strings.TrimSpace(e.Format) == FmtMoneyCN {
			pg.totalsRow = false
		}
	}
	pg.pages = pg.pageCount(totalRows)
	return pg
}

// pagedRows 决定第 pageIdx 页要画哪几行。
func (p pageInfo) rowsFor(totalRows, pageIdx int) (from, to int) {
	if p.rowsPerPage <= 0 || totalRows == 0 {
		return 0, totalRows
	}
	from = pageIdx * p.rowsPerPage
	to = int(math.Min(float64(from+p.rowsPerPage), float64(totalRows)))
	if from > totalRows {
		return totalRows, totalRows
	}
	return from, to
}

func (p pageInfo) pageCount(totalRows int) int {
	if p.rowsPerPage <= 0 || totalRows == 0 {
		return 1
	}
	n := (totalRows + p.rowsPerPage - 1) / p.rowsPerPage
	if n < 1 {
		return 1
	}
	return n
}

// setFont 选择族与字号；粗体缺文件时回落到常规字族。
func (r *Renderer) setFont(pdf *gopdf.GoPdf, size float64, bold bool) error {
	family := fontFamily
	if bold {
		family = fontFamilyBold
	}
	if err := pdf.SetFont(family, "", size); err != nil {
		if !bold {
			return err
		}
		return pdf.SetFont(fontFamily, "", size)
	}
	return nil
}

// checkGlyphs 在落笔前确认字体有这些字形。
// gopdf 的默认行为是把缺的字形换成空格（ttf_option.go 的 DefaultOnGlyphNotFoundSubstitute），
// 也就是「字没了但 PDF 照样生成」——打印件上就是凭空少字，比直接报错更糟，所以这里主动拦。
func (r *Renderer) checkGlyphs(pdf *gopdf.GoPdf, s string) error {
	var missing []rune
	seen := map[rune]bool{}
	for _, ru := range s {
		if ru == ' ' || seen[ru] {
			continue
		}
		seen[ru] = true
		ok, err := pdf.IsCurrFontContainGlyph(ru)
		if err != nil {
			return fmt.Errorf("docprint: 检查字形失败: %w", err)
		}
		if !ok {
			missing = append(missing, ru)
		}
		if len(missing) >= 8 {
			break
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("docprint: 字体 %s 缺少这些字形：%s（打印件会凭空少字）。请换一份含 CJK 的 TTF，例如 Noto Sans SC / 思源黑体，并更新 %s 或 biz.print.pdf_font",
		r.FontPath, strconv.Quote(string(missing)), EnvFont)
}

func (r *Renderer) drawPageHeadFoot(pdf *gopdf.GoPdf, spec *Spec, idx, total int) error {
	if err := r.setFont(pdf, 9, false); err != nil {
		return err
	}
	if t := strings.TrimSpace(spec.HeaderText); t != "" {
		t = strings.ReplaceAll(t, "{title}", spec.Title)
		if err := r.checkGlyphs(pdf, t); err != nil {
			return err
		}
		pdf.SetXY(spec.Margins.Left*mmToPt, math.Max(spec.Margins.Top-6, 2)*mmToPt)
		if err := pdf.Cell(&gopdf.Rect{W: (spec.PageW - spec.Margins.Left - spec.Margins.Right) * mmToPt, H: 4 * mmToPt}, t); err != nil {
			return err
		}
	}
	if t := strings.TrimSpace(spec.FooterText); t != "" {
		t = strings.ReplaceAll(t, "{page}", strconv.Itoa(idx+1))
		t = strings.ReplaceAll(t, "{pages}", strconv.Itoa(total))
		if err := r.checkGlyphs(pdf, t); err != nil {
			return err
		}
		pdf.SetXY(spec.Margins.Left*mmToPt, (spec.PageH-spec.Margins.Bottom+1)*mmToPt)
		if err := pdf.Cell(&gopdf.Rect{W: (spec.PageW - spec.Margins.Left - spec.Margins.Right) * mmToPt, H: 4 * mmToPt}, t); err != nil {
			return err
		}
	}
	return nil
}

// drawStatic 画一个非明细元素。
// drawCopyLabel 在多联单每页右上角标注「第 X 联 / 共 N 联」，存根与客户联一眼可分。
func (r *Renderer) drawCopyLabel(pdf *gopdf.GoPdf, spec *Spec, copy, total int) error {
	if err := r.setFont(pdf, 8, false); err != nil {
		return err
	}
	text := "第 " + strconv.Itoa(copy) + " 联 / 共 " + strconv.Itoa(total) + " 联"
	x := spec.PageW - spec.Margins.Right - 28
	if x < spec.Margins.Left {
		x = spec.Margins.Left
	}
	pdf.SetXY(x*mmToPt, 4*mmToPt)
	return pdf.Cell(nil, text)
}

func (r *Renderer) drawStatic(pdf *gopdf.GoPdf, spec *Spec, e Element, doc *Doc) error {
	ns, key, err := e.ref()
	if err != nil {
		return err
	}
	v, ok := doc.Pick(ns, key)
	if !ok {
		return fmt.Errorf("docprint: 元素 %q 引用了取不到的字段 %s.%s", e.Key, ns, key)
	}
	size := e.size()
	if err := r.setFont(pdf, size, e.Bold); err != nil {
		return err
	}
	w := e.W
	if w <= 0 {
		w = spec.PageW - spec.Margins.Left - spec.Margins.Right - e.X
	}

	switch strings.TrimSpace(e.Format) {
	case FmtBarcode, FmtQRCode:
		content := strings.TrimSpace(v.Text())
		if content == "" {
			return nil // 没内容就不画，也不要画一个空条码让人以为扫得出东西
		}
		return r.drawCode(pdf, e, content)
	case FmtMoneyCN:
		text := v.Text()
		if v.Kind != KindText {
			text = MoneyToCNUpper(v.Int)
		}
		return r.drawText(pdf, e, text)
	default:
		return r.drawText(pdf, e, renderValue(e.Format, v))
	}
}

// renderValue 按元素类型决定同一份数据怎么上纸。
func renderValue(format string, v Value) string {
	if v.Empty {
		return ""
	}
	switch strings.TrimSpace(format) {
	case FmtNumber:
		// 数量/金额都按数字排（右对齐在 drawText 里做），这里只保证不带单位符号
		switch v.Kind {
		case KindMoney:
			return strconv.FormatInt(v.Int, 10)
		case KindQty, KindPrice, KindRate, KindInt:
			return strconv.FormatInt(v.Int, 10)
		}
		return v.Text()
	case FmtDate:
		if !v.Time.IsZero() {
			return v.Time.Format("2006-01-02")
		}
		if s := v.Text(); s != "" {
			if t := parseDateLike(s); !t.IsZero() {
				return t.Format("2006-01-02")
			}
		}
		return v.Text()
	case FmtMoney:
		if v.Kind == KindMoney {
			return FormatMoney(v.Int)
		}
		return v.Text()
	default:
		return v.Text()
	}
}

func (r *Renderer) drawText(pdf *gopdf.GoPdf, e Element, text string) error {
	if text == "" {
		return nil
	}
	if err := r.checkGlyphs(pdf, text); err != nil {
		return err
	}
	align := gopdf.Left
	switch strings.ToLower(strings.TrimSpace(e.Align)) {
	case "center":
		align = gopdf.Center
	case "right":
		align = gopdf.Right
	}
	h := e.H
	if h <= 0 {
		h = e.size() * 1.35 * ptToMM
	}
	pdf.SetXY(e.X*mmToPt, e.Y*mmToPt)
	return pdf.CellWithOption(&gopdf.Rect{W: e.W * mmToPt, H: h * mmToPt}, text,
		gopdf.CellOption{Align: align | gopdf.Top, Border: 0, Float: gopdf.Right})
}

func (r *Renderer) drawCode(pdf *gopdf.GoPdf, e Element, content string) error {
	h := e.H
	if h <= 0 {
		h = 12
	}
	w := e.W
	if w <= 0 {
		w = 45
	}
	var img image.Image
	var err error
	if strings.TrimSpace(e.Format) == FmtQRCode {
		var bc barcode.Barcode
		bc, err = qr.Encode(content, qr.M, qr.Auto)
		if err != nil {
			return fmt.Errorf("docprint: 二维码生成失败（%q）: %w", e.Key, err)
		}
		bc, err = barcode.Scale(bc, int(w*mmToPt*2), int(h*mmToPt*2))
		if err != nil {
			return fmt.Errorf("docprint: 二维码缩放失败: %w", err)
		}
		img = bc
	} else {
		// Code128 只吃 ASCII；中文单号之类的内容直接报错，而不是印一个扫不出来的图案
		for _, ru := range content {
			if ru > 126 {
				return fmt.Errorf("docprint: 条码 %q 的内容含非 ASCII 字符 %s，Code128 无法编码。请改用二维码或商品条码字段", e.Key, strconv.QuoteRune(ru))
			}
		}
		var bc barcode.Barcode
		bc, err = code128.Encode(content)
		if err != nil {
			return fmt.Errorf("docprint: 条码生成失败（%q）: %w", e.Key, err)
		}
		bc, err = barcode.Scale(bc, int(w*mmToPt*2), int(h*mmToPt*2))
		if err != nil {
			return fmt.Errorf("docprint: 条码缩放失败: %w", err)
		}
		img = bc
	}
	// boombuler/barcode 产出的是 16-bit 灰度图，gopdf 内嵌 PNG 编码器只支持 8-bit，
	// 直接 ImageFrom 会报 "16-bit depth not supported"（条码模板整页都出不来）。
	// 先落到 RGBA（8-bit/通道）再交给 gopdf，黑白图案不需要抗锯齿。
	bounds := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, bounds.Min, draw.Src)
	return pdf.ImageFrom(rgba, e.X*mmToPt, e.Y*mmToPt, &gopdf.Rect{W: w * mmToPt, H: h * mmToPt})
}

// drawTable 画一页明细：表头 + 本页行；合计行只在最后一页出现。
// 表头每页重复是硬要求：跨页的纸质单据在下一页看不到列名就没法核对。
func (r *Renderer) drawTable(pdf *gopdf.GoPdf, spec *Spec, meta DocMeta, e Element, doc *Doc, pageIdx int, pg pageInfo) error {
	size := e.size()
	fields := tableFields(meta, &e)
	if len(fields) == 0 {
		return nil
	}
	pdf.SetLineWidth(0.4)

	// 表头（每页都画）
	if err := r.setFont(pdf, size, true); err != nil {
		return err
	}
	var all strings.Builder
	for _, f := range fields {
		all.WriteString(f.Label)
	}
	if err := r.checkGlyphs(pdf, all.String()); err != nil {
		return err
	}
	y := pg.tableY
	x := e.X
	for i, f := range fields {
		cw := pg.colW[i]
		pdf.RectFromUpperLeftWithStyle(x*mmToPt, y*mmToPt, cw*mmToPt, pg.lineH*mmToPt, "D")
		cell := Element{Key: f.Key, X: x, Y: y, W: cw, H: pg.lineH, FontSize: size, Bold: true, Align: alignOf(f.Kind)}
		if err := r.drawText(pdf, cell, fitText(f.Label, cw, size)); err != nil {
			return err
		}
		x += cw
	}
	y += pg.lineH

	// 数据行
	if err := r.setFont(pdf, size, false); err != nil {
		return err
	}
	from, to := pg.rowsFor(len(doc.Lines), pageIdx)
	for _, row := range doc.Lines[from:to] {
		x = e.X
		for i, f := range fields {
			cw := pg.colW[i]
			pdf.RectFromUpperLeftWithStyle(x*mmToPt, y*mmToPt, cw*mmToPt, pg.lineH*mmToPt, "D")
			cell := Element{Key: f.Key, X: x, Y: y, W: cw, H: pg.lineH, FontSize: size, Align: alignOf(f.Kind)}
			if err := r.drawText(pdf, cell, fitText(renderValue(FmtText, row[f.Key]), cw, size)); err != nil {
				return err
			}
			x += cw
		}
		y += pg.lineH
	}

	if !pg.totalsRow || pageIdx != pg.pages-1 {
		return nil
	}
	// 合计行：数量、金额（元）与人民币大写一起印出来，纸质单据上两者必须同时可见
	qty := doc.Agg["lines_qty"]
	amt := doc.Agg["lines_amount"]
	upper := MoneyToCNUpper(amt.Int)
	line := fmt.Sprintf("合计　数量 %s　金额 %s 元　（大写：%s）", qty.Text(), amt.Text(), upper)
	if err := r.setFont(pdf, size, true); err != nil {
		return err
	}
	if err := r.checkGlyphs(pdf, line); err != nil {
		return err
	}
	// 合计行挤在最后一行下面；纸面不够时不再翻页，直接放在版心底部上方
	lineY := y
	if lineY+pg.lineH > spec.PageH-spec.Margins.Bottom {
		lineY = spec.PageH - spec.Margins.Bottom - pg.lineH
	}
	cell := Element{Key: "totals", X: e.X, Y: lineY, W: e.W, H: pg.lineH, FontSize: size, Bold: true, Align: "left"}
	return r.drawText(pdf, cell, line)
}

// alignOf 让数字类字段右对齐（人对金额是靠位对齐读的），文本左对齐。
func alignOf(k Kind) string {
	switch k {
	case KindMoney, KindQty, KindPrice, KindRate, KindInt:
		return "right"
	default:
		return "left"
	}
}

// fitText 按「CJK 一个全角、ASCII 约半个全角」估算宽度，超出列宽就截断加省略号。
// gopdf 的 Cell 不会自动换行也不会裁剪，超宽的字会压到下一列上，纸质单据直接糊掉，
// 所以宁可截断并在接口层提示「列宽不够」。
func fitText(s string, widthMM, size float64) string {
	if s == "" || widthMM <= 0 {
		return s
	}
	availPt := widthMM * mmToPt
	emPt := size
	used := 0.0
	var b strings.Builder
	for _, ru := range s {
		w := emPt * 0.55
		if ru > 0x2E7F { // CJK 与全角标点按一个全角算
			w = emPt
		}
		if used+w > availPt {
			b.WriteString("...")
			return b.String()
		}
		used += w
		b.WriteRune(ru)
	}
	return b.String()
}

// Pick 按命名空间取值。
func (d *Doc) Pick(ns, key string) (Value, bool) {
	switch ns {
	case NSMain:
		v, ok := d.Main[key]
		return v, ok
	case NSAgg:
		v, ok := d.Agg[key]
		return v, ok
	case NSLines:
		return emptyValue(), false
	}
	return emptyValue(), false
}
