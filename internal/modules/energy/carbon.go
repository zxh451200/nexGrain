package energy

import "strings"

// 本文件集中管理「能耗类型 / 计量单位 / 碳排放因子」。业务逻辑只通过 factorOf / toCanonical /
// co2eOf 取因子与换算，不把因子写进聚合或查询里，便于按当地电网因子统一校准。
//
// 重要：下表的因子都是「示例值」，正式投用前必须依据生态环境部《关于发布年度电力二氧化碳排放
// 因子的公告》里的区域/省级电网排放因子，以及本地燃气、热力供应方的实测系数校准；本表只用于
// 粮食仓储能耗碳排的估算与展示，不作为对外碳盘查依据。

// 能耗类型（kind）取值：电 / 水 / 天然气 / 蒸汽 / 柴油。
const (
	KindElectricity = "electricity" // 电
	KindWater       = "water"       // 水
	KindGas         = "gas"         // 天然气
	KindSteam       = "steam"       // 蒸汽
	KindDiesel      = "diesel"      // 柴油
)

// 各能耗类型的 canonical（归一）计量单位。
const (
	UnitKWh = "kW·h"
	UnitTon = "t"
	UnitM3  = "m³"
	UnitL   = "L"
)

// kindOrder 决定 totals 的稳定输出顺序。
var kindOrder = []string{KindElectricity, KindWater, KindGas, KindSteam, KindDiesel}

// canonicalUnits 是各能耗类型的归一单位：录入值先换算到该单位，再套用因子。
var canonicalUnits = map[string]string{
	KindElectricity: UnitKWh,
	KindWater:       UnitTon,
	KindGas:         UnitM3,
	KindSteam:       UnitTon,
	KindDiesel:      UnitL,
}

// kindLabelsZh 只用于异步导出（xlsx）里的可读名称，不是接口文案（接口文案在前端 i18n）。
var kindLabelsZh = map[string]string{
	KindElectricity: "电",
	KindWater:       "水",
	KindGas:         "天然气",
	KindSteam:       "蒸汽",
	KindDiesel:      "柴油",
}

// carbonFactorsKg 是「每 1 个 canonical 单位」的碳排放因子，单位 kgCO₂e（示例值，正式需按当地电网因子校准）：
//
//	electricity  0.5703 kgCO₂e/(kW·h)  来源：生态环境部《2021 年电力二氧化碳排放因子》全国电网平均排放因子 0.5703 tCO₂/MWh
//	water        0.344  kgCO₂e/t       来源：供水 + 污水处理综合的常用缺省值（地域差异大）
//	gas          2.1622 kgCO₂e/m³      来源：天然气燃烧缺省因子约 21.84 tCO₂/TJ，按 35.6 MJ/m³ 折算
//	steam        300    kgCO₂e/t       来源：蒸汽/热力 0.11 tCO₂e/GJ、1 t 蒸汽约 2.76 GJ 折算
//	diesel       2.66   kgCO₂e/L       来源：柴油燃烧缺省因子约 74.1 tCO₂/TJ，按 35.86 MJ/L 折算
var carbonFactorsKg = map[string]float64{
	KindElectricity: 0.5703,
	KindWater:       0.344,
	KindGas:         2.1622,
	KindSteam:       300,
	KindDiesel:      2.66,
}

// factorOf 返回 kind 的碳排放因子，单位 tCO₂e / canonical 单位；未知类型返回 0。
func factorOf(kind string) float64 { return carbonFactorsKg[normKind(kind)] / 1000 }

// canonicalUnit 返回 kind 的归一单位；未知类型返回空串。
func canonicalUnit(kind string) string { return canonicalUnits[normKind(kind)] }

// isKnownKind 报告 kind 是否受支持。
func isKnownKind(kind string) bool { return canonicalUnit(kind) != "" }

// kindLabel 返回导出用的中文名称；未知类型原样返回。
func kindLabel(kind string) string {
	if v, ok := kindLabelsZh[normKind(kind)]; ok {
		return v
	}
	return kind
}

// normKind 归一能耗类型（去空格、转小写）。
func normKind(kind string) string { return strings.ToLower(strings.TrimSpace(kind)) }

// unitAlias 把常见单位写法归一到标准写法（键统一小写）。
var unitAlias = map[string]string{
	"kwh": UnitKWh, "kw·h": UnitKWh, "kw.h": UnitKWh, "kw/h": UnitKWh, "度": UnitKWh, "千瓦时": UnitKWh,
	"mwh": "MWh", "gwh": "GW·h", "gw·h": "GW·h",
	"t": UnitTon, "ton": UnitTon, "tonne": UnitTon, "吨": UnitTon,
	"m3": UnitM3, "m³": UnitM3, "m^3": UnitM3, "立方米": UnitM3, "立方": UnitM3,
	"l": UnitL, "liter": UnitL, "litre": UnitL, "升": UnitL,
	"gj": "GJ", "mj": "MJ",
}

// normalizeUnit 归一单位写法；识别不了的写法 trim 后原样返回。
func normalizeUnit(unit string) string {
	u := strings.TrimSpace(unit)
	if v, ok := unitAlias[strings.ToLower(u)]; ok {
		return v
	}
	return u
}

// unitToCanonical 是「各可录入单位 → canonical 单位」的倍率表；未列出的单位按原值处理。
var unitToCanonical = map[string]map[string]float64{
	KindElectricity: {"MWh": 1000, "GW·h": 1e6},
	KindWater:       {UnitM3: 1, UnitL: 0.001},            // 1 m³ 水 ≈ 1 t
	KindSteam:       {"GJ": 1.0 / 2.76, "MJ": 1.0 / 2760}, // 1 t 蒸汽 ≈ 2.76 GJ
	KindDiesel:      {UnitTon: 1190},                      // 1 t 柴油 ≈ 1190 L（密度约 0.84 kg/L）
}

// toCanonical 把「value + unit」换算成 kind 的 canonical 单位；空单位或识别不了的单位按原值返回。
func toCanonical(kind string, value float64, unit string) float64 {
	k := normKind(kind)
	u := normalizeUnit(unit)
	if u == "" {
		return value
	}
	if cu, ok := canonicalUnits[k]; ok && u == cu {
		return value
	}
	if m, ok := unitToCanonical[k][u]; ok {
		return value * m
	}
	return value
}

// co2eOf 返回一条记录折算后的碳排放，单位 tCO₂e。
func co2eOf(kind string, value float64, unit string) float64 {
	return toCanonical(kind, value, unit) * factorOf(kind)
}
