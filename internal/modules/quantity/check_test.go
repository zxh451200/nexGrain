package quantity

import (
	"math"
	"testing"
)

// TestCompare 表驱动测试账实比对 Compare。
// 覆盖：相等、盘盈（实测多于账面）、盘亏（实测少于账面）、超差阈值（比例越界判定异常）、
// 临界（比例恰好等于 tolerance，按实现为不异常）、以及账面量<=0 / tolerance<0 的兜底分支。
func TestCompare(t *testing.T) {
	const eps = 1e-9

	cases := []struct {
		name         string
		book         float64
		measured     float64
		tolerance    float64
		wantDev      float64
		wantAbnormal bool
	}{
		{"相等-无偏差", 100, 100, 0.02, 0, false},
		{"盘盈-容差内", 100, 101, 0.05, 1, false},
		{"盘亏-容差内", 100, 99, 0.05, -1, false},
		{"盘盈-超差阈值", 100, 103, 0.02, 3, true},
		{"盘亏-超差阈值", 100, 97, 0.02, -3, true},
		{"临界-比例恰好等于容差", 100, 102, 0.02, 2, false},
		{"盘盈-恰好超过容差", 100, 102.1, 0.02, 2.1, true},
		{"账面量非正-直接不异常", 0, 5, 0.02, 5, false},
		{"账面量非正-负账面", -1, 0, 0.02, 1, false},
		{"容差为负-不异常", 100, 200, -0.1, 100, false},
		{"容差为零-任何偏差都异常", 100, 100.01, 0, 0.01, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dev, abnormal := Compare(tc.book, tc.measured, tc.tolerance)
			if math.Abs(dev-tc.wantDev) > eps {
				t.Fatalf("Compare(%v,%v,%v) deviation=%v, 期望 %v", tc.book, tc.measured, tc.tolerance, dev, tc.wantDev)
			}
			if abnormal != tc.wantAbnormal {
				t.Fatalf("Compare(%v,%v,%v) abnormal=%v, 期望 %v", tc.book, tc.measured, tc.tolerance, abnormal, tc.wantAbnormal)
			}
		})
	}
}
