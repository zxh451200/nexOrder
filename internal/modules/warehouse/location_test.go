package warehouse

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"nextorder--git/core/response"
)

// 这些用例只碰 normalizeLocationForm，不连库：字段规整、必填、长度、状态取值。

func TestNormalizeLocationFormTrimsAndDefaults(t *testing.T) {
	f, err := normalizeLocationForm(LocationForm{
		WarehouseID: 1880000000000000001,
		Code:        "  A-01-01  ",
		Name:        "  一号货架  ",
		Zone:        "  A 区 ",
		Remark:      "  靠墙  ",
	})
	if err != nil {
		t.Fatalf("合法入参不应报错: %v", err)
	}
	if f.Code != "A-01-01" || f.Name != "一号货架" || f.Zone != "A 区" || f.Remark != "靠墙" {
		t.Fatalf("首尾空白未去掉: %+v", f)
	}
	if f.Status != locationStatusOn {
		t.Fatalf("状态留空应按启用处理，实际 %q", f.Status)
	}
}

func TestNormalizeLocationFormKeepsExplicitStatus(t *testing.T) {
	for _, st := range []string{locationStatusOn, locationStatusOff} {
		f, err := normalizeLocationForm(LocationForm{WarehouseID: 1, Code: "A", Name: "库位", Status: st})
		if err != nil {
			t.Fatalf("状态 %q 应被接受: %v", st, err)
		}
		if f.Status != st {
			t.Fatalf("状态 %q 被改写成了 %q", st, f.Status)
		}
	}
}

func TestNormalizeLocationFormRejects(t *testing.T) {
	cases := []struct {
		name string
		form LocationForm
		want string
	}{
		{"缺少仓库", LocationForm{Code: "A", Name: "库位"}, "仓库"},
		{"缺少编码", LocationForm{WarehouseID: 1, Code: "  ", Name: "库位"}, "编码"},
		{"缺少名称", LocationForm{WarehouseID: 1, Code: "A", Name: "  "}, "名称"},
		{"状态非法", LocationForm{WarehouseID: 1, Code: "A", Name: "库位", Status: "2"}, "状态"},
		{"编码超长", LocationForm{WarehouseID: 1, Code: strings.Repeat("A", locationCodeMax+1), Name: "库位"}, "长度"},
		{"名称超长", LocationForm{WarehouseID: 1, Code: "A", Name: strings.Repeat("名", locationNameMax+1)}, "长度"},
		{"区域超长", LocationForm{WarehouseID: 1, Code: "A", Name: "库位", Zone: strings.Repeat("Z", locationZoneMax+1)}, "长度"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := normalizeLocationForm(tc.form)
			if err == nil {
				t.Fatalf("预期报错，实际通过")
			}
			var re *response.Error
			if !errors.As(err, &re) || re.Status != http.StatusBadRequest {
				t.Fatalf("预期 400 业务错误，实际 %#v", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误文案应包含 %q，实际 %q", tc.want, err.Error())
			}
		})
	}
}

func TestNormalizeLocationFormLengthBoundary(t *testing.T) {
	// 边界值按字符数（而非字节数）判断：120 个汉字应放行，说明列宽按字符对齐。
	f, err := normalizeLocationForm(LocationForm{
		WarehouseID: 1,
		Code:        strings.Repeat("A", locationCodeMax),
		Name:        strings.Repeat("名", locationNameMax),
		Zone:        strings.Repeat("Z", locationZoneMax),
	})
	if err != nil {
		t.Fatalf("边界长度（%d/%d/%d）应放行: %v", locationCodeMax, locationNameMax, locationZoneMax, err)
	}
	if f.WarehouseID != 1 {
		t.Fatalf("仓库 id 被改写: %v", f.WarehouseID)
	}
}
