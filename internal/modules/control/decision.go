package control

import (
	"errors"
	"fmt"
)

// 本文件实现「智能控制」的通风决策模型与安全联锁，都是不访问数据库 / 设备的纯函数。
//
// 重要：下列阈值与系数是按 LS/T 1226-2022《粮油储藏 机械通风技术规程》思路做的简化取值，
// 仅用于 P0/P1 的登记与判定（绝不真正下发设备）。正式投用前必须由粮库技术负责人依据现行
// 标准，并结合本地气候、粮种与仓型复核并校准这些系数。

// Env 表示某一侧的空气环境（外界 outside 或仓内 inside）。
type Env struct {
	TempC float64 // 气温，单位 ℃
	RH    float64 // 相对湿度，单位 %（0-100）
	DewC  float64 // 露点温度，单位 ℃
}

// Grain 表示粮堆状态。
type Grain struct {
	TempC    float64 // 粮温，单位 ℃
	Moisture float64 // 水分，单位 %
}

// 通风判定阈值（简化取值，须依 LS/T 1226-2022 复核校准）。
const (
	minTempDiffC = 3.0  // 外界气温须低于粮温的最小温差，单位 ℃（达到才有降温收益）
	maxOutsideRH = 75.0 // 外界相对湿度上限，单位 %（超过则通风易使粮食增湿）
	dewMarginC   = 2.0  // 外界露点须低于粮温的安全余量，单位 ℃（留余量防结露）
)

// Decide 按 LS/T 1226-2022 的思路做简化通风判定：当「外界气温低于粮温」「外界相对湿度与
// 露点均在安全范围」「内外温差达到阈值」同时满足时给出 action="ventilate"（建议通风），
// 否则 action="hold"（保持现状）；reason 说明判定依据。
func Decide(outside, inside Env, grain Grain) (action, reason string) {
	diff := grain.TempC - outside.TempC
	ctx := fmt.Sprintf("仓内 %.1f℃/露点 %.1f℃，粮温 %.1f℃/水分 %.1f%%；外界 %.1f℃/相对湿度 %.0f%%/露点 %.1f℃",
		inside.TempC, inside.DewC, grain.TempC, grain.Moisture, outside.TempC, outside.RH, outside.DewC)

	if outside.TempC >= grain.TempC {
		return "hold", fmt.Sprintf("%s；外界气温不低于粮温，没有降温空间", ctx)
	}
	if outside.RH > maxOutsideRH {
		return "hold", fmt.Sprintf("%s；外界相对湿度超过 %.0f%% 上限，通风易增湿", ctx, maxOutsideRH)
	}
	if outside.DewC > grain.TempC-dewMarginC {
		return "hold", fmt.Sprintf("%s；外界露点与粮温的安全余量不足 %.1f℃，存在结露风险", ctx, dewMarginC)
	}
	if diff < minTempDiffC {
		return "hold", fmt.Sprintf("%s；内外温差 %.1f℃ 未达 %.1f℃ 阈值，降温收益有限", ctx, diff, minTempDiffC)
	}
	return "ventilate", fmt.Sprintf("%s；外界气温低于粮温且温差 %.1f℃≥%.1f℃，湿度/露点均在安全范围，建议通风降温", ctx, diff, minTempDiffC)
}

// unsafeWhileGassing 列出熏蒸期间禁止的危险动作（会稀释药效或把有毒气体带出仓外）。
var unsafeWhileGassing = map[string]bool{
	"ventilate": true, // 通风
	"aerate":    true, // 换气
	"fan":       true, // 开启风机
	"open_door": true, // 开仓门
	"circulate": true, // 内环流
}

// Interlock 是安全联锁判定：熏蒸（gassing=true）期间禁止通风等危险动作，命中则返回可读错误，
// 否则返回 nil。P0/P1 只做判定、不下发设备，由调用方据此拒绝或拦截指令。
func Interlock(action string, gassing bool) error {
	if !gassing {
		return nil
	}
	if unsafeWhileGassing[action] {
		return errors.New("熏蒸期间禁止执行「" + action + "」：仓内存在熏蒸气体，通风/换气会稀释药效并带出有毒气体")
	}
	return nil
}
