package control

import "testing"

// TestDecide 表驱动覆盖通风决策 Decide：可通风，以及各种不满足条件应保持（hold）的情形。
func TestDecide(t *testing.T) {
	inside := Env{TempC: 22, RH: 65, DewC: 15}
	grain := Grain{TempC: 26, Moisture: 13.5}

	cases := []struct {
		name       string
		outside    Env
		wantAction string
	}{
		{"满足全部条件-建议通风", Env{TempC: 20, RH: 60, DewC: 12}, "ventilate"},
		{"外界气温不低于粮温-保持", Env{TempC: 27, RH: 60, DewC: 12}, "hold"},
		{"外界气温等于粮温-保持", Env{TempC: 26, RH: 60, DewC: 12}, "hold"},
		{"外界湿度超上限-保持", Env{TempC: 20, RH: 85, DewC: 12}, "hold"},
		{"露点余量不足-保持", Env{TempC: 20, RH: 60, DewC: 25}, "hold"},
		{"温差未达阈值-保持", Env{TempC: 24, RH: 60, DewC: 12}, "hold"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, reason := Decide(tc.outside, inside, grain)
			if action != tc.wantAction {
				t.Fatalf("Decide(outside=%+v) action=%q, 期望 %q（reason=%q）", tc.outside, action, tc.wantAction, reason)
			}
			if reason == "" {
				t.Fatal("Decide(...) reason 不应为空")
			}
		})
	}
}

// TestDecideThresholds 校验阈值边界：温差恰好等于阈值、湿度恰好等于上限、露点恰好等于粮温减余量。
func TestDecideThresholds(t *testing.T) {
	inside := Env{TempC: 22, RH: 65, DewC: 15}
	grain := Grain{TempC: 26, Moisture: 13.5}

	cases := []struct {
		name       string
		outside    Env
		wantAction string
	}{
		{"温差恰好等于阈值-通风", Env{TempC: 23, RH: 60, DewC: 12}, "ventilate"},
		{"温差略低于阈值-保持", Env{TempC: 23.1, RH: 60, DewC: 12}, "hold"},
		{"湿度恰好等于上限-通风", Env{TempC: 20, RH: 75, DewC: 12}, "ventilate"},
		{"湿度略超上限-保持", Env{TempC: 20, RH: 75.1, DewC: 12}, "hold"},
		{"露点恰好等于粮温减余量-通风", Env{TempC: 20, RH: 60, DewC: 24}, "ventilate"},
		{"露点略高-保持", Env{TempC: 20, RH: 60, DewC: 24.1}, "hold"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, _ := Decide(tc.outside, inside, grain)
			if action != tc.wantAction {
				t.Fatalf("Decide(outside=%+v) action=%q, 期望 %q", tc.outside, action, tc.wantAction)
			}
		})
	}
}

// TestInterlock 表驱动覆盖安全联锁 Interlock：熏蒸期间危险动作报错，其余放行。
func TestInterlock(t *testing.T) {
	cases := []struct {
		name    string
		action  string
		gassing bool
		wantErr bool
	}{
		{"未熏蒸-通风放行", "ventilate", false, false},
		{"未熏蒸-危险动作也放行", "open_door", false, false},
		{"熏蒸-禁止通风", "ventilate", true, true},
		{"熏蒸-禁止换气", "aerate", true, true},
		{"熏蒸-禁止开仓门", "open_door", true, true},
		{"熏蒸-禁止内环流", "circulate", true, true},
		{"熏蒸-非危险动作放行", "hold", true, false},
		{"熏蒸-未知动作放行", "unknown", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Interlock(tc.action, tc.gassing)
			if tc.wantErr && err == nil {
				t.Fatalf("Interlock(%q, %v) 期望报错，实际 nil", tc.action, tc.gassing)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Interlock(%q, %v) 期望 nil，实际 %v", tc.action, tc.gassing, err)
			}
		})
	}
}
