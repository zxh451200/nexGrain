package aimodel

import "fmt"

// 健康等级：与风险等级（low/medium/high/critical）刻意区分命名，避免前端复用同一套色卡时语义混淆。
const (
	GradeExcellent = "excellent" // 优（≥85）
	GradeGood      = "good"      // 良（≥70）
	GradeFair      = "fair"      // 中（≥55）
	GradePoor      = "poor"      // 差（<55）
)

// Dimension 是单个维度的健康子分（0-100，越大越健康）。
type Dimension struct {
	Key   string  `json:"key"`   // temp|moisture|co2|pest|humidity|age
	Score float64 `json:"score"` // 0-100，越大越健康
	Note  string  `json:"note"`  // 命中的中文提示，未命中为空串
}

// RiskPair 复用霉变 / 虫害风险分，供前端在同一面板里一并展示。
type RiskPair struct {
	Mold Risk `json:"mold"`
	Pest Risk `json:"pest"`
}

// Health 是粮情健康综合评分：把粮温、水分、CO2、虫害、仓湿、陈化各维度加权成一个 0-100 的健康分
// （越大越健康），并给出维度明细与中文处置建议。与 MoldRisk / PestRisk 一样是确定性纯函数，
// 相同输入必然得到相同输出，任何输入（含 NaN / 负数 / 极大值）都不会 panic。
type Health struct {
	Score      float64     `json:"score"`      // 综合健康分 0-100
	Grade      string      `json:"grade"`      // excellent|good|fair|poor
	Dimensions []Dimension `json:"dimensions"` // 各维度子分（顺序：temp/moisture/co2/pest/humidity/age）
	Advice     []string    `json:"advice"`     // 中文处置建议，按重要性排序
	Risks      RiskPair    `json:"risks"`      // 霉变 / 虫害风险分
}

// healthGrade 按综合分映射等级；分数先裁剪到 [0,100]。
func healthGrade(score float64) string {
	switch s := clampScore(score); {
	case s >= 85:
		return GradeExcellent
	case s >= 70:
		return GradeGood
	case s >= 55:
		return GradeFair
	default:
		return GradePoor
	}
}

// linHealth 是分段线性健康函数：x ≤ good 记满分 100，x ≥ bad 记 0 分，中间线性过渡。
// 用于把「越大越差」的读数（水分 / CO2 / 虫害计数 / 储藏天数 / 仓湿）换算成健康子分；
// 低于 good 的值（如低水分）不额外扣分。good == bad 时恒为满分，避免除零。
func linHealth(x, good, bad float64) float64 {
	if bad == good {
		return 100
	}
	ratio := (x - good) / (bad - good) // good→0，bad→1
	return clampScore(100 - clampScore(ratio*100))
}

// tempHealth 计算粮温子分：≤20℃ 记满分，20→38℃ 线性降到 0；≤2℃ 的低温对储粮亦不利
// （结露风险），故温和回落 5 分，不改变「低温优于高温」的总体取向。
func tempHealth(t float64) float64 {
	s := linHealth(t, 20, 38)
	if t <= 2 {
		s = clampScore(s - 5)
	}
	return s
}

// component 是内部维度聚合项（不导出）。
type component struct {
	key    string
	score  float64
	weight float64
	note   string
}

