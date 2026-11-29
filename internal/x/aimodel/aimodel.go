// Package aimodel 是纯函数式的粮情 AI 预警模型：给定粮温、水分、CO2、储藏天数、虫害计数等读数，
// 输出霉变与虫害风险分（0-100）与等级（low|medium|high|critical）。
//
// 该包不依赖数据库、不依赖框架，便于单独测试，也可在告警、看板等多处复用。
// 所有函数均为确定性纯函数：相同输入必然得到相同输出，缺省字段按 0 处理，任何输入都不会 panic。
package aimodel

import (
	"fmt"
	"math"
)

// 等级取值，固定为四个档位（不返回中文，便于前端/接口稳定比较）。
const (
	LevelLow      = "low"
	LevelMedium   = "medium"
	LevelHigh     = "high"
	LevelCritical = "critical"
)

// Input 是模型输入读数。字段缺省（未提供）时按 0 处理。
type Input struct {
	Temp      float64 `json:"temp"`               // 粮温，单位 ℃
	Moisture  float64 `json:"moisture"`           // 水分，单位 %（湿基）
	CO2       float64 `json:"co2"`                // 二氧化碳浓度，单位 ppm
	Days      int     `json:"days"`               // 储藏天数
	PestCount float64 `json:"pestCount"`          // 图像/诱捕虫害计数
	Humidity  float64 `json:"humidity,omitempty"` // 仓内相对湿度，单位 %
}

// Risk 是单个风险维度的评分结果。
type Risk struct {
	Score   float64  `json:"score"`   // 0-100，越大越危险
	Level   string   `json:"level"`   // low|medium|high|critical
	Factors []string `json:"factors"` // 命中的中文风险说明，未命中任何因子时为空
}

// levelFor 按分数映射等级：<30 low，<55 medium，<75 high，否则 critical。
// 分数先被裁剪到 [0,100]。
func levelFor(score float64) string {
	switch s := clampScore(score); {
	case s < 30:
		return LevelLow
	case s < 55:
		return LevelMedium
	case s < 75:
		return LevelHigh
	default:
		return LevelCritical
	}
}

// clampScore 把分数裁剪到 [0,100]，并把 NaN 归零（保证确定性、不 panic）。
func clampScore(score float64) float64 {
	if math.IsNaN(score) {
		return 0
	}
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

// MoldRisk 计算霉变风险。
//
// 依据（温度-水分-CO2-时间耦合）：水分越高、温度越高、CO2 越异常升高、储藏越久，霉变风险越高。
// 四个分量各自线性归一到 0-100 后按权重加权求和：
//   - 水分（权重 40）：13% 起算，16% 及以上记满分；高水分是霉变的决定性因素。
//   - 温度（权重 30）：20℃ 起算，30℃ 及以上记满分；高温加速霉菌繁殖。
//   - CO2（权重 20）：600ppm 起算，1500ppm 及以上记满分；CO2 升高反映粮食/霉菌呼吸增强。
//   - 储藏天数（权重 10）：180 天及以上记满分；久储累积风险。
//
// 总分裁剪到 [0,100]，再按 <30/<55/<75 映射到 low/medium/high/critical。
func MoldRisk(in Input) Risk {
	moisture := clampScore((in.Moisture - 13.0) / 3.0 * 100.0)
	temp := clampScore((in.Temp - 20.0) / 10.0 * 100.0)
	co2 := clampScore((in.CO2 - 600.0) / 900.0 * 100.0)
	days := clampScore(float64(in.Days) / 180.0 * 100.0)

	score := clampScore(moisture*0.40 + temp*0.30 + co2*0.20 + days*0.10)

	factors := make([]string, 0, 4)
	if in.Moisture >= 14.0 {
		factors = append(factors, fmt.Sprintf("水分 %.1f%% ≥ 14%% 高水分", in.Moisture))
	}
	if in.Temp >= 25.0 {
		factors = append(factors, fmt.Sprintf("粮温 %.1f℃ ≥ 25℃ 高温", in.Temp))
	}
	if in.CO2 >= 1000.0 {
		factors = append(factors, fmt.Sprintf("CO2 %.0fppm 异常升高", in.CO2))
	}
	if in.Days >= 90 {
		factors = append(factors, fmt.Sprintf("储藏 %d 天 ≥ 90 天 久储", in.Days))
	}

	return Risk{Score: round1(score), Level: levelFor(score), Factors: factors}
}

// PestRisk 计算虫害风险。
//
// 依据：虫害计数（主）+ 温度 + 水分共同驱动。PestCount 为 0 时风险很低（即便温湿度偏高也仅小幅抬升，
// 最高不超过 25 分，仍属 low）：没有检出害虫就不应报虫害警。三个分量线性归一到 0-100 后加权：
//   - 虫害计数（权重 75）：20 头及以上记满分；为主要驱动因子。
//   - 温度（权重 15）：15℃ 起算，35℃ 及以上记满分；高温利于害虫繁殖活动。
//   - 水分（权重 10）：12% 起算，16% 及以上记满分；高水分利于害虫滋生。
//
// 总分裁剪到 [0,100]，等级阈值与 MoldRisk 一致。
func PestRisk(in Input) Risk {
	pest := clampScore(in.PestCount / 20.0 * 100.0)
	temp := clampScore((in.Temp - 15.0) / 20.0 * 100.0)
	moisture := clampScore((in.Moisture - 12.0) / 4.0 * 100.0)

	score := clampScore(pest*0.75 + temp*0.15 + moisture*0.10)

	factors := make([]string, 0, 4)
	if in.PestCount >= 10 {
		factors = append(factors, fmt.Sprintf("虫害计数 %.0f 头 虫口密度偏高", in.PestCount))
	} else if in.PestCount >= 1 {
		factors = append(factors, fmt.Sprintf("虫害计数 %.0f 头 ≥ 1 头 发现害虫", in.PestCount))
	}
	if in.Temp >= 25.0 {
		factors = append(factors, fmt.Sprintf("粮温 %.1f℃ ≥ 25℃ 利于害虫繁殖", in.Temp))
	}
	if in.Moisture >= 14.0 {
		factors = append(factors, fmt.Sprintf("水分 %.1f%% ≥ 14%% 利于害虫滋生", in.Moisture))
	}

	return Risk{Score: round1(score), Level: levelFor(score), Factors: factors}
}

// round1 把分数保留一位小数，避免接口出现冗长尾数（确定性：同一输入结果稳定）。
func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
