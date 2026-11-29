package base

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// 本文件实现「本地仓储设施标识编码生成器」（LS/T 1714-2018《粮油仓储设施标识编码规则》）。
//
// 规则来源（归档原文，不编造）：
//   - docs-biz/_extract/10_仓储设施标识编码.txt（LS/T 1714-2018 渲染 OCR，数字/位数可靠，个别中文可能识别有误）；
//   - docs-biz/_extract/01_数据互通共享技术规范2020.txt 7.1.1.2～7.1.1.5（上报接口字段长度口径）；
//   - 已整理差异见 docs-biz/02 §5、docs-biz/05 §8.5、docs-biz/10 §4.2。
//
// 位数口径：
//   - 仓储企业代码：18 位统一社会信用代码（GB 32100；数字 + 大写字母，不含 I/O/S/V/Z）。
//   - 库区代码 = 企业代码(18) + 库区顺序码(3)。
//   - 仓房代码 = 库区代码 + 仓房顺序码（LS/T 1714 原版 3 位；2020 上报接口 4 位）。
//   - 廒间代码 = 仓房代码 + 廒间顺序码(3)。
//   - 货位代码 = 廒间代码 + 货位顺序码(2)。
//
// 两代口径（仅仓房段位数不同，廒间/货位长度随之变化）：
//   - ModeLST1714       库区 21 / 仓房 24 / 廒间 27 / 货位 29（LS/T 1714-2018 原版）。
//   - ModeInterface2020 库区 21 / 仓房 25 / 廒间 28 / 货位 30（数据互通共享技术规范 2020 上报接口）。
//
// 纯函数、无副作用、不落库、不写审计。

// 口径标识。
const (
	ModeLST1714       = "ls-t-1714"
	ModeInterface2020 = "interface-2020"
)

// 段错误类别，可用 errors.Is 断言（由 *CodeError 包装）。
var (
	ErrMissing   = errors.New("code.missing")    // 空 / 缺参
	ErrBadLength = errors.New("code.bad_length") // 位数不符或超过该段位数
	ErrBadChars  = errors.New("code.bad_chars")  // 字符集非法
	ErrRange     = errors.New("code.range")      // 取值越界
	ErrMode      = errors.New("code.mode")       // 未知口径
)

// CodeError 带出错字段与类别，便于调用方与测试精确定位。
type CodeError struct {
	Field string // enterprise / area / house / room / location / mode
	Class error  // 见 ErrXxx
	Msg   string
}

func (e *CodeError) Error() string { return e.Field + ": " + e.Msg }

// Unwrap 暴露类别，支持 errors.Is(err, ErrXxx)。
func (e *CodeError) Unwrap() error { return e.Class }

func codeErr(field string, class error, msg string) error {
	return &CodeError{Field: field, Class: class, Msg: msg}
}

const (
	enterpriseLen   = 18 // 统一社会信用代码位数（GB 32100）
	areaWidth       = 3  // 库区顺序码位数
	houseWidthLST   = 3  // 仓房顺序码位数（LS/T 1714-2018 原版）
	houseWidthIface = 4  // 仓房顺序码位数（2020 上报接口，不足 4 位第 1 位补 0）
	roomWidth       = 3  // 廒间顺序码位数
	locationWidth   = 2  // 货位顺序码位数
)

// usccChars 是统一社会信用代码允许字符集：0-9 + A-Z 去掉 I/O/S/V/Z。
const usccChars = "0123456789ABCDEFGHJKLMNPQRTUWXY"

// CodeSegments 是一次生成的输入；Mode 为空时按 ModeLST1714。
type CodeSegments struct {
	Enterprise string `json:"enterprise"`
	Area       string `json:"area"`
	House      string `json:"house"`
	Room       string `json:"room"`
	Location   string `json:"location"`
	Mode       string `json:"mode"`
}

// GeneratedCodes 是生成的四级标识；Lengths 给出各段实际长度，便于前端展示口径。
type GeneratedCodes struct {
	Mode     string         `json:"mode"`
	Area     string         `json:"area"`
	House    string         `json:"house"`
	Room     string         `json:"room"`
	Location string         `json:"location"`
	Lengths  map[string]int `json:"lengths"`
}

// houseWidthOf 返回该口径仓房顺序码位数；未知口径返回 false。
func houseWidthOf(mode string) (int, bool) {
	switch mode {
	case ModeLST1714:
		return houseWidthLST, true
	case ModeInterface2020:
		return houseWidthIface, true
	default:
		return 0, false
	}
}

// hasOnlyDigits 判断是否非空的纯数字串。
func hasOnlyDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// zpad 以宽度 width 左补零。
func zpad(n, width int) string { return fmt.Sprintf("%0*d", width, n) }

