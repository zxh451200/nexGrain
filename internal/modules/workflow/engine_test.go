package workflow

import "testing"

// TestStateEngine_Next 表驱动覆盖内置状态机 StateEngine 的全部流转：
// 合法路径 draft->submit->pending->approve->approved / ->reject->rejected、
// withdraw（pending->draft），以及各类非法迁移/非法动作应报错。
func TestStateEngine_Next(t *testing.T) {
	cases := []struct {
		name    string
		current string
		action  string
		want    string
		wantErr bool
	}{
		// 合法流转。
		{"草稿提交", "draft", "submit", "pending", false},
		{"空状态视为草稿提交", "", "submit", "pending", false},
		{"待审通过", "pending", "approve", "approved", false},
		{"待审驳回", "pending", "reject", "rejected", false},
		{"待审撤回", "pending", "withdraw", "draft", false},

		// 非法迁移：起点或终态不允许的动作。
		{"已通过再通过", "approved", "approve", "", true},
		{"已通过再提交", "approved", "submit", "", true},
		{"已通过撤回", "approved", "withdraw", "", true},
		{"已驳回再通过", "rejected", "approve", "", true},
		{"已驳回再驳回", "rejected", "reject", "", true},
		{"已驳回撤回", "rejected", "withdraw", "", true},
		{"草稿直接通过", "draft", "approve", "", true},
		{"草稿直接驳回", "draft", "reject", "", true},
		{"草稿撤回", "draft", "withdraw", "", true},
		{"待审再提交", "pending", "submit", "", true},

		// 未知动作。
		{"未知动作", "pending", "archive", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (StateEngine{}).Next(tc.current, tc.action)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Next(%q, %q) 期望报错，实际返回 %q", tc.current, tc.action, got)
				}
				if got != "" {
					t.Fatalf("Next(%q, %q) 出错时应返回空状态，实际 %q", tc.current, tc.action, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Next(%q, %q) 意外报错: %v", tc.current, tc.action, err)
			}
			if got != tc.want {
				t.Fatalf("Next(%q, %q) = %q，期望 %q", tc.current, tc.action, got, tc.want)
			}
		})
	}
}

// walk 依次执行 actions，校验每一步的下一状态，最后返回终止状态。
func walk(t *testing.T, start string, actions []string, wants []string) string {
	t.Helper()
	eng := StateEngine{}
	status := start
	for i, action := range actions {
		next, err := eng.Next(status, action)
		if err != nil {
			t.Fatalf("状态 %q 执行 %q 失败: %v", status, action, err)
		}
		if next != wants[i] {
			t.Fatalf("状态 %q 执行 %q = %q，期望 %q", status, action, next, wants[i])
		}
		status = next
	}
	return status
}

// TestStateEngine_ApprovedChain 覆盖完整通过链路，并断言终态不可再流转。
func TestStateEngine_ApprovedChain(t *testing.T) {
	status := walk(t, "draft", []string{"submit", "approve"}, []string{"pending", "approved"})
	if status != "approved" {
		t.Fatalf("链路终态 = %q，期望 approved", status)
	}
	if _, err := (StateEngine{}).Next(status, "approve"); err == nil {
		t.Fatalf("状态 %q 再次 approve 应报错", status)
	}
	if _, err := (StateEngine{}).Next(status, "submit"); err == nil {
		t.Fatalf("状态 %q 再次 submit 应报错", status)
	}
}

// TestStateEngine_RejectedChain 覆盖驳回链路，并断言驳回后不可再流转。
func TestStateEngine_RejectedChain(t *testing.T) {
	status := walk(t, "draft", []string{"submit", "reject"}, []string{"pending", "rejected"})
	if status != "rejected" {
		t.Fatalf("链路终态 = %q，期望 rejected", status)
	}
	if _, err := (StateEngine{}).Next(status, "approve"); err == nil {
		t.Fatalf("状态 %q 再次 approve 应报错", status)
	}
}

// TestStateEngine_WithdrawChain 覆盖撤回链路 pending->draft，撤回后可重新提交。
func TestStateEngine_WithdrawChain(t *testing.T) {
	status := walk(t, "draft", []string{"submit", "withdraw", "submit"}, []string{"pending", "draft", "pending"})
	if status != "pending" {
		t.Fatalf("链路终态 = %q，期望 pending", status)
	}
}
