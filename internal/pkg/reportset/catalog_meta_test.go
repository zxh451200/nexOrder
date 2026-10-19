package reportset

import (
	"strings"
	"testing"
)

// idFiltersWithoutLookup 是「ID 型过滤列没有名称解析来源」的登记例外。
//
// 例外只有这一条：库存流水的「单据」列是 biz_stock_doc 的雪花 ID，
// 而 enrich 支持的解析种类（partner/warehouse/goods/user/dept/batch）里没有「库存单据」，
// 所以它只能从单据详情页复制 ID 粘进来 —— 这是有意保留的用法，不是漏配。
//
// 写成登记表而不是把断言改成「有就查、没有就算过」：新增一个没有解析来源的 ID 过滤列，
// 这个测试照样会红；而这里的某一列一旦补上了 Lookup，第二条测试会逼着把例外删掉。
var idFiltersWithoutLookup = map[string]string{
	"stock_ledger_flow.doc": "库存单据没有登记的 Lookup 种类，粘贴 ID 是有意保留的用法",
}

// 过滤列必须带着「怎么把值变成可选项」的元数据出来：ID 型过滤列存的是雪花 ID，
// 前端没有 Lookup 就只能给一个文本框，让使用者手敲 19 位数字 —— 那等于把
// 「能下拉就别输入」这条底线丢掉。
//
// 元数据的主人是维度表（Dim.Lookup / Dim.Dict）：过滤列按注册名或列引用继承，
// 这样同一列不会因为「维度写一遍、过滤列再写一遍」出现两个主人。
func TestFilterMetadataIsResolvable(t *testing.T) {
	cats := Catalogs()
	if len(cats) == 0 {
		t.Fatal("一个数据集都没有：注册表或本测试的取数方式变了，闸等于没装")
	}
	var noLookup []string
	seen := map[string]bool{}
	for _, c := range cats {
		for _, f := range c.Filters {
			if f.Kind != KindInt {
				continue
			}
			key := c.Name + "." + f.Name
			seen[key] = true
			if strings.TrimSpace(f.Lookup) != "" {
				continue
			}
			if _, ok := idFiltersWithoutLookup[key]; ok {
				continue
			}
			noLookup = append(noLookup, key)
		}
	}
	if len(noLookup) > 0 {
		t.Errorf("这些 ID 型过滤列没有名称解析来源，前端只能手输 ID（请给对应维度登记 Lookup，或像上面那样写明理由再登记例外）：\n  %s",
			strings.Join(noLookup, "\n  "))
	}
	// 例外不许过期：登记过的列现在能解析了，就该把例外删掉，而不是留着当免检牌
	for key := range idFiltersWithoutLookup {
		if !seen[key] {
			t.Errorf("例外 %s 指向的过滤列已经不存在了，请删掉这条登记", key)
			continue
		}
		ds, ok := Lookup(strings.SplitN(key, ".", 2)[0])
		if !ok {
			continue
		}
		for _, d := range ds.Dims {
			if d.Name == strings.SplitN(key, ".", 2)[1] && strings.TrimSpace(d.Lookup) != "" {
				t.Errorf("例外 %s 已经有 Lookup=%q 了，请把这条例外删掉", key, d.Lookup)
			}
		}
	}
}

// 继承必须真的发生：同名的维度与过滤列，解析元数据要一致。
// 这一条守的是「CatalogOf 里的继承逻辑」被改成「过滤列自己再写一份」的情况。
func TestFilterMetadataInheritedFromDims(t *testing.T) {
	checked := 0
	for _, c := range Catalogs() {
		ds, ok := Lookup(c.Name)
		if !ok {
			t.Fatalf("目录里有数据集 %s，注册表里却查不到", c.Name)
		}
		byName := map[string]Dim{}
		for _, d := range ds.Dims {
			byName[d.Name] = d
		}
		for _, f := range c.Filters {
			d, ok := byName[f.Name]
			if !ok {
				continue
			}
			checked++
			if d.Lookup != f.Lookup || d.Dict != f.Dict {
				t.Errorf("%s.%s：维度是 (lookup=%q dict=%q)，过滤列却是 (lookup=%q dict=%q) —— 继承断了",
					c.Name, f.Name, d.Lookup, d.Dict, f.Lookup, f.Dict)
			}
		}
	}
	if checked == 0 {
		t.Fatal("一条同名继承都没比到：数据集形状变了，这个断言是空的")
	}
}
