package point

// 本文件按官方原文补点表可落地规则（出处见 docs-biz/05-点表模板.md 第 8 节「官方依据」）：
//   - 13_分机技术要求.txt = LS/T 1810-2017：5.7.1 单分机接入粮情传感器数量不少于 512 个；5.7.2 通讯控制接口宜独立 RS485。
//   - 12/_official_fields_raw/01 = 数据规范 2020 表 7-18：平房仓测点按「层-行-列」，集合元素「温度值,层数,行数,列数」，排序层→行→列。
//   - 15_信息交换接口协议.txt + docs-biz/10 = LS/T 1812-2017：帧起始符/分机地址/命令字/CRC-16/结束符等（见文档，代码不解析帧）。
//   - 10_仓储设施标识编码.txt = LS/T 1714-2018：库区/仓房/廒间/货位编码段长（见文档）。
//   - 52_测温电缆技术要求.txt = LS/T 1813-2017：原文为自定义子集字体，未取得可核对正文 → 编号格式属项目约定，待甲方点表确认。
// 仅用标准库；新增校验均为附加能力，不改动既有 ParseCSV / EncodeCSV 行为。

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// MaxSensorsPerSlave 是单个分机可接入的粮情传感器数量默认上限。
// 出自 LS/T 1810-2017 5.7.1「接入粮情传感器数量不少于 512 个」——官方只给下限口径，
// 故此处以 512 作为默认校验阈值；实际分机容量更高时由调用方按设备规格覆盖。
const MaxSensorsPerSlave = 512

// BadTempValue 是官方温湿度集合约定的坏点值（数据规范 2020 表 7-18：lswdzjh 坏点值为 -100）。
const BadTempValue = -100.0

// SlaveOf 取 device_code 的分机段，用于把测点按分机聚合（容量校验）。
// 约定：device_code 形如 <分机>-<电缆>-<测序>（如 TC-01-A-01）时取前两段（TC-01）；
// 段数不足三段时整体作为分机键（如 CAM-01）。该分段为项目约定，官方未规定 device_code 文本。
func SlaveOf(deviceCode string) string {
	code := strings.TrimSpace(deviceCode)
	if code == "" {
		return ""
	}
	parts := strings.Split(code, "-")
	if len(parts) >= 3 {
		return parts[0] + "-" + parts[1]
	}
	return code
}

// ValidateCapacity 按默认上限校验各分机测点数，超出即报错。
func ValidateCapacity(rows []Point) error { return ValidateCapacityLimit(rows, MaxSensorsPerSlave) }

// ValidateCapacityLimit 按给定上限（limit <= 0 时回落 MaxSensorsPerSlave）校验各分机测点数。
func ValidateCapacityLimit(rows []Point, limit int) error {
	if limit <= 0 {
		limit = MaxSensorsPerSlave
	}
	counts := make(map[string]int, len(rows))
	order := make([]string, 0, len(rows))
	for _, p := range rows {
		slave := SlaveOf(p.DeviceCode)
		if slave == "" {
			continue
		}
		if _, ok := counts[slave]; !ok {
			order = append(order, slave)
		}
		counts[slave]++
	}
	over := make([]string, 0)
	for _, s := range order {
		if counts[s] > limit {
			over = append(over, fmt.Sprintf("%s=%d", s, counts[s]))
		}
	}
	if len(over) > 0 {
		sort.Strings(over)
		return fmt.Errorf("point: 分机测点数超出容量上限 %d（官方 LS/T 1810-2017 5.7.1 单分机不少于 %d 个）: %s", limit, MaxSensorsPerSlave, strings.Join(over, ", "))
	}
	return nil
}

// ErrBadLayerRowCol 表示层/行/列不是正整数。
var ErrBadLayerRowCol = errors.New("point: 层/行/列必须为正整数")

// LayerRowCol 是平房仓测点按官方口径的「层-行-列」编址坐标。
// 官方（数据规范 2020 表 7-18 / LS/T 1811-2017 D.5）规定集合元素为「温度值,层数,行数,列数」且排序层→行→列；
// 但未规定层/行/列的数量与步长——具体值以甲方点表/仓房布点图为准。
type LayerRowCol struct {
	Layer int `json:"layer"`
	Row   int `json:"row"`
	Col   int `json:"col"`
}

