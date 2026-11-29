package aimodel

import (
	"math"
	"testing"
)

// idealInput 是各维度都处于理想区间的输入。
func idealInput() Input {
	return Input{Temp: 15, Moisture: 12, CO2: 500, Days: 30, PestCount: 0, Humidity: 60}
}

// worstInput 是各维度都严重超标的输入。
func worstInput() Input {
	return Input{Temp: 35, Moisture: 18, CO2: 3000, Days: 900, PestCount: 30, Humidity: 95}
}

func TestHealthIdealScoresFull(t *testing.T) {
	h := HealthScore(idealInput())
	if h.Score != 100 {
		t.Fatalf("理想输入应为满分 100，得到 %v", h.Score)
	}
	if h.Grade != GradeExcellent {
		t.Fatalf("理想输入等级应为 %q，得到 %q", GradeExcellent, h.Grade)
	}
	if len(h.Dimensions) != 6 {
		t.Fatalf("提供湿度时应有 6 个维度，得到 %d", len(h.Dimensions))
	}
	for _, d := range h.Dimensions {
		if d.Score != 100 {
			t.Errorf("维度 %s 在理想输入下应为 100，得到 %v", d.Key, d.Score)
		}
	}
	if len(h.Advice) == 0 {
		t.Fatal("建议不应为空")
	}
}

func TestHealthWorstScoresLow(t *testing.T) {
	h := HealthScore(worstInput())
	if h.Score >= 30 {
		t.Fatalf("恶劣输入分数应偏低（<30），得到 %v", h.Score)
	}
	if h.Grade != GradePoor {
		t.Fatalf("恶劣输入等级应为 %q，得到 %q", GradePoor, h.Grade)
	}
	if h.Risks.Mold.Level == LevelLow && h.Risks.Pest.Level == LevelLow {
		t.Fatal("恶劣输入的风险等级不应仍为 low")
	}
}

func TestHealthGradeBounds(t *testing.T) {
	cases := []struct {
		score float64
		want  string
	}{
		{100, GradeExcellent}, {85, GradeExcellent},
		{84.9, GradeGood}, {70, GradeGood},
		{69.9, GradeFair}, {55, GradeFair},
		{54.9, GradePoor}, {0, GradePoor}, {-10, GradePoor}, {120, GradeExcellent},
	}
	for _, c := range cases {
		if got := healthGrade(c.score); got != c.want {
			t.Errorf("healthGrade(%v)=%q，期望 %q", c.score, got, c.want)
		}
	}
}

func TestHealthMonotonicDecreaseWithMoisture(t *testing.T) {
	in := idealInput()
	in.Moisture = 12
	a := HealthScore(in).Score
	in.Moisture = 15
	b := HealthScore(in).Score
	in.Moisture = 17
	c := HealthScore(in).Score
	if !(a > b && b > c) {
		t.Fatalf("健康分应随水分升高而单调下降：12%%→%v，15%%→%v，17%%→%v", a, b, c)
	}
}

func TestHealthOmitsHumidityWhenNotProvided(t *testing.T) {
	in := idealInput()
	in.Humidity = 0
	h := HealthScore(in)
	if len(h.Dimensions) != 5 {
		t.Fatalf("未提供湿度时应只有 5 个维度，得到 %d", len(h.Dimensions))
	}
	for _, d := range h.Dimensions {
		if d.Key == "humidity" {
			t.Fatal("未提供湿度时不应出现 humidity 维度")
		}
	}
	if h.Score != 100 {
		t.Fatalf("未提供湿度且其余理想时应为满分，得到 %v", h.Score)
	}
}

func TestHealthNeverPanicsAndStaysInRange(t *testing.T) {
	cases := []Input{
		{},
		{Temp: math.NaN(), Moisture: math.Inf(1), CO2: -1, Days: -5, PestCount: -3, Humidity: -1},
		{Temp: 1e9, Moisture: 1e9, CO2: 1e9, Days: 1 << 30, PestCount: 1e9, Humidity: 1e9},
	}
	for i, in := range cases {
		h := HealthScore(in)
		if h.Score < 0 || h.Score > 100 {
			t.Errorf("case %d：分数应在 [0,100]，得到 %v", i, h.Score)
		}
		if h.Grade == "" {
			t.Errorf("case %d：等级不应为空", i)
		}
		if len(h.Dimensions) == 0 {
			t.Errorf("case %d：维度不应为空", i)
		}
		if len(h.Advice) == 0 {
			t.Errorf("case %d：建议不应为空", i)
		}
		for _, d := range h.Dimensions {
			if math.IsNaN(d.Score) || d.Score < 0 || d.Score > 100 {
				t.Errorf("case %d 维度 %s：分数非法 %v", i, d.Key, d.Score)
			}
		}
	}
}
