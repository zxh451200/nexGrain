// Package point 定义设备测点（点表）的统一模型与 CSV 编解码。
//
// 职责边界：device 模块负责持久化（业务表 device_point）与导入 / 导出；
// graincond 采集侧把「启用 + 有寻址 + 协议归属该驱动」的测点装载成 driver.Point 交给协议驱动读取。
// 字段与 CSV 表头口径见 docs-biz/05-点表模板.md。
package point

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"nextgrain--git/core/database"
	"nextgrain--git/internal/x/driver"
)

// Point 对应业务表 device_point：一个 device_code 一个物理测点。
//
// 列名说明：range / interval 在多数引擎里是保留字，落库分别用 value_range / sample_interval；
// 对外的 CSV 表头与接口字段仍按点表模板的 range / interval 命名。
type Point struct {
	database.TenantModel
	DeviceCode string   `gorm:"column:device_code" json:"deviceCode"`
	Zone       string   `gorm:"column:zone" json:"zone"`
	Warehouse  string   `gorm:"column:warehouse" json:"warehouse"`
	PointType  string   `gorm:"column:point_type" json:"pointType"`
	Unit       string   `gorm:"column:unit" json:"unit"`
	Protocol   string   `gorm:"column:protocol" json:"protocol"`
	Address    string   `gorm:"column:address" json:"address"`
	ValueRange string   `gorm:"column:value_range" json:"range"`
	Interval   string   `gorm:"column:sample_interval" json:"interval"`
	AlarmHigh  *float64 `gorm:"column:alarm_high" json:"alarmHigh"`
	Enabled    bool     `gorm:"column:enabled" json:"enabled"`
}

// TableName 返回业务表名（非 sys_ / plg_ 前缀，合规）。
func (Point) TableName() string { return "device_point" }

// CSVHeader 是点表模板表头，顺序即模板列序；解析时按列名匹配，与列序无关。
var CSVHeader = []string{"device_code", "zone", "warehouse", "point_type", "unit", "protocol", "address", "range", "interval", "alarm_high"}

// ErrEmpty 表示点表没有数据行。
var ErrEmpty = errors.New("point: 点表为空")

// ParseCSV 解析点表 CSV：首行表头（按列名匹配，大小写不敏感，兼容 UTF-8 BOM 与空行）。
// 必填列为 device_code 与 point_type；同一文件内 device_code 不得重复；alarm_high 可空。
func ParseCSV(r io.Reader) ([]Point, error) {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("point: CSV 解析失败: %w", err)
	}
	return ParseRows(rows)
}

