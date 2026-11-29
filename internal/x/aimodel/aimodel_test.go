package aimodel

import "testing"

// TestLevelForBoundaries 覆盖等级阈值与边界值（<30 low，<55 medium，<75 high，否则 critical）。
func TestLevelForBoundaries(t *testing.T) {
	cases := []struct {
		score float64
		want  string
	}{
		{-1, LevelLow},
		{0, LevelLow},
		{29.9, LevelLow},
		{30, LevelMedium},
		{54.9, LevelMedium},
		{55, LevelHigh},
		{74.9, LevelHigh},
		{75, LevelCritical},
		{100, LevelCritical},
		{150, LevelCritical}, // 超范围先被裁剪
	}
	for _, tc := range cases {
		if got := levelFor(tc.score); got != tc.want {
			t.Errorf("levelFor(%v)=%q, 期望 %q", tc.score, got, tc.want)
		}
	}
}

// TestMoldRisk 表驱动覆盖霉变低/中/高/极高各档、全零输入、边界与 factors。
func TestMoldRisk(t *testing.T) {
	cases := []struct {
		name       string
		in         Input
		wantLevel  string
		minScore   float64
		maxScore   float64
		wantFactor bool // 是否应至少命中一条中文因子
	}{
		{
			name:      "全零输入为 low 且不 panic",
			in:        Input{},
			wantLevel: LevelLow,
			minScore:  0,
			maxScore:  0,
		},
		{
			name:       "低风险但命中水分边界 14%",
			in:         Input{Moisture: 14.0, Temp: 20, CO2: 600, Days: 0},
			wantLevel:  LevelLow,
			minScore:   13.0,
			maxScore:   13.6,
			wantFactor: true,
		},
		{
			name:       "中风险",
			in:         Input{Moisture: 14.5, Temp: 26, CO2: 1000, Days: 90},
			wantLevel:  LevelMedium,
			minScore:   51.0,
			maxScore:   53.0,
			wantFactor: true,
		},
		{
			name:       "高风险",
			in:         Input{Moisture: 15.0, Temp: 27, CO2: 1100, Days: 120},
			wantLevel:  LevelHigh,
			minScore:   64.0,
			maxScore:   67.0,
			wantFactor: true,
		},
		{
			name:       "极高风险",
			in:         Input{Moisture: 16, Temp: 30, CO2: 1500, Days: 180},
			wantLevel:  LevelCritical,
			minScore:   95.0,
			maxScore:   100.0,
			wantFactor: true,
		},
		{
			name:       "超范围输入被裁剪到 100",
			in:         Input{Moisture: 25, Temp: 45, CO2: 9000, Days: 1000},
			wantLevel:  LevelCritical,
			minScore:   100.0,
			maxScore:   100.0,
			wantFactor: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MoldRisk(tc.in)
			if got.Level != tc.wantLevel {
				t.Fatalf("level=%q, 期望 %q (score=%v)", got.Level, tc.wantLevel, got.Score)
			}
			if got.Score < tc.minScore || got.Score > tc.maxScore {
				t.Fatalf("score=%v, 期望在 [%v,%v]", got.Score, tc.minScore, tc.maxScore)
			}
			if tc.wantFactor && len(got.Factors) == 0 {
				t.Fatal("期望命中至少一条 factors")
			}
			if !tc.wantFactor && len(got.Factors) != 0 {
				t.Fatalf("期望无 factors，实际 %v", got.Factors)
			}
		})
	}
}

// TestPestRisk 表驱动覆盖虫害各档、PestCount=0 的极低分、全零输入与 factors。
func TestPestRisk(t *testing.T) {
	cases := []struct {
		name       string
		in         Input
		wantLevel  string
		minScore   float64
		maxScore   float64
		wantFactor bool
	}{
		{
			name:      "全零输入为 low",
			in:        Input{},
			wantLevel: LevelLow,
			minScore:  0,
			maxScore:  0,
		},
		{
			name:       "无虫但高温高湿仍为 low",
			in:         Input{PestCount: 0, Temp: 40, Moisture: 20},
			wantLevel:  LevelLow,
			minScore:   24.0,
			maxScore:   26.0,
			wantFactor: true,
		},
		{
			name:       "中风险",
			in:         Input{PestCount: 6, Temp: 25, Moisture: 14},
			wantLevel:  LevelMedium,
			minScore:   34.0,
			maxScore:   36.0,
			wantFactor: true,
		},
		{
			name:       "高风险",
			in:         Input{PestCount: 15, Temp: 28, Moisture: 15},
			wantLevel:  LevelHigh,
			minScore:   72.0,
			maxScore:   75.0,
			wantFactor: true,
		},
		{
			name:       "极高风险",
			in:         Input{PestCount: 20, Temp: 30, Moisture: 16},
			wantLevel:  LevelCritical,
			minScore:   95.0,
			maxScore:   100.0,
			wantFactor: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := PestRisk(tc.in)
			if got.Level != tc.wantLevel {
				t.Fatalf("level=%q, 期望 %q (score=%v)", got.Level, tc.wantLevel, got.Score)
			}
			if got.Score < tc.minScore || got.Score > tc.maxScore {
				t.Fatalf("score=%v, 期望在 [%v,%v]", got.Score, tc.minScore, tc.maxScore)
			}
			if tc.wantFactor && len(got.Factors) == 0 {
				t.Fatal("期望命中至少一条 factors")
			}
			if !tc.wantFactor && len(got.Factors) != 0 {
				t.Fatalf("期望无 factors，实际 %v", got.Factors)
			}
		})
	}
}

// TestDeterministic 相同输入必须得到完全相同的结果。
func TestDeterministic(t *testing.T) {
	in := Input{Temp: 27, Moisture: 15, CO2: 1100, Days: 120, PestCount: 15, Humidity: 70}
	a, b := MoldRisk(in), MoldRisk(in)
	if a.Score != b.Score || a.Level != b.Level || len(a.Factors) != len(b.Factors) {
		t.Fatalf("MoldRisk 非确定性: %+v vs %+v", a, b)
	}
	p, q := PestRisk(in), PestRisk(in)
	if p.Score != q.Score || p.Level != q.Level || len(p.Factors) != len(q.Factors) {
		t.Fatalf("PestRisk 非确定性: %+v vs %+v", p, q)
	}
}
