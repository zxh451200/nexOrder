package docprint

import (
	"strings"
	"testing"
)

func salesMeta(t *testing.T) DocMeta {
	t.Helper()
	m, ok := Meta("sales_order")
	if !ok {
		t.Fatal("注册表里应当有 sales_order")
	}
	return m
}

func TestParseElements(t *testing.T) {
	els, err := ParseElements(`[{"key":"code","x":10,"y":20,"w":60,"h":6,"font_size":11,"bold":true,"align":"left","format":"text","source":"main.code"}]`)
	if err != nil {
		t.Fatalf("合法数组不该报错: %v", err)
	}
	if len(els) != 1 || els[0].Key != "code" || els[0].FontSize != 11 {
		t.Fatalf("解析结果不对: %+v", els)
	}
	if got, _ := ParseElements(""); got != nil {
		t.Error("空文本应是「没有元素」而不是空切片")
	}
	if _, err := ParseElements(`{"key":"x"}`); err == nil {
		t.Error("对象而不是数组时必须报错")
	}
}

func TestValidateElementsRejectsBadRefs(t *testing.T) {
	meta := salesMeta(t)
	pageW, pageH := 210.0, 297.0
	m := Margins{Top: 10, Bottom: 10, Left: 10, Right: 10}

	cases := []struct {
		name string
		els  []Element
		want string // 错误里必须出现的关键词
	}{
		{"未注册字段", []Element{{Key: "a", Source: "main.nope", W: 10, H: 5}}, "不在"},
		{"错误命名空间", []Element{{Key: "a", Source: "header.code", W: 10, H: 5}}, "命名空间"},
		{"缺 source", []Element{{Key: "a", W: 10, H: 5}}, "缺 source"},
		{"未知类型", []Element{{Key: "a", Source: "main.code", Format: "svg", W: 10, H: 5}}, "不支持"},
		{"明细给静态元素", []Element{{Key: "a", Source: "lines.qty", W: 10, H: 5}}, "table_rows"},
		{"超出纸面", []Element{{Key: "a", Source: "main.code", X: 150, W: 100, H: 5}}, "纸外"},
		{"负坐标", []Element{{Key: "a", Source: "main.code", X: -1, W: 10, H: 5}}, "不能为负"},
		{"字号离谱", []Element{{Key: "a", Source: "main.code", W: 10, H: 5, FontSize: 900}}, "字号"},
		{"key 重复", []Element{{Key: "a", Source: "main.code", W: 10, H: 5}, {Key: "a", Source: "main.status", W: 10, H: 5}}, "重复"},
		{"两个明细表", []Element{
			{Key: "t1", Source: "lines.qty", Format: FmtTableRows, W: 100, H: 100},
			{Key: "t2", Source: "lines.qty", Format: FmtTableRows, W: 100, H: 100},
		}, "只能有一个"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateElements(c.els, meta, pageW, pageH, m)
			if err == nil {
				t.Fatalf("应被拒绝，实得 nil（用例：%s）", c.name)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息该包含 %q，实得 %q", c.want, err.Error())
			}
		})
	}
}

func TestValidateElementsAcceptsGoodTemplate(t *testing.T) {
	meta := salesMeta(t)
	els := []Element{
		{Key: "code", Source: "main.code", X: 10, Y: 20, W: 60, H: 6, FontSize: 11},
		{Key: "amount", Source: "main.total_amount", X: 10, Y: 30, W: 60, H: 6, Format: FmtMoney},
		{Key: "upper", Source: "agg.amount_upper", X: 10, Y: 40, W: 120, H: 6, Format: FmtMoneyCN},
		{Key: "qr", Source: "main.code", X: 150, Y: 20, W: 25, H: 25, Format: FmtQRCode},
		{Key: "table", Source: "lines.qty", X: 10, Y: 60, W: 190, H: 200, Format: FmtTableRows},
	}
	if err := ValidateElements(els, meta, 210, 297, Margins{Top: 10, Bottom: 10, Left: 10, Right: 10}); err != nil {
		t.Fatalf("合法模板不该被拒: %v", err)
	}
}

