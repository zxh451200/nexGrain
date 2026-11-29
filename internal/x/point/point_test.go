package point

import (
	"errors"
	"strings"
	"testing"
)

const header = "device_code,zone,warehouse,point_type,unit,protocol,address,range,interval,alarm_high\n"

// TestParseCSVHappy 表头 + 两行数据：字段按列名映射、trim、alarm_high 解析、默认启用。
func TestParseCSVHappy(t *testing.T) {
	csv := header +
		" TC-01-A-01 , 青岛库区 , 1号仓 , temperature , ℃ , RS485 , slave=1;reg=0x0000 , -40~125 , 5m , 25 \n" +
		"GS-01-CO2,青岛库区,1号仓,co2,ppm,ModbusTCP,ip=192.168.1.11;reg=0x0002,0~5000,1m,\n"
	rows, err := ParseCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("ParseCSV 出错: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("期望 2 行，实际 %d", len(rows))
	}
	p := rows[0]
	if p.DeviceCode != "TC-01-A-01" || p.Zone != "青岛库区" || p.Warehouse != "1号仓" || p.PointType != "temperature" {
		t.Fatalf("首行映射不符: %+v", p)
	}
	if p.ValueRange != "-40~125" || p.Interval != "5m" {
		t.Fatalf("range / interval 列名应映射到 ValueRange / Interval: %+v", p)
	}
	if p.AlarmHigh == nil || *p.AlarmHigh != 25 {
		t.Fatalf("AlarmHigh 应为 25，实际 %v", p.AlarmHigh)
	}
	if !p.Enabled {
		t.Fatal("导入的行默认应为启用")
	}
	if rows[1].AlarmHigh != nil {
		t.Fatalf("alarm_high 为空应为 nil，实际 %v", *rows[1].AlarmHigh)
	}
}

// TestParseCSVBOMAndColumnOrder 兼容 UTF-8 BOM、列序打乱、多余列与空行。
func TestParseCSVBOMAndColumnOrder(t *testing.T) {
	csv := "\ufeffpoint_type,device_code,unit,备注\n" +
		"humidity,TH-01-01,%,随便写\n" +
		",,\n" +
		"co2,GS-01-CO2,ppm,x\n"
	rows, err := ParseCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("ParseCSV 出错: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("空行应被跳过，期望 2 行，实际 %d", len(rows))
	}
	if rows[0].DeviceCode != "TH-01-01" || rows[0].PointType != "humidity" || rows[0].Unit != "%" {
		t.Fatalf("列序打乱后应仍按列名匹配: %+v", rows[0])
	}
	if rows[1].DeviceCode != "GS-01-CO2" {
		t.Fatalf("第二行不符: %+v", rows[1])
	}
}

// TestParseCSVErrors 覆盖各类非法输入。
func TestParseCSVErrors(t *testing.T) {
	cases := []struct {
		name string
		csv  string
		want string
	}{
		{name: "空内容", csv: "", want: "点表为空"},
		{name: "只有表头", csv: header, want: "点表为空"},
		{name: "缺必填列", csv: "zone,warehouse\n1号仓,1号仓\n", want: "表头缺少必填列"},
		{name: "device_code 为空", csv: header + ",1号仓,1号仓,temperature,℃,RS485,reg=1,,5m,\n", want: "device_code 为空"},
		{name: "point_type 为空", csv: header + "TC-1,1号仓,1号仓,,℃,RS485,reg=1,,5m,\n", want: "point_type 为空"},
		{name: "编码重复", csv: header + "TC-1,a,b,temperature,℃,RS485,r,,5m,\nTC-1,a,b,co2,ppm,MQTT,t,,1m,\n", want: "重复"},
		{name: "alarm_high 非法", csv: header + "TC-1,a,b,temperature,℃,RS485,r,,5m,abc\n", want: "alarm_high 非法"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseCSV(strings.NewReader(tc.csv))
			if err == nil {
				t.Fatal("期望报错")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误信息应含 %q，实际 %q", tc.want, err.Error())
			}
		})
	}
}

// TestParseRowsEmpty 无行时返回 ErrEmpty。
func TestParseRowsEmpty(t *testing.T) {
	if _, err := ParseRows(nil); !errors.Is(err, ErrEmpty) {
		t.Fatalf("期望 ErrEmpty，实际 %v", err)
	}
}