// seqValue 校验顺序码段并返回定宽（左补零）字符串；[min,max] 为允许取值（含端点）。
func seqValue(field, raw string, width, min, max int) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", codeErr(field, ErrMissing, "缺少 "+field+" 顺序码")
	}
	if !hasOnlyDigits(s) {
		return "", codeErr(field, ErrBadChars, field+" 顺序码只能是数字: "+s)
	}
	if len(s) > width {
		return "", codeErr(field, ErrBadLength, fmt.Sprintf("%s 顺序码超过 %d 位: %s", field, width, s))
	}
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	if n < min || n > max {
		return "", codeErr(field, ErrRange, fmt.Sprintf("%s 顺序码取值应在 %s–%s 之间: %s", field, zpad(min, width), zpad(max, width), s))
	}
	return zpad(n, width), nil
}

// validateEnterprise 校验企业代码：18 位、字符集合法（保留原样，不改大小写）。
func validateEnterprise(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", codeErr("enterprise", ErrMissing, "缺少企业代码")
	}
	if len(s) != enterpriseLen {
		return "", codeErr("enterprise", ErrBadLength, fmt.Sprintf("企业代码应为 %d 位，实际 %d 位", enterpriseLen, len(s)))
	}
	for _, r := range s {
		if !strings.ContainsRune(usccChars, r) {
			return "", codeErr("enterprise", ErrBadChars, "企业代码含非法字符: "+string(r))
		}
	}
	return s, nil
}

// GenerateCodes 按口径生成 库区 / 仓房 / 廒间 / 货位 四级标识。
func GenerateCodes(seg CodeSegments) (*GeneratedCodes, error) {
	mode := strings.TrimSpace(seg.Mode)
	if mode == "" {
		mode = ModeLST1714
	}
	houseW, ok := houseWidthOf(mode)
	if !ok {
		return nil, codeErr("mode", ErrMode, "未知口径: "+mode)
	}
	houseMax := 999
	if houseW == houseWidthIface {
		houseMax = 9999
	}
	ent, err := validateEnterprise(seg.Enterprise)
	if err != nil {
		return nil, err
	}
	area, err := seqValue("area", seg.Area, areaWidth, 0, 999)
	if err != nil {
		return nil, err
	}
	house, err := seqValue("house", seg.House, houseW, 1, houseMax)
	if err != nil {
		return nil, err
	}
	room, err := seqValue("room", seg.Room, roomWidth, 0, 999)
	if err != nil {
		return nil, err
	}
	location, err := seqValue("location", seg.Location, locationWidth, 1, 99)
	if err != nil {
		return nil, err
	}
	areaCode := ent + area
	houseCode := areaCode + house
	roomCode := houseCode + room
	locationCode := roomCode + location
	return &GeneratedCodes{
		Mode:     mode,
		Area:     areaCode,
		House:    houseCode,
		Room:     roomCode,
		Location: locationCode,
		Lengths: map[string]int{
			"area":     len(areaCode),
			"house":    len(houseCode),
			"room":     len(roomCode),
			"location": len(locationCode),
		},
	}, nil
}

// CodeSpecSegment 描述一个段的位数与取值范围（供 /bases/codes/spec 与前端展示）。
type CodeSpecSegment struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Min     string `json:"min"`
	Max     string `json:"max"`
	Charset string `json:"charset"`
	Note    string `json:"note"`
}

// CodeSpecMode 描述一种口径下各段的位数与合计长度。
type CodeSpecMode struct {
	Mode       string         `json:"mode"`
	Standard   string         `json:"standard"`
	HouseWidth int            `json:"houseWidth"`
	Widths     map[string]int `json:"widths"`
	Lengths    map[string]int `json:"lengths"`
}

// CodeSpec 是 /bases/codes/spec 的响应：口径说明（各段位数/取值/两代差异/存疑项）。
type CodeSpec struct {
	Source      string            `json:"source"`
	Enterprise  CodeSpecSegment   `json:"enterprise"`
	Segments    []CodeSpecSegment `json:"segments"`
	Modes       []CodeSpecMode    `json:"modes"`
	Differences []string          `json:"differences"`
	OpenItems   []string          `json:"openItems"`
}

// codeSpecSource 是口径出处（归档原文，不编造）。
const codeSpecSource = "LS/T 1714-2018《粮油仓储设施标识编码规则》（docs-biz/_extract/10_仓储设施标识编码.txt）；《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）2020 版》7.1.1.2～7.1.1.5（docs-biz/_extract/01_数据互通共享技术规范2020.txt）"

