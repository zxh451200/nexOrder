package docprint

import "testing"

// 分页 math 是「明细跨页、表头每页重复」这条要求的地基：
// 算少了会把行挤没（页脚盖住最后几行），算多了会印出空白页。
// 这里不渲染 PDF，只把边界钉死 —— 空表、正好整除、最后一页不滿、超出页数。

func TestPageCountBoundaries(t *testing.T) {
	p := pageInfo{rowsPerPage: 10}
	cases := []struct{ total, want int }{
		{0, 1},  // 空表也要有一页：单号/合计还得印出来
		{1, 1},  //
		{10, 1}, // 正好一页，不能多印空白页
		{11, 2}, // 多一行就要第二页
		{20, 2}, //
		{21, 3}, //
		{999, 100},
	}
	for _, c := range cases {
		if got := p.pageCount(c.total); got != c.want {
			t.Errorf("rowsPerPage=10 total=%d：页数=%d，期望 %d", c.total, got, c.want)
		}
	}
	// 没有明细表（如收付款单）或行高算不出可用行数时，永远是单页
	none := pageInfo{rowsPerPage: 0}
	for _, total := range []int{0, 1, 500} {
		if got := none.pageCount(total); got != 1 {
			t.Errorf("单页模式 total=%d：页数=%d，期望 1", total, got)
		}
	}
}

func TestRowsForAcrossPages(t *testing.T) {
	p := pageInfo{rowsPerPage: 10}
	cases := []struct{ total, page, from, to int }{
		{25, 0, 0, 10},
		{25, 1, 10, 20},
		{25, 2, 20, 25}, // 最后一页只取剩下的 5 行
		{25, 3, 25, 25}, // 越界页不能再吐出行；渲染器据此打印空白也只会是空页
		{10, 1, 10, 10},
		{0, 0, 0, 0},
	}
	for _, c := range cases {
		from, to := p.rowsFor(c.total, c.page)
		if from != c.from || to != c.to {
			t.Errorf("total=%d page=%d：得到 [%d,%d)，期望 [%d,%d)", c.total, c.page, from, to, c.from, c.to)
		}
		if to > c.total {
			t.Errorf("total=%d page=%d：to=%d 越过了总行数", c.total, c.page, to)
		}
	}
	// 单页模式：所有行都在第一页
	none := pageInfo{rowsPerPage: 0}
	if from, to := none.rowsFor(37, 0); from != 0 || to != 37 {
		t.Errorf("单页模式：得到 [%d,%d)，期望 [0,37)", from, to)
	}
	if from, to := none.rowsFor(37, 1); from != 0 || to != 37 {
		t.Errorf("单页模式第 2 页：得到 [%d,%d)，期望仍是整表 [0,37)", from, to)
	}
}
