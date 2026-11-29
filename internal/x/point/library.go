package point

// 本文件给出「标准点表库」：依据已归档官方标准整理的常见测点类型样例点表，
// 供甲方在其上填写真实分机 / 电缆 / 寄存器寻址（出处见 docs-biz/05-点表模板.md 第 9 节）。
// 全部为**样例**（示例编码与寻址），非真机点表；真机点表与现场联调待甲方提供（P1 前置）。
//   - LS/T 1707.2-2017《粮情检测分类与代码》：测点大类（1 温度 / 2 湿度 / 3 品质 / 4 气体 / 5 害虫）。
//   - LS/T 1813-2017《粮油储藏 粮情测控数字测温电缆技术要求》：分层测温布点。
//   - LS/T 1221-2020《储粮害虫在线监测技术规程》：虫口密度在线监测。
//   - LS/T 1812-2017《粮情测控信息交换接口协议技术要求》：串口 / 以太网寻址与频率。
// 仅用标准库；不改动既有 ParseCSV / EncodeCSV / TemplateCSV 行为。

import (
	"encoding/csv"
	"strings"
)

// LibraryTemplate 是标准点表库里的一组样例点表（按测点类型分组）。
type LibraryTemplate struct {
	Key    string  `json:"key"`
	Name   string  `json:"name"`
	Basis  string  `json:"basis"`
	Points []Point `json:"points"`
}

