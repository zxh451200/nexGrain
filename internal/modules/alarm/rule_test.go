package alarm

import "testing"

// TestEvaluate 表驱动测试报警规则判定 Evaluate。
// 覆盖：正常（低于阈值）、临界（恰好等于阈值，不触发）、超上限（超过阈值触发 high）、
// 负数与一大一小阈值等边界。注意：当前实现只做上限判定，无“低于下限”分支。
func TestEvaluate(t *testing.T) {
	cases := []struct {
		name      string
		value     float64
		threshold float64
		wantFire  bool
		wantLevel string
	}{
		{"正常-远低于阈值", 10, 50, false, "normal"},
		{"临界-恰好等于阈值", 50, 50, false, "normal"},
		{"超上限-略高于阈值", 50.0001, 50, true, "high"},
		{"超上限-远高于阈值", 100, 50, true, "high"},
		{"零值-阈值大于零", 0, 1, false, "normal"},
		{"负数-低于零阈值", -5, 0, false, "normal"},
		{"负数-高于负阈值", -1, -10, true, "high"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fire, level := Evaluate(tc.value, tc.threshold)
			if fire != tc.wantFire {
				t.Fatalf("Evaluate(%v,%v) fire=%v, 期望 %v", tc.value, tc.threshold, fire, tc.wantFire)
			}
			if level != tc.wantLevel {
				t.Fatalf("Evaluate(%v,%v) level=%q, 期望 %q", tc.value, tc.threshold, level, tc.wantLevel)
			}
		})
	}
}

// TestCheckTransition 处置闭环状态机：只允许 open -> acked -> resolved 逐级推进。
// 覆盖：同状态幂等、逐级推进、跳级拒绝、回退拒绝、空状态（历史数据）视为 open。
func TestCheckTransition(t *testing.T) {
	cases := []struct {
		name    string
		from    string
		to      string
		wantErr bool
	}{
		{"空状态视为open-可接单", "", "acked", false},
		{"open-接单", "open", "acked", false},
		{"acked-处置完成归档", "acked", "resolved", false},
		{"open-重复接单幂等", "open", "open", false},
		{"acked-重复接单幂等", "acked", "acked", false},
		{"resolved-重复归档幂等", "resolved", "resolved", false},
		{"空状态-直接归档跳级拒绝", "", "resolved", true},
		{"open-直接归档跳级拒绝", "open", "resolved", true},
		{"acked-回退到open拒绝", "acked", "open", true},
		{"resolved-回退到acked拒绝", "resolved", "acked", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkTransition(tc.from, tc.to)
			if (err != nil) != tc.wantErr {
				t.Fatalf("checkTransition(%q,%q) err=%v, 期望出错=%v", tc.from, tc.to, err, tc.wantErr)
			}
		})
	}
}
