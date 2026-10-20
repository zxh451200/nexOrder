package bizdict

import (
	"testing"

	"nextorder--git/internal/pkg/docflow"
)

// 字典 biz_doc_status 与 internal/pkg/docflow 的状态常量是同一套取值的两张脸：
// 常量驱动状态机，字典驱动前端的标签与颜色。任何一边先改，另一边不会编译失败，
// 只会在线上表现为「单据卡在一个标签是裸英文的状态里」，或者状态筛选项选不到真实存在的值。

func TestDocStatusDictMatchesDocflow(t *testing.T) {
	dict := Values("biz_doc_status")
	if len(dict) == 0 {
		t.Fatal("biz_doc_status 这一组字典不见了：所有单据状态的标签都没了")
	}
	// 靶子就是「有人往 docflow 加了状态却没往字典加」或反过来，所以两边都按集合比一遍
	if len(dict) != len(docflow.StatusAll) {
		t.Fatalf("字典 %d 项，docflow 常量 %d 项，数量不等：字典=%v 常量=%v",
			len(dict), len(docflow.StatusAll), dict, docflow.StatusAll)
	}
	inDict := map[string]bool{}
	for _, v := range dict {
		if inDict[v] {
			t.Errorf("字典里 %q 出现两次", v)
		}
		inDict[v] = true
	}
	for _, s := range docflow.StatusAll {
		if !inDict[s] {
			t.Errorf("docflow 有状态 %q，字典 biz_doc_status 没有：前端会显示裸英文", s)
		}
	}
	for _, v := range dict {
		if !docflow.StatusSet(docflow.StatusAll...)[v] {
			t.Errorf("字典有 %q，docflow 没有这个状态常量：状态机永远走不到它", v)
		}
	}
	// 生效档必须能在字典里选到：账龄/核销按这三档算，字典少了就筛不出来
	for _, s := range docflow.EffectiveStatuses {
		if !inDict[s] {
			t.Errorf("已生效状态 %q 不在字典里，按状态筛选报表会漏单", s)
		}
	}
	// 逐项按位置比：字典顺序就是前端下拉顺序（sort 由它生成），
	// 有人插到中间会让「草稿」显示在「已完成」后面
	for i := range docflow.StatusAll {
		if dict[i] != docflow.StatusAll[i] {
			t.Errorf("第 %d 项不一致：字典=%q 常量=%q（完整：字典=%v 常量=%v）",
				i, dict[i], docflow.StatusAll[i], dict, docflow.StatusAll)
			break
		}
	}
}

// 退货原因是报表分组维度，字典里必须有；质量问题是最高频的取值，缺了它报表里会显示裸编码。
func TestReturnReasonDictPresent(t *testing.T) {
	vals := Values("biz_return_reason")
	if len(vals) == 0 {
		t.Fatal("biz_return_reason 字典组缺失")
	}
	found := false
	for _, v := range vals {
		if v == "quality" {
			found = true
		}
	}
	if !found {
		t.Errorf("退货原因字典里缺少 quality，实际 %v", vals)
	}
}
