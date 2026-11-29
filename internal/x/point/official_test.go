package point

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// TestSlaveOf 分机段抽取（device_code 前三段取前两段，不足三段整体返回）。
func TestSlaveOf(t *testing.T) {
	cases := map[string]string{
		"":           "",
		"  ":         "",
		"TC-01-A-01": "TC-01",
		"TC-12-B-09": "TC-12",
		"TH-01-01":   "TH-01",
		"GS-01-CO2":  "GS-01",
		"CAM-01":     "CAM-01",
		"sim-1":      "sim-1",
	}
	for in, want := range cases {
		if got := SlaveOf(in); got != want {
			t.Fatalf("SlaveOf(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestValidateCapacityLimit 分机容量校验：默认上限 512、按分机聚合、超限报出分机键。
func TestValidateCapacityLimit(t *testing.T) {
	// 恰好 512 个：通过。
	atLimit := make([]Point, 0, MaxSensorsPerSlave)
	for i := 1; i <= MaxSensorsPerSlave; i++ {
		atLimit = append(atLimit, Point{DeviceCode: fmt.Sprintf("TC-01-A-%03d", i)})
	}
	if err := ValidateCapacity(atLimit); err != nil {
		t.Fatalf("512 个应通过，实际 %v", err)
	}
	// 513 个：超限，报出分机键 TC-01。
	over := append(append([]Point{}, atLimit...), Point{DeviceCode: "TC-01-A-513"})
	err := ValidateCapacity(over)
	if err == nil || !strings.Contains(err.Error(), "超出容量上限") || !strings.Contains(err.Error(), "TC-01") {
		t.Fatalf("513 个应报超容量且含分机键，实际 %v", err)
	}
	// 多个分机各自不超限：通过。
	mixed := []Point{{DeviceCode: "TC-01-A-01"}, {DeviceCode: "TC-02-A-01"}, {DeviceCode: "GS-01-CO2"}}
	if err := ValidateCapacity(mixed); err != nil {
		t.Fatalf("各分机均未超限应通过，实际 %v", err)
	}
	if err := ValidateCapacityLimit(mixed, 1); err != nil {
		t.Fatalf("上限 1 且各分机各 1 个，应通过，实际 %v", err)
	}
	// 自定义上限生效：上限 1 而 TC-01 有 2 个 → 报超限。
	if err := ValidateCapacityLimit([]Point{{DeviceCode: "TC-01-A-01"}, {DeviceCode: "TC-01-A-02"}}, 1); err == nil {
		t.Fatal("上限 1 而 TC-01 有 2 个，应报超限")
	}
}

// TestLayerRowColValidateAndFormat 层行列校验/标识/编址与解析往返。
func TestLayerRowColValidateAndFormat(t *testing.T) {
	k := LayerRowCol{Layer: 1, Row: 2, Col: 3}
	if err := k.Validate(); err != nil {
		t.Fatalf("合法坐标不应报错: %v", err)
	}
	if k.String() != "L1R2C3" {
		t.Fatalf("String 期望 L1R2C3，实际 %q", k.String())
	}
	if k.Address() != "layer=1;row=2;col=3" {
		t.Fatalf("Address 不符: %q", k.Address())
	}
	// 兼容带其它 key=value 段的 address。
	got, err := ParseLayerRowCol("slave=1;cable=A;layer=1;row=2;col=3")
	if err != nil || got != k {
		t.Fatalf("解析往返不符: %+v err=%v", got, err)
	}
	if _, err := ParseLayerRowCol("slave=1;cable=A"); err == nil {
		t.Fatal("无 layer/row/col 的地址应报错")
	}
	for _, bad := range []LayerRowCol{{Layer: 0, Row: 1, Col: 1}, {Layer: 1, Row: -1, Col: 1}, {Layer: 1, Row: 1, Col: 0}} {
		if err := bad.Validate(); !errors.Is(err, ErrBadLayerRowCol) {
			t.Fatalf("越界坐标 %+v 应返回 ErrBadLayerRowCol，实际 %v", bad, err)
		}
	}
}

// TestSortLayerRowColOfficialOrder 排序须为官方 1301 示例口径：层→行→列。
func TestSortLayerRowColOfficialOrder(t *testing.T) {
	// 打乱输入，期望排序后与官方示例顺序一致。
	ks := []LayerRowCol{
		{Layer: 2, Row: 1, Col: 1}, {Layer: 1, Row: 2, Col: 3}, {Layer: 1, Row: 1, Col: 2},
		{Layer: 1, Row: 1, Col: 1}, {Layer: 2, Row: 2, Col: 2}, {Layer: 1, Row: 2, Col: 1},
		{Layer: 1, Row: 1, Col: 3}, {Layer: 1, Row: 2, Col: 2}, {Layer: 2, Row: 1, Col: 2},
		{Layer: 2, Row: 2, Col: 1}, {Layer: 2, Row: 1, Col: 3}, {Layer: 2, Row: 2, Col: 3},
	}
	SortLayerRowCol(ks)
	want := []LayerRowCol{
		{1, 1, 1}, {1, 1, 2}, {1, 1, 3}, {1, 2, 1}, {1, 2, 2}, {1, 2, 3},
		{2, 1, 1}, {2, 1, 2}, {2, 1, 3}, {2, 2, 1}, {2, 2, 2}, {2, 2, 3},
	}
	for i := range want {
		if ks[i] != want[i] {
			t.Fatalf("第 %d 位排序不符：实际 %+v，期望 %+v", i, ks[i], want[i])
		}
	}
}

// TestTemperatureItem 官方集合元素格式「温度值,层数,行数,列数」，坏点 -100。
func TestTemperatureItem(t *testing.T) {
	if got := (LayerRowCol{Layer: 1, Row: 1, Col: 1}).TemperatureItem(27.7); got != "27.7,1,1,1" {
		t.Fatalf("元素格式不符: %q", got)
	}
	if got := (LayerRowCol{Layer: 2, Row: 3, Col: 4}).TemperatureItem(BadTempValue); got != "-100,2,3,4" {
		t.Fatalf("坏点元素格式不符: %q", got)
	}
}

// TestValidateCableCode 电缆编号格式（项目约定，官方 LS/T 1813 原文未取得）。
func TestValidateCableCode(t *testing.T) {
	valid := []string{"TC-01-A", "TC-12-AB", "TC-99-Z"}
	for _, c := range valid {
		if err := ValidateCableCode(c); err != nil {
			t.Fatalf("%q 应合法: %v", c, err)
		}
	}
	invalid := []string{"", "TC-1-A", "TC-01-a", "XT-01-A", "TC-01-A-01", "TC-01-ABC"}
	for _, c := range invalid {
		if err := ValidateCableCode(c); err == nil {
			t.Fatalf("%q 应非法", c)
		}
	}
	if err := ValidateCableDeviceCode("TC-01-A-01"); err != nil {
		t.Fatalf("合法测点编码不应报错: %v", err)
	}
	for _, c := range []string{"TC-01-A", "TC-1-A-01", "TC-01-A-0001"} {
		if err := ValidateCableDeviceCode(c); err == nil {
			t.Fatalf("测点编码 %q 应非法", c)
		}
	}
}

// TestCableExpand 电缆展开：数量、编号、编址、顺序。
func TestCableExpand(t *testing.T) {
	c := Cable{Slave: "TC-01", Code: "A", Layers: 2, Rows: 2, Cols: 2}
	if c.FullCode() != "TC-01-A" {
		t.Fatalf("FullCode 不符: %q", c.FullCode())
	}
	pts, err := c.Expand()
	if err != nil {
		t.Fatalf("Expand 出错: %v", err)
	}
	if len(pts) != 8 {
		t.Fatalf("2x2x2 应展开 8 个，实际 %d", len(pts))
	}
	if pts[0].DeviceCode != "TC-01-A-01" || pts[0].Address != "layer=1;row=1;col=1" {
		t.Fatalf("首点不符: %+v", pts[0])
	}
	if pts[7].DeviceCode != "TC-01-A-08" || pts[7].Address != "layer=2;row=2;col=2" {
		t.Fatalf("末点不符: %+v", pts[7])
	}
	// 展开顺序为官方 层→行→列。
	wantSeq := []LayerRowCol{{1, 1, 1}, {1, 1, 2}, {1, 2, 1}, {1, 2, 2}, {2, 1, 1}, {2, 1, 2}, {2, 2, 1}, {2, 2, 2}}
	for i := range wantSeq {
		if pts[i].LayerRowCol != wantSeq[i] {
			t.Fatalf("第 %d 点顺序不符：实际 %+v 期望 %+v", i, pts[i].LayerRowCol, wantSeq[i])
		}
	}
}

// TestCableValidateRejects 电缆规格非法（层行列越界、超容量、编号非法）。
func TestCableValidateRejects(t *testing.T) {
	if err := (Cable{Slave: "TC-01", Code: "A", Layers: 0, Rows: 1, Cols: 1}).Validate(); !errors.Is(err, ErrBadLayerRowCol) {
		t.Fatalf("层数 0 应报 ErrBadLayerRowCol，实际 %v", err)
	}
	if err := (Cable{Slave: "TC-01", Code: "a", Layers: 1, Rows: 1, Cols: 1}).Validate(); err == nil {
		t.Fatal("电缆段小写应报编号非法")
	}
	over := Cable{Slave: "TC-01", Code: "A", Layers: 1, Rows: 1, Cols: MaxSensorsPerSlave + 1}
	if err := over.Validate(); err == nil || !strings.Contains(err.Error(), "超过单分机容量上限") {
		t.Fatalf("超容量应报错，实际 %v", err)
	}
	if _, err := over.Expand(); err == nil {
		t.Fatal("Expand 对超容量规格应报错")
	}
}

// TestParseCSVWithRulesCapacity 走 CSV 导入路径校验容量（反证主用例，见 TestReverseProbe）。
func TestParseCSVWithRulesCapacity(t *testing.T) {
	csv := buildTemperatureCSV("TC-01-A", MaxSensorsPerSlave+1)
	if _, err := ParseCSVWithRules(strings.NewReader(csv), Rules{}); err == nil || !strings.Contains(err.Error(), "超出容量上限") {
		t.Fatalf("513 点应报超容量，实际 %v", err)
	}
	// 上限放宽后即可导入。
	rows, err := ParseCSVWithRules(strings.NewReader(csv), Rules{MaxSensorsPerSlave: MaxSensorsPerSlave + 1})
	if err != nil {
		t.Fatalf("上限放宽后应通过: %v", err)
	}
	if len(rows) != MaxSensorsPerSlave+1 {
		t.Fatalf("应解析 %d 行，实际 %d", MaxSensorsPerSlave+1, len(rows))
	}
}

// TestParseCSVWithRulesCableFormat 电缆编号格式开关：默认关（放行），开启时拒绝。
func TestParseCSVWithRulesCableFormat(t *testing.T) {
	base := CSVHeaderJoin() + "\n" + "TC-1-A-01,库区,1号仓,temperature,℃,RS485,layer=1;row=1;col=1,-40~125,5m,25\n" +
		"GS-01-CO2,库区,1号仓,co2,ppm,ModbusTCP,ip=1;reg=2,0~5000,1m,1500\n"
	if _, err := ParseCSVWithRules(strings.NewReader(base), Rules{}); err != nil {
		t.Fatalf("默认不强制电缆编号，应通过: %v", err)
	}
	if _, err := ParseCSVWithRules(strings.NewReader(base), Rules{RequireCableCode: true}); err == nil {
		t.Fatal("强制电缆编号时 TC-1-A-01（分机非 2 位）应报错")
	}
	good := CSVHeaderJoin() + "\n" + "TC-01-A-01,库区,1号仓,temperature,℃,RS485,layer=1;row=1;col=1,-40~125,5m,25\n"
	if _, err := ParseCSVWithRules(strings.NewReader(good), Rules{RequireCableCode: true}); err != nil {
		t.Fatalf("合法电缆编号应通过: %v", err)
	}
}

// TestValidateForImportOK 一张合规点表整体通过。
func TestValidateForImportOK(t *testing.T) {
	rows := []Point{
		{DeviceCode: "TC-01-A-01", Address: "layer=1;row=1;col=1"},
		{DeviceCode: "TC-01-A-02", Address: "layer=1;row=1;col=2"},
		{DeviceCode: "GS-01-CO2", Address: "ip=192.168.1.11;reg=0x0002"},
	}
	if err := ValidateForImport(rows, Rules{RequireCableCode: true}); err != nil {
		t.Fatalf("合规点表应通过: %v", err)
	}
}

// TestReverseProbe 反证：构造违反官方规则的点表，确认校验如实报错，且合规表放行。
func TestReverseProbe(t *testing.T) {
	// 反例 1：单分机测点超容量（513 > LS/T 1810-2017 5.7.1 下限 512）。
	overCapacity := buildTemperatureCSV("TC-01-A", MaxSensorsPerSlave+1)
	_, err := ParseCSVWithRules(strings.NewReader(overCapacity), Rules{})
	if err == nil {
		t.Fatal("[反证1] 分机超容量点表竟通过导入校验")
	}
	if !strings.Contains(err.Error(), "超出容量上限") || !strings.Contains(err.Error(), "TC-01") {
		t.Fatalf("[反证1] 错误信息应点明超容量分机，实际 %v", err)
	}
	t.Logf("[反证1] 分机超容量被如实拒绝: %v", err)

	// 反例 2：层行列越界（层数 0）。
	badCable := Cable{Slave: "TC-01", Code: "A", Layers: 0, Rows: 2, Cols: 2}
	if _, err := badCable.Expand(); !errors.Is(err, ErrBadLayerRowCol) {
		t.Fatalf("[反证2] 层数 0 应报 ErrBadLayerRowCol，实际 %v", err)
	}
	if _, err := ParseLayerRowCol("layer=0;row=2;col=2"); !errors.Is(err, ErrBadLayerRowCol) {
		t.Fatalf("[反证2] 地址 layer=0 应报 ErrBadLayerRowCol，实际 %v", err)
	}
	t.Log("[反证2] 层行列越界被如实拒绝")

	// 反例 3：电缆编号非法（开启格式校验）。
	badCode := CSVHeaderJoin() + "\n" + "TC-1-A-01,库区,1号仓,temperature,℃,RS485,layer=1;row=1;col=1,-40~125,5m,25\n"
	if _, err := ParseCSVWithRules(strings.NewReader(badCode), Rules{RequireCableCode: true}); err == nil {
		t.Fatal("[反证3] 电缆编号 TC-1-A-01 应报错")
	}
	t.Log("[反证3] 电缆编号非法被如实拒绝")

	// 合规表放行（对照，证明不是「一律报错」）。
	good := CSVHeaderJoin() + "\n" + "TC-01-A-01,库区,1号仓,temperature,℃,RS485,layer=1;row=1;col=1,-40~125,5m,25\n" +
		"GS-01-CO2,库区,1号仓,co2,ppm,ModbusTCP,ip=1;reg=2,0~5000,1m,1500\n"
	rows, err := ParseCSVWithRules(strings.NewReader(good), Rules{RequireCableCode: true})
	if err != nil {
		t.Fatalf("合规点表应通过: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("合规点表应解析 2 行，实际 %d", len(rows))
	}
}

// buildTemperatureCSV 造一张同一分机 n 个测温点的点表（device_code = <电缆前缀>-<n>）。
func buildTemperatureCSV(cablePrefix string, n int) string {
	var b strings.Builder
	b.WriteString(CSVHeaderJoin())
	b.WriteByte('\n')
	for i := 1; i <= n; i++ {
		b.WriteString(fmt.Sprintf("%s-%03d,库区,1号仓,temperature,℃,RS485,layer=1;row=1;col=%d,-40~125,5m,25", cablePrefix, i, i))
		b.WriteByte('\n')
	}
	return b.String()
}

// CSVHeaderJoin 返回逗号连接的点表模板表头（便于在测试里拼 CSV）。
func CSVHeaderJoin() string { return strings.Join(CSVHeader, ",") }