// modeSpec 组装一种口径的段位数与合计长度。
func modeSpec(mode, standard string, houseW int) CodeSpecMode {
	widths := map[string]int{"area": areaWidth, "house": houseW, "room": roomWidth, "location": locationWidth}
	lengths := map[string]int{
		"area":     enterpriseLen + areaWidth,
		"house":    enterpriseLen + areaWidth + houseW,
		"room":     enterpriseLen + areaWidth + houseW + roomWidth,
		"location": enterpriseLen + areaWidth + houseW + roomWidth + locationWidth,
	}
	return CodeSpecMode{Mode: mode, Standard: standard, HouseWidth: houseW, Widths: widths, Lengths: lengths}
}

// CodeSpecDoc 返回口径说明（只读、纯数据、不落库）。
func CodeSpecDoc() CodeSpec {
	return CodeSpec{
		Source: codeSpecSource,
		Enterprise: CodeSpecSegment{
			Key: "enterprise", Name: "仓储企业代码", Width: enterpriseLen,
			Min: "", Max: "", Charset: "0-9A-Z（不含 I/O/S/V/Z）",
			Note: "统一社会信用代码（GB 32100）：第 1 位登记管理部门码、第 2 位机构类别码、第 3–8 位行政区划码、第 9–17 位主体标识码、第 18 位校验码。",
		},
		Segments: []CodeSpecSegment{
			{Key: "area", Name: "库区顺序码", Width: areaWidth, Min: zpad(0, areaWidth), Max: zpad(999, areaWidth), Charset: "数字",
				Note: "按 001–999 顺序编码；中储粮总公司所属中心库的本级库区顺序码统一取 000（分库 001–999）。"},
			{Key: "house", Name: "仓房（油罐）顺序码", Width: houseWidthLST, Min: zpad(1, houseWidthLST), Max: zpad(999, houseWidthLST), Charset: "数字",
				Note: "LS/T 1714 原版 3 位（001–999）；2020 上报接口调整为 4 位（不足 4 位第 1 位补 0）。不分仓房类型、油罐最后编码。"},
			{Key: "room", Name: "廒间顺序码", Width: roomWidth, Min: zpad(0, roomWidth), Max: zpad(999, roomWidth), Charset: "数字",
				Note: "无廒间取 001；立筒仓/星仓取 001；简易囤/简易仓/罩棚取 999；油罐取值见存疑项。"},
			{Key: "location", Name: "货位顺序码", Width: locationWidth, Min: zpad(1, locationWidth), Max: zpad(99, locationWidth), Charset: "数字",
				Note: "按 01–99 顺序编码；一仓房不区分货位取 01。"},
		},
		Modes: []CodeSpecMode{
			modeSpec(ModeLST1714, "LS/T 1714-2018 原版", houseWidthLST),
			modeSpec(ModeInterface2020, "数据互通共享技术规范 2020（1103/1104/1105 上报接口）", houseWidthIface),
		},
		Differences: []string{
			"仓房（油罐）顺序码位数：LS/T 1714-2018 原版 3 位 → 仓房 24 位；2020 上报接口 4 位（不足 4 位第 1 位补 0）→ 仓房 25 位。",
			"仓房段位数变化使廒间/货位长度随之变化：LS/T 原版 廒间 27 / 货位 29；2020 接口 廒间 28 / 货位 30。",
			"库区段（21 位）、廒间段（3 位）、货位段（2 位）两代一致，仅仓房段位数不同。",
		},
		OpenItems: []string{
			"廒间（油罐）取值存疑：归档 OCR 原文为 000，docs-biz/10 §4.2 转录为 001，待甲方确认；本轮不固化该取值。",
			"简易囤/简易仓/罩棚廒间取值存疑：OCR 原文为 999（docs-biz/10 记作「草棚」，存在识别差异），待甲方复核。",
			"中储粮总公司所属中心库本级库区顺序码取 000 为原文特例；本生成器按 000–999 放行，是否允许由业务口径决定。",
			"报文字段长度两代并存：实际以省级平台现行要求为准（kqdm 21 / cfdm 25 / ajdh 28 / hwdm 30 为 2020 上报口径）。",
		},
	}
}

// parseCodeSegments 从查询参数取生成输入（enterprise/area/house/room/location/mode）。
func parseCodeSegments(c *gin.Context) CodeSegments {
	return CodeSegments{
		Enterprise: c.Query("enterprise"),
		Area:       c.Query("area"),
		House:      c.Query("house"),
		Room:       c.Query("room"),
		Location:   c.Query("location"),
		Mode:       c.Query("mode"),
	}
}

// CodeSpec GET /bases/codes/spec：口径说明（只读，权限沿用 base:list；不落库、不写审计）。
func (h *Handler) CodeSpec(c *gin.Context) {
	response.OK(c, CodeSpecDoc())
}

// CodePreview GET /bases/codes/preview：干跑生成四级标识（只读，权限沿用 base:list；不落库、不写审计）。
func (h *Handler) CodePreview(c *gin.Context) {
	codes, err := GenerateCodes(parseCodeSegments(c))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	response.OK(c, codes)
}