// Validate 校验层/行/列均为正整数。
func (k LayerRowCol) Validate() error {
	if k.Layer < 1 || k.Row < 1 || k.Col < 1 {
		return fmt.Errorf("%w: 层=%d 行=%d 列=%d", ErrBadLayerRowCol, k.Layer, k.Row, k.Col)
	}
	return nil
}

// String 返回紧凑标识（项目约定），如 L1R2C3。
func (k LayerRowCol) String() string { return fmt.Sprintf("L%dR%dC%d", k.Layer, k.Row, k.Col) }

// Address 生成点表 address 的层行列编址段（项目约定）：layer=<层>;row=<行>;col=<列>。
// 该文本用于无厂商协议寻址时的点位标识；有协议寻址（如 Modbus 寄存器）时仍按第 4 节写法。
func (k LayerRowCol) Address() string {
	return fmt.Sprintf("layer=%d;row=%d;col=%d", k.Layer, k.Row, k.Col)
}

// TemperatureItem 按官方集合元素格式「温度值,层数,行数,列数」拼一项（坏点值取 BadTempValue）。
func (k LayerRowCol) TemperatureItem(value float64) string {
	return fmt.Sprintf("%s,%d,%d,%d", strconv.FormatFloat(value, 'f', -1, 64), k.Layer, k.Row, k.Col)
}

var reLayerRowColAddr = regexp.MustCompile(`(?:^|;)layer=(\d+);row=(\d+);col=(\d+)(?:;|$)`)

// ParseLayerRowCol 从 address 文本解析层行列编址（兼容前后带其它 key=value 段）。
func ParseLayerRowCol(addr string) (LayerRowCol, error) {
	m := reLayerRowColAddr.FindStringSubmatch(addr)
	if m == nil {
		return LayerRowCol{}, fmt.Errorf("point: 地址 %q 未含 layer/row/col 编址", addr)
	}
	layer, _ := strconv.Atoi(m[1])
	row, _ := strconv.Atoi(m[2])
	col, _ := strconv.Atoi(m[3])
	k := LayerRowCol{Layer: layer, Row: row, Col: col}
	if err := k.Validate(); err != nil {
		return LayerRowCol{}, err
	}
	return k, nil
}

// LessLayerRowCol 是官方排序（层→行→列）的比较器。
func LessLayerRowCol(a, b LayerRowCol) bool {
	if a.Layer != b.Layer {
		return a.Layer < b.Layer
	}
	if a.Row != b.Row {
		return a.Row < b.Row
	}
	return a.Col < b.Col
}

// SortLayerRowCol 就地把坐标按层→行→列升序排列（官方 1301 示例口径）。
func SortLayerRowCol(ks []LayerRowCol) {
	sort.SliceStable(ks, func(i, j int) bool { return LessLayerRowCol(ks[i], ks[j]) })
}

// CableCodePattern 是测温电缆编号格式（项目约定，见 ValidateCableCode 说明）。
var CableCodePattern = regexp.MustCompile(`^TC-\d{2}-[A-Z]{1,2}$`)

// ValidateCableCode 校验测温电缆编号是否命中项目约定格式 TC-<分机2位数字>-<电缆1~2位大写字母>。
// 说明：LS/T 1813-2017（数字测温电缆技术要求）原文文本层为自定义子集字体、本次未取得可核对正文，
// 官方编号规则待甲方点表确认；此格式与点表模板示例（TC-01-A-01）一致，仅为落地校验用的项目约定。
func ValidateCableCode(code string) error {
	if !CableCodePattern.MatchString(strings.TrimSpace(code)) {
		return fmt.Errorf("point: 电缆编号 %q 不符项目约定格式 TC-<分机2位数字>-<电缆1~2位大写字母>（官方 LS/T 1813-2017 编号规则待甲方点表确认）", code)
	}
	return nil
}

// CableDeviceCodePattern 是测温电缆测点 device_code 格式（项目约定）：电缆编号 + 测序号。
var CableDeviceCodePattern = regexp.MustCompile(`^TC-\d{2}-[A-Z]{1,2}-\d{1,3}$`)

// ValidateCableDeviceCode 校验测温电缆测点 device_code（项目约定，同 ValidateCableCode）。
func ValidateCableDeviceCode(code string) error {
	if !CableDeviceCodePattern.MatchString(strings.TrimSpace(code)) {
		return fmt.Errorf("point: 电缆测点 device_code %q 不符项目约定格式 TC-<分机2位数字>-<电缆1~2位大写字母>-<测序1~3位>（官方未明确，待甲方点表确认）", code)
	}
	return nil
}

