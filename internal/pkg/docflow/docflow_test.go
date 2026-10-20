package docflow

import (
	"errors"
	"testing"

	"nextorder--git/core/response"
)

func TestTargetLegalTransitions(t *testing.T) {
	cases := []struct {
		from   string
		action Action
		to     string
		perm   string
	}{
		{StatusDraft, ActionSubmit, StatusSubmitted, "submit"},
		{StatusSubmitted, ActionApprove, StatusApproved, "approve"},
		{StatusSubmitted, ActionReject, StatusRejected, "reject"},
		{StatusRejected, ActionSubmit, StatusSubmitted, "submit"},
		{StatusSubmitted, ActionWithdraw, StatusDraft, "withdraw"},
		{StatusApproved, ActionUnapprove, StatusDraft, "unapprove"},
		{StatusApproved, ActionFinish, StatusDone, "finish"},
		{StatusApproved, ActionReverse, StatusReversed, "reverse"},
		{StatusDone, ActionReverse, StatusReversed, "reverse"},
		{StatusDraft, ActionVoid, StatusVoided, "void"},
		{StatusRejected, ActionVoid, StatusVoided, "void"},
	}
	for _, c := range cases {
		to, perm, err := Target(c.from, c.action)
		if err != nil {
			t.Errorf("%s --%s--> 应当合法，却被拒: %v", c.from, c.action, err)
			continue
		}
		if to != c.to || perm != c.perm {
			t.Errorf("%s --%s--> 期望 (%s,%s)，实际 (%s,%s)", c.from, c.action, c.to, c.perm, to, perm)
		}
	}
}

// TestTargetIllegalTransitions 是负向控制：这张矩阵必须真的会拒绝。
// 已审核的单不能直接作废（必须先红冲，否则库存和往来已发生的变化无人冲销）；
// 草稿不能直接审核（没提交）；已红冲、已作废是终态，任何动作都不许再动。
func TestTargetIllegalTransitions(t *testing.T) {
	cases := []struct {
		from   string
		action Action
		why    string
	}{
		{StatusApproved, ActionVoid, "已审核单据不能跳过红冲直接作废"},
		{StatusDraft, ActionApprove, "草稿没提交不能直接审核"},
		{StatusReversed, ActionReverse, "已红冲是终态，不能二次红冲"},
		{StatusReversed, ActionApprove, "已红冲是终态，不能再审核"},
		{StatusVoided, ActionSubmit, "已作废是终态，不能重新提交"},
		{StatusVoided, ActionReverse, "已作废是终态，不能红冲"},
		{StatusDone, ActionApprove, "已完成不能再审核"},
		{StatusDone, ActionUnapprove, "已完成不能反审核，只能红冲"},
		{StatusApproved, ActionWithdraw, "已审核不能撤回，只能反审核"},
		{StatusDraft, ActionWithdraw, "草稿本来就没提交，无从撤回"},
	}
	for _, c := range cases {
		if to, _, err := Target(c.from, c.action); err == nil {
			t.Errorf("%s --%s--> 应当被拒（%s），却放行到 %s", c.from, c.action, c.why, to)
		}
	}
}

func TestErrIllegalTransitionIsComparable(t *testing.T) {
	_, _, err := Target(StatusVoided, ActionApprove)
	if !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("Target 的错误必须能 errors.Is 到 ErrIllegalTransition，实际 %v", err)
	}
}

func TestAllowedOnlyReturnsLegalActions(t *testing.T) {
	// 终态必须一个动作都不给，否则前端会渲染出点不动的按钮
	for _, term := range []string{StatusReversed, StatusVoided} {
		if got := Allowed(term); len(got) != 0 {
			t.Errorf("%s 是终态，Allowed 应返回空，实际 %v", term, got)
		}
	}
	got := Allowed(StatusSubmitted)
	want := map[Action]bool{ActionApprove: true, ActionReject: true}
	if len(got) != len(want) {
		t.Fatalf("submitted 应有 %d 个动作，实际 %v", len(want), got)
	}
	for _, a := range got {
		if !want[a] {
			t.Errorf("submitted 状态下多出了不该有的动作 %s", a)
		}
	}
}

func TestPermFor(t *testing.T) {
	if got := PermFor("sales", "approve"); got != "sales:approve" {
		t.Errorf("PermFor 期望 sales:approve，实际 %s", got)
	}
}

// TestMatrixUsesKnownPerms 保证矩阵里的权限后缀都是框架 response 体系能落地的动作名，
// 并且每个状态的每个动作只出现一次（重复定义会静默取第一条，等于埋雷）。
func TestMatrixUsesKnownPerms(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range matrix {
		key := r.From + "|" + string(r.Action)
		if seen[key] {
			t.Fatalf("矩阵里 %s 定义了两次，Target 只会取第一条", key)
		}
		seen[key] = true
		if r.Perm == "" {
			t.Fatalf("转移 %s -> %s 没有权限后缀，路由将挂不上 core.Perm", key, r.To)
		}
		if r.To == "" {
			t.Fatalf("转移 %s 没有目标状态", key)
		}
	}
}

// TestApplyRejectsUnknownActionWithoutTouchingDB 证明 Apply 在校验失败时不会去碰数据库：
// 传一个必然 panic 的 model（nil）也不该走到更新语句。
func TestApplyRejectsUnknownActionWithoutTouchingDB(t *testing.T) {
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = errors.New("panic: " + r.(string))
			}
		}()
		_, e := Apply(t.Context(), nil, nil, nil, 1, StatusVoided, ActionApprove, Options{})
		return e
	}()
	if err == nil {
		t.Fatal("非法动作必须返回错误")
	}
	var respErr *response.Error
	if !errors.As(err, &respErr) {
		t.Fatalf("非法动作应返回 response.Error（要落 409），实际类型 %T: %v", err, err)
	}
	if respErr.Status != 409 {
		t.Fatalf("非法动作应落 409，实际 %d", respErr.Status)
	}
}

// TestWithdrawIsOrchestratedOnly 撤回可以由审批流推进，但不能出现在单据模块的通用动作清单里
// —— 单据模块没有注册 withdraw 路由，放进去只会渲染出一个点了就 400 的按钮。
func TestWithdrawIsOrchestratedOnly(t *testing.T) {
	if to, perm, err := Target(StatusSubmitted, ActionWithdraw); err != nil || to != StatusDraft || perm != "withdraw" {
		t.Fatalf("submitted --withdraw--> 应为 draft/withdraw，实际 (%s,%s,%v)", to, perm, err)
	}
	for _, a := range Allowed(StatusSubmitted) {
		if a == ActionWithdraw {
			t.Fatal("Allowed(submitted) 不应暴露 withdraw（它必须由审批流连同待办一起处理）")
		}
	}
}
