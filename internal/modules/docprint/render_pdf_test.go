package docprint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 这一组测试守的是「PDF 真的生成出来了」这件事本身：
// 解析、校验、格式化都已有单测，但它们全绿也不代表 gopdf 能把中文画进一个合法 PDF 里。
// 字体是这条链路的硬门槛（gopdf 只吃 TTF），所以用例分两种：
//   - 有字体：断言产出的字节是合法 PDF；
//   - 没字体：断言报错可读（而不是静默出方块或 panic）。

// testFont 找一份可用的中文 TTF。找不到就 skip —— skip 不等于通过，消息里写明跑法。
func testFont(t *testing.T) string {
	t.Helper()
	cands := []string{}
	if p := strings.TrimSpace(os.Getenv(EnvFont)); p != "" {
		cands = append(cands, p)
	}
	// 本机已知的一份 OFL 字体（字体文件不进仓库，见 font.go 的说明）。
	cands = append(cands, `D:\home\work\data\nexfonts\NotoSansSC-VF.ttf`)
	for _, p := range cands {
		if ok, _ := usableTTF(p); ok {
			return p
		}
	}
	t.Skipf("没有可用的中文 TTF：把 %s 指向一个 .ttf 后再跑（跳过不等于通过）", EnvFont)
	return ""
}

func billSpec() *Spec {
	return &Spec{
		DocType: "bill", Title: "往来账单", PageW: 210, PageH: 297,
		HeaderText: "NexOrder 进销存", FooterText: "内部单据，请妥善保管",
		Elements: []Element{
			{Key: "code", X: 15, Y: 40, W: 90, H: 8, Source: "main.code", FontSize: 12, Bold: true},
			{Key: "partner", X: 15, Y: 52, W: 120, H: 8, Source: "main.partner_name"},
			{Key: "amount", X: 15, Y: 64, W: 80, H: 8, Source: "main.total_amount", Format: "money"},
			{Key: "date", X: 120, Y: 52, W: 60, H: 8, Source: "main.doc_date", Format: "date"},
		},
	}
}

func billDoc() *Doc {
	return &Doc{DocType: "bill", Title: "往来账单",
		Main: map[string]Value{
			"code": textValue("BILL-2026-0001"),
			// 中文必须走真实字形：这一行是「字体没配好就会出方块」的探测器
			"partner_name": textValue("杭州测试客户有限公司"),
			"total_amount": moneyValue(56500),
			"doc_date":     dateValue(mustDate("2026-10-19")),
		}}
}

func TestRenderProducesValidPDF(t *testing.T) {
	r := NewRenderer(testFont(t))
	out, err := r.Render(billSpec(), billDoc())
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if len(out) < 1000 {
		t.Fatalf("PDF 只有 %d 字节，连一个页面对象都装不下", len(out))
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatalf("产出不是 PDF（前 16 字节=%q）", out[:min(16, len(out))])
	}
	if !bytes.Contains(out, []byte("%%EOF")) {
		t.Errorf("PDF 缺少结尾标记 %q：文件被截断了", "%%EOF")
	}
	// 嵌入字体后对象流会显著变大；这里只做一个下界，防止「字体加载被跳过、退回内置 Helvetica」。
	if len(out) < 20_000 {
		t.Errorf("PDF 只有 %d 字节，疑似没有嵌入中文字体（内置字体没有 CJK 字形）", len(out))
	}
}

// 负控制：给一个不是 TTF 的文件，必须报出可读错误（含 gopdf 的限制说明），
// 而不是 panic 或产出一份打不开的 PDF。
func TestRenderRejectsNonTTFFont(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "not-a-font.ttf")
	if err := os.WriteFile(bad, []byte("this is not a truetype font"), 0o600); err != nil {
		t.Fatalf("写临时字体失败: %v", err)
	}
	out, err := NewRenderer(bad).Render(billSpec(), billDoc())
	if err == nil {
		t.Fatalf("非 TTF 字体竟然渲染成功，产出 %d 字节", len(out))
	}
	if !strings.Contains(err.Error(), "TrueType") && !strings.Contains(err.Error(), "ttf") {
		t.Errorf("错误信息没有说明字体格式限制，排查时帮不上忙: %v", err)
	}
}

