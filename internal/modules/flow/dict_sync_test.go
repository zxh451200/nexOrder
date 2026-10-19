package flow

import (
	"sort"
	"testing"

	"nextorder--git/internal/modules/bizdict"
)

// 审批模块的三组出厂取值（审批方式、审批人来源、任务状态）在本包是判定集合，
// 在字典里是前端下拉的数据源。define.go 顶部写了「本包不新增取值，要新值先改 bizdict」，
// 这句话此前没有任何东西守着——现在有了。

func dictSorted(t *testing.T, code string) []string {
	t.Helper()
	v := bizdict.Values(code)
	if len(v) == 0 {
		t.Fatalf("字典 %s 没有取值（组名写错或被删了）", code)
	}
	sort.Strings(v)
	return v
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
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

func TestFlowModeValuesMatchDict(t *testing.T) {
	if got, want := mapKeys(modes), dictSorted(t, "biz_flow_mode"); !equalStrings(got, want) {
		t.Errorf("审批方式分叉：本包=%v，字典 biz_flow_mode=%v", got, want)
	}
}

func TestApproverSourceValuesMatchDict(t *testing.T) {
	if got, want := mapKeys(sources), dictSorted(t, "biz_approver_source"); !equalStrings(got, want) {
		t.Errorf("审批人来源分叉：本包=%v，字典 biz_approver_source=%v", got, want)
	}
}

func TestTaskStatusValuesMatchDict(t *testing.T) {
	held := map[string]bool{statusPending: true, statusApproved: true, statusRejected: true, statusSkipped: true}
	got, want := mapKeys(held), dictSorted(t, "biz_flow_task_status")
	if !equalStrings(got, want) {
		t.Errorf("审批任务状态分叉：本包=%v，字典 biz_flow_task_status=%v", got, want)
	}
	// 待审批是唯一「还开着」的状态，引擎全靠它判断流程是否走完；字典里少了它，
	// 前端就筛不出待办，而引擎照样在往里写。
	if !held[statusPending] {
		t.Errorf("statusPending=%q 竟然不在状态集合里", statusPending)
	}
	for _, v := range want {
		if !held[v] {
			t.Errorf("字典有任务状态 %q，本包没有对应常量", v)
		}
	}
}
