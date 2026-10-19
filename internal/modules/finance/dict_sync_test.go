package finance

import (
	"sort"
	"testing"

	"nextorder--git/internal/modules/bizdict"
)

// 本包有三张「出厂取值」表：往来方向、收付方式、核销类型。
// 同一个取值在字典里还有第二份（前端下拉读它），两边分叉时编译与测试都不会响，
// 只会在线上变成「下拉选得到、后端说取值非法」。这几条测试就是把两边焊在一起。

func dictValues(t *testing.T, code string) []string {
	t.Helper()
	v := bizdict.Values(code)
	if len(v) == 0 {
		t.Fatalf("字典 %s 没有取值（组名写错或被删了）", code)
	}
	sort.Strings(v)
	return v
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDirectionValuesMatchDict(t *testing.T) {
	if got, want := keys(directions), dictValues(t, "biz_finance_direction"); !sameSet(got, want) {
		t.Errorf("往来方向分叉：本包=%v，字典 biz_finance_direction=%v", got, want)
	}
	// 负面靶子：账龄/对账单靠这四个方向归侧，多一个少一个都会让某一侧静默漏单
	for _, d := range []string{"receivable", "payable", "advance_recv", "advance_pay"} {
		if !directions[d] {
			t.Errorf("方向 %s 不在判定集合里", d)
		}
	}
}

// 归侧与符号的不变式：四个方向正好被 recv/pay 两侧覆盖一次，预收/预付是反向占用。
// familyOf / agingSign / billDelta / payDelta 与账龄 SQL 里的 CASE 都读同一组常量，
// 一旦有人把某个方向挪错侧，下面的断言会立刻指出「同一笔往来在两张表里符号相反」。
func TestDirectionFamiliesAndSigns(t *testing.T) {
	all := dictValues(t, "biz_finance_direction")
	seen := map[string]int{}
	for _, d := range append(append([]string{}, recvFamily...), payFamily...) {
		seen[d]++
	}
	for _, d := range all {
		if seen[d] != 1 {
			t.Errorf("方向 %q 出现在 %d 个族里（必须正好 1 个）：recv=%v pay=%v", d, seen[d], recvFamily, payFamily)
		}
	}
	if len(advanceDirections) != 2 {
		t.Errorf("反向占用应有两个方向，当前 %v", advanceDirections)
	}
	for _, d := range advanceDirections {
		if !isAdvance(d) {
			t.Errorf("%s 在 advanceDirections 里却判定为非反向", d)
		}
		if agingSign(d) != -1 {
			t.Errorf("%s 的账龄符号应为 -1，实际 %d", d, agingSign(d))
		}
		if billDelta(d, 100) != -100 {
			t.Errorf("%s 的账单增量应为 -100，实际 %d", d, billDelta(d, 100))
		}
		if payDelta(d, 100) != 100 {
			t.Errorf("%s 的收付款增量应为 +100，实际 %d", d, payDelta(d, 100))
		}
	}
	for _, d := range []string{dirReceivable, dirPayable} {
		if isAdvance(d) {
			t.Errorf("%s 被判成反向占用", d)
		}
		if agingSign(d) != 1 || billDelta(d, 100) != 100 || payDelta(d, 100) != -100 {
			t.Errorf("%s 的符号口径不对：账龄=%d 账单=%d 收付=%d", d, agingSign(d), billDelta(d, 100), payDelta(d, 100))
		}
	}
}

func TestPayMethodValuesMatchDict(t *testing.T) {
	if got, want := keys(payMethods), dictValues(t, "biz_pay_method"); !sameSet(got, want) {
		t.Errorf("收付方式分叉：本包=%v，字典 biz_pay_method=%v", got, want)
	}
}

func TestSettleTypeRulesMatchDict(t *testing.T) {
	m := make(map[string]bool, len(settleRules))
	for k := range settleRules {
		m[k] = true
	}
	if got, want := keys(m), dictValues(t, "biz_settle_type"); !sameSet(got, want) {
		t.Errorf("核销类型分叉：本包规则表=%v，字典 biz_settle_type=%v（字典里有却没规则 = 选了就直接报错）", got, want)
	}
}