// 单据类型不在可打印清单里时必须直接拒绝：前端传错类型时不能生成一份空白的「单据」。
func TestRenderRejectsUnknownDocType(t *testing.T) {
	spec := billSpec()
	spec.DocType = "no_such_doc"
	if _, err := NewRenderer(testFont(t)).Render(spec, billDoc()); err == nil {
		t.Fatal("未知单据类型竟然渲染成功")
	}
}

func mustDate(s string) (out time.Time) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// 条码/二维码是 P7 的交付项之一：标签要能扫。这里只断言「带条码元素时仍产出合法 PDF」，
// 扫得出来靠的是 code128/QR 编码库本身（有独立单测），PDF 这一侧要证明的是绘制不报错、文件完整。
func TestRenderWithBarcodeElement(t *testing.T) {
	spec := billSpec()
	spec.Elements = append(spec.Elements,
		Element{Key: "bc", X: 15, Y: 90, W: 60, H: 15, Source: "main.code", Format: FmtBarcode},
		Element{Key: "qr", X: 120, Y: 90, W: 25, H: 25, Source: "main.code", Format: FmtQRCode},
	)
	out, err := NewRenderer(testFont(t)).Render(spec, billDoc())
	if err != nil {
		t.Fatalf("带条码渲染失败: %v", err)
	}
	if len(out) < 1000 || !bytes.HasPrefix(out, []byte("%PDF-")) || !bytes.Contains(out, []byte("%%EOF")) {
		t.Fatalf("条码 PDF 不完整：%d 字节", len(out))
	}
}

// pdfPages 数 PDF 里的页面对象：/Type /Pages 是页树，排除后才是真实页数。
func pdfPages(b []byte) int {
	return bytes.Count(b, []byte("/Type /Page")) - bytes.Count(b, []byte("/Type /Pages"))
}

// TestRenderCopiesMultipliesPages 打印份数必须真的落到 PDF 上：
// 三联单选 3 份就是 3 张纸，而不是只在日志里写 3。
func TestRenderCopiesMultipliesPages(t *testing.T) {
	r := NewRenderer(testFont(t))
	one, err := r.Render(billSpec(), billDoc())
	if err != nil {
		t.Fatalf("单份渲染失败: %v", err)
	}
	spec := billSpec()
	spec.Copies = 3
	three, err := r.Render(spec, billDoc())
	if err != nil {
		t.Fatalf("三份渲染失败: %v", err)
	}
	if got := pdfPages(one); got != 1 {
		t.Fatalf("单份账单应为 1 页，实际 %d", got)
	}
	if got := pdfPages(three); got != 3 {
		t.Fatalf("三份账单应为 3 页，实际 %d（份数没进渲染器）", got)
	}
}

// TestRenderCuratedTableColumns 明细表按 source 列出的列渲染，不再把十几列全塞进 A4。
func TestRenderCuratedTableColumns(t *testing.T) {
	spec := billSpec()
	spec.Elements = append(spec.Elements, Element{
		Key: "lines", X: 15, Y: 90, W: 180, H: 120, Format: FmtTableRows,
		Source: "line_no,goods_name,qty,unit_price,amount",
	})
	doc := billDoc()
	doc.Lines = []map[string]Value{{
		"line_no": intValue(1), "goods_name": textValue("测试商品"),
		"qty": qtyValue(2000), "unit_price": {Kind: KindPrice, Int: 500000}, "amount": moneyValue(10000),
	}}
	out, err := NewRenderer(testFont(t)).Render(spec, doc)
	if err != nil {
		t.Fatalf("按列渲染失败: %v", err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatal("产出不是 PDF")
	}
}