// Cable 是一条测温电缆的布点规格：分机段 + 电缆段 + 层/行/列数量。
// 层/行/列数量官方未给固定值，须按甲方点表/仓房布点图填写。
type Cable struct {
	Slave  string // 分机段，如 TC-01
	Code   string // 电缆段，如 A
	Layers int    // 层数
	Rows   int    // 每层行数
	Cols   int    // 每行测点数
}

// FullCode 返回电缆编号（分机段-电缆段），如 TC-01-A。
func (c Cable) FullCode() string { return strings.TrimSpace(c.Slave) + "-" + strings.TrimSpace(c.Code) }

// Validate 校验电缆编号格式、层行列规格与展开容量。
func (c Cable) Validate() error {
	if err := ValidateCableCode(c.FullCode()); err != nil {
		return err
	}
	if c.Layers < 1 || c.Rows < 1 || c.Cols < 1 {
		return fmt.Errorf("%w: 电缆 %s 规格 层=%d 行=%d 列=%d", ErrBadLayerRowCol, c.FullCode(), c.Layers, c.Rows, c.Cols)
	}
	total := c.Layers * c.Rows * c.Cols
	if total > MaxSensorsPerSlave {
		return fmt.Errorf("point: 电缆 %s 展开 %d 个测点，超过单分机容量上限 %d（官方 LS/T 1810-2017 5.7.1）", c.FullCode(), total, MaxSensorsPerSlave)
	}
	return nil
}

// CablePoint 是测温电缆展开出的单个测点（只含编号与层行列编址；协议/单位/频率由调用方按现场填写）。
type CablePoint struct {
	DeviceCode string
	Address    string
	LayerRowCol
}

// Expand 按层→行→列展开该电缆的测点序列；device_code = 电缆编号-测序号（如 TC-01-A-01）。
func (c Cable) Expand() ([]CablePoint, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	coords := make([]LayerRowCol, 0, c.Layers*c.Rows*c.Cols)
	for l := 1; l <= c.Layers; l++ {
		for r := 1; r <= c.Rows; r++ {
			for col := 1; col <= c.Cols; col++ {
				coords = append(coords, LayerRowCol{Layer: l, Row: r, Col: col})
			}
		}
	}
	SortLayerRowCol(coords)
	full := c.FullCode()
	out := make([]CablePoint, 0, len(coords))
	for i, k := range coords {
		out = append(out, CablePoint{
			DeviceCode:  fmt.Sprintf("%s-%02d", full, i+1),
			Address:     k.Address(),
			LayerRowCol: k,
		})
	}
	return out, nil
}

// Rules 是点表导入的附加官方规则（零值即只做容量校验，电缆编号格式默认不强制）。
type Rules struct {
	// MaxSensorsPerSlave 单分机测点上限；<=0 时用 MaxSensorsPerSlave(512)。
	MaxSensorsPerSlave int
	// RequireCableCode 为真时，对 TC- 开头的 device_code 强制校验电缆编号格式（项目约定，默认关）。
	RequireCableCode bool
}

func (r Rules) limit() int {
	if r.MaxSensorsPerSlave <= 0 {
		return MaxSensorsPerSlave
	}
	return r.MaxSensorsPerSlave
}

// ValidateForImport 对一批已解析的测点跑官方规则校验：分机容量上限 +（可选）电缆编号格式。
func ValidateForImport(rows []Point, rules Rules) error {
	if err := ValidateCapacityLimit(rows, rules.limit()); err != nil {
		return err
	}
	if rules.RequireCableCode {
		for _, p := range rows {
			if !strings.HasPrefix(strings.TrimSpace(p.DeviceCode), "TC-") {
				continue
			}
			if err := ValidateCableDeviceCode(p.DeviceCode); err != nil {
				return err
			}
		}
	}
	return nil
}

// ParseCSVWithRules 在 ParseCSV 基础上再跑官方规则校验（容量 / 电缆编号），供导入端点直接使用。
func ParseCSVWithRules(r io.Reader, rules Rules) ([]Point, error) {
	rows, err := ParseCSV(r)
	if err != nil {
		return nil, err
	}
	if err := ValidateForImport(rows, rules); err != nil {
		return nil, err
	}
	return rows, nil
}
