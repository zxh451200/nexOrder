package docflow

import "testing"

// 本文件守的是「状态口径只有一个主人」这条不变式。
//
// EffectiveStatuses 决定哪些单据的钱算数：账龄、核销、账单生成、可退货、驱动库存五个下游全部读它。
// 名单被动一下，这五处同时改口，而且不会有任何编译错误——所以这里用字面量把它钉死：
// 想改名单，必须连这个测试一起改，改动就是故意的，不是某次重构顺手带出来的。

func TestEffectiveStatusesArePinned(t *testing.T) {
	want := []string{"approved", "partially_done", "done"}
	if len(EffectiveStatuses) != len(want) {
		t.Fatalf("生效名单长度变了：期望 %d 档 %v，实际 %d 档 %v（下游五个口径会同时改变，请确认是有意为之）",
			len(want), want, len(EffectiveStatuses), EffectiveStatuses)
	}
	for i, w := range want {
		if EffectiveStatuses[i] != w {
			t.Errorf("生效名单第 %d 档：期望 %q，实际 %q", i, w, EffectiveStatuses[i])
		}
	}
}

func TestUnapprovedAndTerminalAreNotEffective(t *testing.T) {
	for _, s := range []string{StatusDraft, StatusSubmitted, StatusRejected, StatusVoided, StatusReversed} {
		if IsEffective(s) {
			t.Errorf("%s 不应算已生效：草稿/待审/驳回的钱还没成立，作废/红冲的已经冲销", s)
		}
	}
	for _, s := range EffectiveStatuses {
		if !IsEffective(s) {
			t.Errorf("%s 在名单里却判定为未生效：IsEffective 与名单分了家", s)
		}
	}
}

// StatusSet 是各模块拿名单去建判定集合的唯一入口，它与 IsEffective 必须同答。
func TestStatusSetAgreesWithIsEffective(t *testing.T) {
	set := StatusSet(EffectiveStatuses...)
	if len(set) != len(EffectiveStatuses) {
		t.Fatalf("StatusSet 丢了元素：传入 %d 个，得到 %d 个", len(EffectiveStatuses), len(set))
	}
	for _, s := range StatusAll {
		if set[s] != IsEffective(s) {
			t.Errorf("%s：StatusSet 判定 %v，IsEffective 判定 %v", s, set[s], IsEffective(s))
		}
	}
}

// 状态全集必须与矩阵里出现的状态吻合：往转移矩阵里加一个新状态却忘了登记常量，
// 就会得到一个「字典里没有、前端显示裸英文」的幽灵状态。
func TestStatusAllCoversMatrix(t *testing.T) {
	known := StatusSet(StatusAll...)
	for i, r := range matrix {
		for _, s := range []string{r.From, r.To} {
			if !known[s] {
				t.Errorf("matrix[%d] 引用了未登记的状态 %q：请加进常量与 StatusAll，并同步 bizdict 字典", i, s)
			}
		}
	}
}