func TestPaymentHasNoLines(t *testing.T) {
	m, ok := Meta("payment")
	if !ok {
		t.Fatal("payment 应在可打印清单里")
	}
	if m.Lines != nil {
		t.Fatal("biz_payment 没有明细表，注册表不该给它挂明细")
	}
	err := ValidateElements([]Element{{Key: "t", Source: "lines.qty", Format: FmtTableRows, W: 100, H: 50}},
		m, 210, 297, Margins{})
	if err == nil || !strings.Contains(err.Error(), "没有明细行") {
		t.Errorf("无明细的单据用 table_rows 应被拒，实得 %v", err)
	}
}

func TestRegistryCoversEveryPrintableDocType(t *testing.T) {
	// 字典 biz_doc_type + biz_stock_doc_type + stocktake 的取值都要能打印，
	// 少一个就是「后台选得到、打印打不出」。
	want := []string{
		"sales_order", "sales_return", "purchase_order", "purchase_return",
		"purchase_in", "sales_out", "transfer", "other_in", "other_out", "loss", "gain", "opening",
		"stocktake", "bill", "payment", "invoice", "assembly", "disassembly", "cost_adjust",
	}
	for _, dt := range want {
		if _, ok := Meta(dt); !ok {
			t.Errorf("单据类型 %s 没有注册打印数据源", dt)
		}
	}
	for _, m := range Metas() {
		if len(m.Main.Fields) == 0 {
			t.Errorf("%s 没有任何主表字段", m.DocType)
		}
		for _, f := range m.Fields {
			if strings.TrimSpace(f.Key) == "" || strings.TrimSpace(f.Label) == "" {
				t.Errorf("%s 有字段缺 key/label: %+v", m.DocType, f)
			}
		}
	}
}

// TestPageSizeCustom 自定义纸张（条码标签）按毫米解析；非法写法退回 A4，别让打印整单失败。
func TestPageSizeCustom(t *testing.T) {
	if w, h := PageSize("100x60", "portrait"); w != 100 || h != 60 {
		t.Errorf("100x60 应为 100x60mm，实际 %vx%v", w, h)
	}
	if w, h := PageSize("100×60", "portrait"); w != 100 || h != 60 {
		t.Errorf("全角 × 也应解析，实际 %vx%v", w, h)
	}
	if w, h := PageSize("100x60", "landscape"); w != 60 || h != 100 {
		t.Errorf("横向应交换宽高，实际 %vx%v", w, h)
	}
	if w, h := PageSize("bad", "portrait"); w != 210 || h != 297 {
		t.Errorf("非法纸张应退回 A4，实际 %vx%v", w, h)
	}
	if _, _, ok := customPageSize("10x10"); ok {
		t.Error("过小的自定义纸张应被拒")
	}
}

// TestTableRowsColumnSelection 明细表可按列名挑列；旧 lines.* 写法仍打印全部列。
func TestTableRowsColumnSelection(t *testing.T) {
	meta, ok := Meta("sales_order")
	if !ok {
		t.Fatal("缺少 sales_order 注册表")
	}
	curated := &Element{Format: FmtTableRows, Source: "line_no,goods_name,sku_spec,qty,amount"}
	fields := tableFields(meta, curated)
	keys := make([]string, len(fields))
	for i, f := range fields {
		keys[i] = f.Key
	}
	want := []string{"line_no", "goods_name", "sku_spec", "qty", "amount"}
	if len(keys) != len(want) {
		t.Fatalf("列数应为 %d，实际 %v", len(want), keys)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("列顺序不对: %v", keys)
		}
	}
	if got := tableFields(meta, &Element{Format: FmtTableRows, Source: "lines.amount"}); len(got) != len(meta.Lines.Fields) {
		t.Fatalf("旧写法应打印全部 %d 列，实际 %d", len(meta.Lines.Fields), len(got))
	}
	if err := validateTableSource("line_no,no_such_col", meta); err == nil {
		t.Fatal("未知列应被拒")
	}
	if err := validateTableSource("line_no,line_no", meta); err == nil {
		t.Fatal("重复列应被拒")
	}
	if err := validateTableSource("", meta); err == nil {
		t.Fatal("缺 source 应被拒")
	}
}