// ParseRows 解析已拆好的二维表（首行为表头），便于同时服务 CSV 与表格型导入。
func ParseRows(rows [][]string) ([]Point, error) {
	if len(rows) == 0 {
		return nil, ErrEmpty
	}
	head := append([]string(nil), rows[0]...)
	if len(head) > 0 {
		head[0] = strings.TrimPrefix(strings.TrimSpace(head[0]), "\ufeff")
	}
	idx := make(map[string]int, len(head))
	for i, h := range head {
		idx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, col := range []string{"device_code", "point_type"} {
		if _, ok := idx[col]; !ok {
			return nil, fmt.Errorf("point: 表头缺少必填列 %q", col)
		}
	}
	out := make([]Point, 0, len(rows)-1)
	seen := make(map[string]int, len(rows)-1)
	for n, row := range rows[1:] {
		line := n + 2 // 1-based 行号：首行是表头
		if isBlankRow(row) {
			continue
		}
		code := cell(row, idx, "device_code")
		ptype := cell(row, idx, "point_type")
		if code == "" {
			return nil, fmt.Errorf("point: 第 %d 行 device_code 为空", line)
		}
		if ptype == "" {
			return nil, fmt.Errorf("point: 第 %d 行 point_type 为空", line)
		}
		if prev, dup := seen[code]; dup {
			return nil, fmt.Errorf("point: 第 %d 行 device_code %q 与第 %d 行重复", line, code, prev)
		}
		seen[code] = line
		high, err := parseAlarmHigh(cell(row, idx, "alarm_high"))
		if err != nil {
			return nil, fmt.Errorf("point: 第 %d 行 alarm_high 非法: %w", line, err)
		}
		out = append(out, Point{
			DeviceCode: code,
			Zone:       cell(row, idx, "zone"),
			Warehouse:  cell(row, idx, "warehouse"),
			PointType:  ptype,
			Unit:       cell(row, idx, "unit"),
			Protocol:   cell(row, idx, "protocol"),
			Address:    cell(row, idx, "address"),
			ValueRange: cell(row, idx, "range"),
			Interval:   cell(row, idx, "interval"),
			AlarmHigh:  high,
			Enabled:    true,
		})
	}
	if len(out) == 0 {
		return nil, ErrEmpty
	}
	return out, nil
}

// EncodeCSV 按模板表头写出点表，与 ParseCSV 互逆，便于导出 / 回填 Excel。
func EncodeCSV(w io.Writer, rows []Point) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(CSVHeader); err != nil {
		return err
	}
	for _, p := range rows {
		if err := cw.Write([]string{
			p.DeviceCode, p.Zone, p.Warehouse, p.PointType, p.Unit,
			p.Protocol, p.Address, p.ValueRange, p.Interval, formatAlarmHigh(p.AlarmHigh),
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// TemplateCSV 返回点表模板（表头 + 示例行，示例取自 docs-biz/05-点表模板.md §2）。
func TemplateCSV() string {
	samples := []Point{
		{DeviceCode: "TC-01-A-01", Zone: "青岛库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "slave=1;reg=0x0000", ValueRange: "-40~125", Interval: "5m", AlarmHigh: ptr(25)},
		{DeviceCode: "TH-01-01", Zone: "青岛库区", Warehouse: "1号仓", PointType: "humidity", Unit: "%", Protocol: "ModbusTCP", Address: "ip=192.168.1.10;unit=2;reg=0x0100", ValueRange: "0~100", Interval: "5m", AlarmHigh: ptr(75)},
		{DeviceCode: "GS-01-CO2", Zone: "青岛库区", Warehouse: "1号仓", PointType: "co2", Unit: "ppm", Protocol: "ModbusTCP", Address: "ip=192.168.1.11;reg=0x0002", ValueRange: "0~5000", Interval: "1m", AlarmHigh: ptr(1500)},
		{DeviceCode: "GS-01-PH3", Zone: "青岛库区", Warehouse: "1号仓", PointType: "ph3", Unit: "ppm", Protocol: "MQTT", Address: "qc/grain/1/ph3", ValueRange: "0~10", Interval: "1m", AlarmHigh: ptr(1)},
	}
	var sb strings.Builder
	_ = EncodeCSV(&sb, samples)
	return sb.String()
}

// DriverPoint 把测点映射为驱动寻址单元：Code=device_code、Metric=point_type、Addr=address。
func (p Point) DriverPoint() driver.Point {
	return driver.Point{Code: p.DeviceCode, Metric: p.PointType, Unit: p.Unit, Addr: p.Address}
}

// DriverName 返回测点协议对应的驱动名（见 DriverName）。
func (p Point) DriverName() string { return DriverName(p.Protocol) }

// DriverName 是协议列到驱动名的归一化（大小写不敏感、子串匹配）：
// MQTT -> mqtt；Serial / 原生串口 -> serial；Modbus TCP -> modbus；RS485 / Modbus RTU -> rs485；
// 其余（如 GB28181 视频通道、空协议）返回空串——不由轮询驱动采集。
func DriverName(protocol string) string {
	s := strings.ToLower(strings.TrimSpace(protocol))
	switch {
	case s == "":
		return ""
	case strings.Contains(s, "mqtt"):
		return "mqtt"
	case strings.Contains(s, "serial"):
		return "serial"
	case strings.Contains(s, "modbus") && strings.Contains(s, "tcp"):
		return "modbus"
	case strings.Contains(s, "rs485"), strings.Contains(s, "modbus"):
		return "rs485"
	}
	return ""
}

// ForDriver 取「启用 + 有寻址 + 协议归属该驱动」的测点并映射为 driver.Point（采集侧装载）。
// 协议为空或归属别的驱动的测点一律跳过，避免把 MQTT 地址喂给 Modbus 驱动这类错配。
func ForDriver(rows []Point, name string) []driver.Point {
	out := make([]driver.Point, 0, len(rows))
	for _, p := range rows {
		if !p.Enabled || strings.TrimSpace(p.Address) == "" {
			continue
		}
		if n := p.DriverName(); n == "" || n != name {
			continue
		}
		out = append(out, p.DriverPoint())
	}
	return out
}

// CountByDriver 统计各驱动可用测点数（采集器枚举接口展示用）。
func CountByDriver(rows []Point) map[string]int {
	out := make(map[string]int)
	for _, p := range rows {
		if !p.Enabled || strings.TrimSpace(p.Address) == "" {
			continue
		}
		if n := p.DriverName(); n != "" {
			out[n]++
		}
	}
	return out
}

func cell(row []string, idx map[string]int, col string) string {
	i, ok := idx[col]
	if !ok || i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func isBlankRow(row []string) bool {
	for _, v := range row {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func parseAlarmHigh(s string) (*float64, error) {
	if s == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func formatAlarmHigh(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func ptr(v float64) *float64 { return &v }