// HealthScore 计算粮情健康综合评分。
//
// 权重：水分 0.30、粮温 0.25、虫害 0.20、CO2 0.15、陈化(储藏天数) 0.05、仓湿 0.05。
// 水分与虫害权重最高，因二者是霉变与虫害风险的决定性因子（与 MoldRisk / PestRisk 的取向一致）。
// 湿度缺省（按 0 处理，视为未采集）时该维度不参与，其余权重按比例归一，
// 避免把「未采集」当成「干燥」而虚高分数。
func HealthScore(in Input) Health {
	mold := MoldRisk(in)
	pest := PestRisk(in)

	comps := []component{
		{key: "temp", score: tempHealth(in.Temp), weight: 0.25, note: tempNote(in.Temp)},
		{key: "moisture", score: linHealth(in.Moisture, 13, 17), weight: 0.30, note: moistureNote(in.Moisture)},
		{key: "co2", score: linHealth(in.CO2, 600, 2000), weight: 0.15, note: co2Note(in.CO2)},
		{key: "pest", score: linHealth(in.PestCount, 0, 20), weight: 0.20, note: pestNote(in.PestCount)},
	}
	if in.Humidity > 0 {
		comps = append(comps, component{key: "humidity", score: linHealth(in.Humidity, 65, 90), weight: 0.05, note: humidityNote(in.Humidity)})
	}
	comps = append(comps, component{key: "age", score: linHealth(float64(in.Days), 180, 720), weight: 0.05, note: ageNote(in.Days)})

	var sum, total float64
	dims := make([]Dimension, 0, len(comps))
	for _, c := range comps {
		sum += c.score * c.weight
		total += c.weight
		dims = append(dims, Dimension{Key: c.key, Score: round1(c.score), Note: c.note})
	}
	score := 0.0
	if total > 0 {
		score = round1(clampScore(sum / total))
	}
	return Health{
		Score:      score,
		Grade:      healthGrade(score),
		Dimensions: dims,
		Advice:     adviceFor(in, mold, pest),
		Risks:      RiskPair{Mold: mold, Pest: pest},
	}
}

func tempNote(t float64) string {
	switch {
	case t >= 25:
		return fmt.Sprintf("粮温 %.1f℃ 偏高，建议通风降温", t)
	case t <= 5:
		return fmt.Sprintf("粮温 %.1f℃ 偏低，注意仓内外温差结露", t)
	}
	return ""
}

func moistureNote(m float64) string {
	if m >= 14 {
		return fmt.Sprintf("水分 %.1f%% ≥ 14%% 高于安全水分，建议降水", m)
	}
	return ""
}

func co2Note(c float64) string {
	if c >= 1000 {
		return fmt.Sprintf("CO2 %.0fppm ≥ 1000ppm，粮堆呼吸 / 霉菌活动增强", c)
	}
	return ""
}

func pestNote(p float64) string {
	if p >= 1 {
		return fmt.Sprintf("检出虫害 %.0f 头，建议排查防治", p)
	}
	return ""
}

func humidityNote(h float64) string {
	if h >= 75 {
		return fmt.Sprintf("仓湿 %.0f%% ≥ 75%%，注意结露与霉变", h)
	}
	return ""
}

func ageNote(days int) string {
	if days >= 365 {
		return fmt.Sprintf("储藏 %d 天 已满一年，注意品质陈化", days)
	}
	return ""
}

// adviceFor 生成中文处置建议：先给风险总体结论，再逐条列出命中的具体问题；全部正常时给维护性建议。
// 建议面向保管员，可直接落到巡检 / 通风 / 防治作业单。
func adviceFor(in Input, mold, pest Risk) []string {
	out := make([]string, 0, 5)
	switch {
	case mold.Level == LevelCritical || pest.Level == LevelCritical:
		out = append(out, "风险已达严重级：建议立即通风降温、排查虫情并启动处置流程（必要时熏蒸），并留痕。")
	case mold.Level == LevelHigh || pest.Level == LevelHigh:
		out = append(out, "风险偏高：建议加强通风、加密测温测气频次并复核水分。")
	case mold.Level == LevelMedium || pest.Level == LevelMedium:
		out = append(out, "存在中等风险：建议按周期巡仓，跟踪温湿度与 CO2 变化趋势。")
	}
	if in.Moisture >= 14 {
		out = append(out, "水分高于安全水分：优先安排干燥通风或机械通风降水。")
	}
	if in.Temp >= 25 {
		out = append(out, "粮温偏高：在气温较低的时段通风降温，缩短高温暴露。")
	}
	if in.CO2 >= 1000 {
		out = append(out, "CO2 明显升高：核查仓房气密性与局部发热点。")
	}
	if in.PestCount >= 1 {
		out = append(out, "已检出害虫：按储粮害虫防治要求开展虫情排查与防治作业。")
	}
	if len(out) == 0 {
		out = append(out, "各维度指标正常：保持现有保管措施，按周期巡仓即可。")
	}
	return out
}