// Library 返回标准点表库（确定性、无副作用）。同一份库内 device_code 唯一，可整库导入。
func Library() []LibraryTemplate {
	return []LibraryTemplate{
		{
			Key:   "grain-temp",
			Name:  "粮情测温（数字测温电缆）",
			Basis: "LS/T 1707.2-2017 §1 温度检测；LS/T 1813-2017 数字测温电缆；LS/T 1810-2017 分机容量",
			Points: []Point{
				{DeviceCode: "TC-01-A-01", Zone: "示例库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "slave=1;cable=A;layer=1;row=1;col=1", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(25)},
				{DeviceCode: "TC-01-A-02", Zone: "示例库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "slave=1;cable=A;layer=1;row=1;col=2", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(25)},
				{DeviceCode: "TC-01-A-03", Zone: "示例库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "slave=1;cable=A;layer=2;row=1;col=1", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(25)},
				{DeviceCode: "TC-01-B-01", Zone: "示例库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "slave=1;cable=B;layer=1;row=1;col=1", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(25)},
				{DeviceCode: "TA-01-WH", Zone: "示例库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "ModbusTCP", Address: "ip=192.168.1.20;unit=1;reg=0x0000", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(30)},
				{DeviceCode: "TH-01-WH", Zone: "示例库区", Warehouse: "1号仓", PointType: "humidity", Unit: "%", Protocol: "ModbusTCP", Address: "ip=192.168.1.20;unit=1;reg=0x0001", ValueRange: "0~100", Interval: "5m", AlarmHigh: ptr(75)},
			},
		},
		{
			Key:   "gas",
			Name:  "气体检测（PH₃ / CO₂ / O₂ / N₂）",
			Basis: "LS/T 1707.2-2017 §4 气体检测（41 氧气 / 42 二氧化碳 / 44 磷化氢）；LS/T 1812-2017 接口协议",
			Points: []Point{
				{DeviceCode: "GS-01-PH3", Zone: "示例库区", Warehouse: "1号仓", PointType: "ph3", Unit: "ppm", Protocol: "MQTT", Address: "qc/grain/1/ph3", ValueRange: "0~10", Interval: "1m", AlarmHigh: ptr(1)},
				{DeviceCode: "GS-01-CO2", Zone: "示例库区", Warehouse: "1号仓", PointType: "co2", Unit: "ppm", Protocol: "ModbusTCP", Address: "ip=192.168.1.21;reg=0x0002", ValueRange: "0~5000", Interval: "1m", AlarmHigh: ptr(1500)},
				{DeviceCode: "GS-01-O2", Zone: "示例库区", Warehouse: "1号仓", PointType: "o2", Unit: "%", Protocol: "ModbusTCP", Address: "ip=192.168.1.21;reg=0x0003", ValueRange: "0~25", Interval: "1m", AlarmHigh: ptr(21)},
				{DeviceCode: "GS-01-N2", Zone: "示例库区", Warehouse: "1号仓", PointType: "n2", Unit: "%", Protocol: "ModbusTCP", Address: "ip=192.168.1.21;reg=0x0004", ValueRange: "0~100", Interval: "5m", AlarmHigh: nil},
				{DeviceCode: "GS-02-PH3", Zone: "示例库区", Warehouse: "2号仓", PointType: "ph3", Unit: "ppm", Protocol: "RS485", Address: "slave=2;reg=0x0010", ValueRange: "0~10", Interval: "1m", AlarmHigh: ptr(1)},
			},
		},
		{
			Key:   "pest",
			Name:  "虫害在线监测",
			Basis: "LS/T 1707.2-2017 §5 害虫检测（51 种类 / 52 虫口密度 / 53 虫粮等级）；LS/T 1221-2020",
			Points: []Point{
				{DeviceCode: "PE-01-A", Zone: "示例库区", Warehouse: "1号仓", PointType: "pest_count", Unit: "个", Protocol: "MQTT", Address: "qc/grain/1/pest/a", ValueRange: "0~999", Interval: "1h", AlarmHigh: ptr(10)},
				{DeviceCode: "PE-01-B", Zone: "示例库区", Warehouse: "1号仓", PointType: "pest_count", Unit: "个", Protocol: "MQTT", Address: "qc/grain/1/pest/b", ValueRange: "0~999", Interval: "1h", AlarmHigh: ptr(10)},
				{DeviceCode: "PE-02-A", Zone: "示例库区", Warehouse: "2号仓", PointType: "pest_count", Unit: "个", Protocol: "MQTT", Address: "qc/grain/2/pest/a", ValueRange: "0~999", Interval: "1h", AlarmHigh: ptr(10)},
			},
		},
		{
			Key:   "moisture",
			Name:  "在线水分 / 品质",
			Basis: "LS/T 1707.2-2017 §3 粮食品质检测（31 水分）；LS/T 1812-2017 接口协议",
			Points: []Point{
				{DeviceCode: "MS-01-A", Zone: "示例库区", Warehouse: "1号仓", PointType: "moisture", Unit: "%", Protocol: "RS485", Address: "slave=3;reg=0x0020", ValueRange: "8~20", Interval: "30m", AlarmHigh: ptr(14)},
				{DeviceCode: "MS-01-B", Zone: "示例库区", Warehouse: "1号仓", PointType: "moisture", Unit: "%", Protocol: "RS485", Address: "slave=3;reg=0x0021", ValueRange: "8~20", Interval: "30m", AlarmHigh: ptr(14)},
				{DeviceCode: "MS-02-A", Zone: "示例库区", Warehouse: "2号仓", PointType: "moisture", Unit: "%", Protocol: "RS485", Address: "slave=4;reg=0x0020", ValueRange: "8~20", Interval: "30m", AlarmHigh: ptr(14)},
			},
		},
	}
}

// LibraryCSV 把标准点表库导出为 CSV：首列 template 仅作分组标注，
// 其余列与点表模板一致（再导入时按列名匹配，template 列会被忽略）。
func LibraryCSV() string {
	var sb strings.Builder
	cw := csv.NewWriter(&sb)
	_ = cw.Write(append([]string{"template"}, CSVHeader...))
	for _, tpl := range Library() {
		for _, p := range tpl.Points {
			_ = cw.Write(append([]string{tpl.Key},
				p.DeviceCode, p.Zone, p.Warehouse, p.PointType, p.Unit,
				p.Protocol, p.Address, p.ValueRange, p.Interval, formatAlarmHigh(p.AlarmHigh)))
		}
	}
	cw.Flush()
	return sb.String()
}