// TestEncodeCSVRoundTrip 编码 -> 解析应还原同一批测点（模板表头可互逆）。
func TestEncodeCSVRoundTrip(t *testing.T) {
	src := []Point{
		{DeviceCode: "TC-1", Zone: "库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "reg=1", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(25), Enabled: true},
		{DeviceCode: "GS-1", PointType: "co2", Unit: "ppm", Protocol: "MQTT", Address: "qc/1/co2", Interval: "1m", Enabled: true},
	}
	var sb strings.Builder
	if err := EncodeCSV(&sb, src); err != nil {
		t.Fatalf("EncodeCSV 出错: %v", err)
	}
	if !strings.HasPrefix(sb.String(), strings.Join(CSVHeader, ",")) {
		t.Fatalf("编码应以模板表头开头，实际 %q", sb.String())
	}
	got, err := ParseCSV(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatalf("回读出错: %v", err)
	}
	if len(got) != 2 || got[0].DeviceCode != "TC-1" || got[0].AlarmHigh == nil || *got[0].AlarmHigh != 25 {
		t.Fatalf("回读不符: %+v", got)
	}
	if got[1].AlarmHigh != nil || got[1].Address != "qc/1/co2" || got[1].Interval != "1m" {
		t.Fatalf("第二行回读不符: %+v", got[1])
	}
}

// TestTemplateCSV 模板含完整表头与示例行，可直接被 ParseCSV 解析。
func TestTemplateCSV(t *testing.T) {
	text := TemplateCSV()
	if !strings.HasPrefix(text, strings.Join(CSVHeader, ",")) {
		t.Fatalf("模板应以表头开头，实际 %q", text)
	}
	rows, err := ParseCSV(strings.NewReader(text))
	if err != nil {
		t.Fatalf("模板应可被解析: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("模板应有 4 行示例，实际 %d", len(rows))
	}
	if rows[0].DeviceCode != "TC-01-A-01" || rows[0].AlarmHigh == nil {
		t.Fatalf("示例行不符: %+v", rows[0])
	}
}

// TestDriverName 协议 -> 驱动名归一化。
func TestDriverName(t *testing.T) {
	cases := map[string]string{
		"":           "",
		"  ":         "",
		"MQTT":       "mqtt",
		"mqtt":       "mqtt",
		"ModbusTCP":  "modbus",
		"Modbus TCP": "modbus",
		"modbus tcp": "modbus",
		"RS485":      "rs485",
		"Modbus/RTU": "rs485",
		"Serial":     "serial",
		"GB28181":    "",
		"video":      "",
	}
	for in, want := range cases {
		if got := DriverName(in); got != want {
			t.Fatalf("DriverName(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestForDriver 只挑启用、有寻址、协议归属该驱动的测点。
func TestForDriver(t *testing.T) {
	rows := []Point{
		{DeviceCode: "M1", PointType: "temperature", Protocol: "ModbusTCP", Address: "ip=1;reg=1", Enabled: true},
		{DeviceCode: "M2", PointType: "temperature", Protocol: "ModbusTCP", Address: "ip=1;reg=2", Enabled: false},
		{DeviceCode: "M3", PointType: "temperature", Protocol: "ModbusTCP", Address: "", Enabled: true},
		{DeviceCode: "Q1", PointType: "co2", Protocol: "MQTT", Address: "qc/1", Enabled: true},
		{DeviceCode: "V1", PointType: "video", Protocol: "GB28181", Address: "channel=1", Enabled: true},
		{DeviceCode: "N1", PointType: "pest_count", Protocol: "", Address: "reg=3", Enabled: true},
	}
	pts := ForDriver(rows, "modbus")
	if len(pts) != 1 || pts[0].Code != "M1" || pts[0].Metric != "temperature" || pts[0].Addr != "ip=1;reg=1" {
		t.Fatalf("modbus 应只取 M1，实际 %+v", pts)
	}
	if got := ForDriver(rows, "mqtt"); len(got) != 1 || got[0].Code != "Q1" {
		t.Fatalf("mqtt 应只取 Q1，实际 %+v", got)
	}
	if got := ForDriver(rows, "serial"); len(got) != 0 {
		t.Fatalf("serial 无归属测点，实际 %+v", got)
	}
}

// TestCountByDriver 只统计可用测点，并按驱动聚合。
func TestCountByDriver(t *testing.T) {
	rows := []Point{
		{DeviceCode: "M1", Protocol: "ModbusTCP", Address: "ip=1;reg=1", Enabled: true},
		{DeviceCode: "M2", Protocol: "ModbusTCP", Address: "ip=1;reg=2", Enabled: true},
		{DeviceCode: "M3", Protocol: "ModbusTCP", Address: "ip=1;reg=3", Enabled: false},
		{DeviceCode: "Q1", Protocol: "MQTT", Address: "qc/1", Enabled: true},
		{DeviceCode: "V1", Protocol: "GB28181", Address: "channel=1", Enabled: true},
	}
	got := CountByDriver(rows)
	if got["modbus"] != 2 || got["mqtt"] != 1 {
		t.Fatalf("统计不符: %+v", got)
	}
	if _, ok := got[""]; ok {
		t.Fatalf("空协议不应计数: %+v", got)
	}
}

// TestPointTableName 业务表名合规（非 sys_ / plg_ 前缀）。
func TestPointTableName(t *testing.T) {
	name := Point{}.TableName()
	if name != "device_point" {
		t.Fatalf("TableName 期望 device_point，实际 %q", name)
	}
}

// TestPointDriverPoint 单点映射。
func TestPointDriverPoint(t *testing.T) {
	p := Point{DeviceCode: "TC-1", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "reg=1"}
	d := p.DriverPoint()
	if d.Code != "TC-1" || d.Metric != "temperature" || d.Unit != "℃" || d.Addr != "reg=1" {
		t.Fatalf("映射不符: %+v", d)
	}
	if p.DriverName() != "rs485" {
		t.Fatalf("DriverName 期望 rs485，实际 %q", p.DriverName())
	}
}
