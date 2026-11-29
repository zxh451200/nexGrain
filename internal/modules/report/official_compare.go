package report

import (
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// 官方表样 ↔ 甲方盖章正式件 逐字段比对（只读、不落库、不写审计）。
//
// 内置 25 张官方表样（见 official_templates.go）的字段列取自 2020《数据互通共享技术规范》接口字段表；
// 甲方盖章正式件到手后，人工录入 / OCR 成 CSV（或等价的字段行集合）即可用本接口机械比对，
// 把「逐字段核对」从纯手工动作变成一键工具：
//   - matched：字段标识与中文名称都一致
//   - nameDiff：字段标识一致但中文名称不同（我方名称 / 甲方名称对照）
//   - missingInOur：甲方有、我方内置缺
//   - extraInOurs：我方有、甲方缺
//
// 请求体两种形态（可同时给，二者合并）：{"csv":"<甲方件 CSV 文本>"} 或 {"rows":[{table,code,name}]}。
// 响应按内置表样（接口编号）分组，并给出汇总计数 tables / fields / ok / diff。
// 只读派生接口，与 calib 参考模板接口同口径（不落库、不写审计）。

var errOfficialCompareEmpty = errors.New("official compare: 无可比对字段")

// OfficialCompareRow 是待比对的一行甲方字段：表样标识（接口编号 / 表样编号，可空）+ 字段标识 + 中文名称（可空）。
type OfficialCompareRow struct {
	Table string `json:"table"`
	Code  string `json:"code"`
	Name  string `json:"name"`
}

// OfficialCompareRequest 是 POST /report-templates/official/compare 的请求体。
type OfficialCompareRequest struct {
	CSV  string               `json:"csv"`
	Rows []OfficialCompareRow `json:"rows"`
}

// OfficialCompareField 是比对结果里的一条字段引用（我方或甲方）。
type OfficialCompareField struct {
	Table string `json:"table"`
	Code  string `json:"code"`
	Name  string `json:"name"`
}

// OfficialCompareNameDiff 是一条「字段标识一致、中文名称不同」的差异。
type OfficialCompareNameDiff struct {
	Table     string `json:"table"`
	Code      string `json:"code"`
	OurName   string `json:"ourName"`
	TheirName string `json:"theirName"`
}

// OfficialCompareTable 是按表样分组的一组比对结果（四个分组互斥：同一字段只落在一组）。
type OfficialCompareTable struct {
	Table        string                    `json:"table"`
	Name         string                    `json:"name"`
	Matched      []OfficialCompareField    `json:"matched"`
	NameDiff     []OfficialCompareNameDiff `json:"nameDiff"`
	MissingInOur []OfficialCompareField    `json:"missingInOur"`
	ExtraInOurs  []OfficialCompareField    `json:"extraInOurs"`
}

// OfficialCompareSummary 是比对汇总计数：tables 参与比对的表样数、fields 比对字段总数、ok 一致数、diff 差异数。
type OfficialCompareSummary struct {
	Tables int `json:"tables"`
	Fields int `json:"fields"`
	OK     int `json:"ok"`
	Diff   int `json:"diff"`
}

// OfficialCompareResult 是比对结果：汇总 + 按表样分组的差异。
type OfficialCompareResult struct {
	Summary OfficialCompareSummary `json:"summary"`
	Tables  []OfficialCompareTable `json:"tables"`
}

var (
	officialCompareTableDigits = regexp.MustCompile(`\d{4}`)
	officialCompareTableCell   = regexp.MustCompile(`(?i)^(?:official-)?\d{4}$`)
	officialCompareCodeCell    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
)

// officialCompareHeaderRoles 是表头单元格（归一化后）到角色 table / code / name 的精确映射；
// 精确匹配（非子串）故「表样名称」不会误判为字段名称。
var officialCompareHeaderRoles = map[string]string{
	"接口编号": "table", "表样编号": "table", "表样": "table", "接口": "table", "编号": "table", "表样代码": "table",
	"table": "table", "interface": "table", "iface": "table",
	"字段标识": "code", "字段编码": "code", "字段代码": "code", "字段名": "code", "字段": "code", "标识": "code", "字段key": "code",
	"code": "code", "key": "code", "field": "code",
	"中文名称": "name", "字段中文名称": "name", "字段名称": "name", "名称": "name", "name": "name", "title": "name",
}

// toHalfWidth 把全角 ASCII（含全角逗号 / 括号等）与全角空格转为半角，便于统一按半角分割与比对。
func toHalfWidth(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\u3000':
			b.WriteByte(' ')
		case r >= '\uFF01' && r <= '\uFF5E':
			b.WriteRune(r - 0xFEE0)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// normalizeCompareTable 把表样标识（1101 / official-1101 / 表样 1101）归一化成 4 位接口编号；无数字则退化为小写串。
func normalizeCompareTable(s string) string {
	s = strings.ToLower(strings.TrimSpace(toHalfWidth(s)))
	if s == "" {
		return ""
	}
	if m := officialCompareTableDigits.FindString(s); m != "" {
		return m
	}
	return s
}

// normalizeCompareCode 归一化字段标识（全角转半角、去首尾空白、转小写）。
func normalizeCompareCode(s string) string {
	return strings.ToLower(strings.TrimSpace(toHalfWidth(s)))
}

// normalizeCompareName 归一化中文名称（全角转半角、去掉所有空白），用于名称一致性判定。
func normalizeCompareName(s string) string {
	return strings.Join(strings.Fields(toHalfWidth(s)), "")
}

// namesEquivalent 判定我方 / 甲方名称是否一致：甲方未给名称时按一致计（无法判定差异）。
func namesEquivalent(our, their string) bool {
	t := normalizeCompareName(their)
	if t == "" {
		return true
	}
	return normalizeCompareName(our) == t
}

// hasCJK 判定字符串是否含中文（含中文标点），用于无表头时的名称列识别。
func hasCJK(s string) bool {
	for _, r := range s {
		if r >= '\u3000' && r <= '\u9FFF' {
			return true
		}
	}
	return false
}

// compareHeaderRoles 记录表头里 table / code / name 三列的下标（-1 表示未出现）。
type compareHeaderRoles struct {
	table, code, name int
}

// detectCompareHeader 检测一行是否为表头：任一单元格精确命中角色映射即视为表头。
func detectCompareHeader(cells []string) (compareHeaderRoles, bool) {
	roles := compareHeaderRoles{table: -1, code: -1, name: -1}
	found := false
	for i, cell := range cells {
		k := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(toHalfWidth(cell)), " ", ""))
		switch officialCompareHeaderRoles[k] {
		case "table":
			if roles.table < 0 {
				roles.table = i
				found = true
			}
		case "code":
			if roles.code < 0 {
				roles.code = i
				found = true
			}
		case "name":
			if roles.name < 0 {
				roles.name = i
				found = true
			}
		}
	}
	return roles, found
}

// cellAt 取下标处的单元格（越界或未映射返回空串）。
func cellAt(cells []string, idx int) string {
	if idx < 0 || idx >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[idx])
}

// splitCompareCSVLine 按逗号切分一行，兼顾双引号包裹与 "" 转义（容错，不依赖 encoding/csv 的严格校验）。
func splitCompareCSVLine(line string) []string {
	var out []string
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case ch == '"':
			if inQuote && i+1 < len(line) && line[i+1] == '"' {
				b.WriteByte('"')
				i++
			} else {
				inQuote = !inQuote
			}
		case ch == ',' && !inQuote:
			out = append(out, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteByte(ch)
		}
	}
	out = append(out, strings.TrimSpace(b.String()))
	return out
}

// classifyCompareRow 在无表头时按单元格取值特征归类：4 位接口编号 -> 表样，ASCII 标识 -> 字段标识，含中文 -> 名称。
func classifyCompareRow(cells []string) OfficialCompareRow {
	var row OfficialCompareRow
	for _, cell := range cells {
		c := strings.TrimSpace(cell)
		if c == "" {
			continue
		}
		switch {
		case row.Table == "" && officialCompareTableCell.MatchString(c):
			row.Table = c
		case row.Code == "" && officialCompareCodeCell.MatchString(c):
			row.Code = c
		case row.Name == "" && hasCJK(c):
			row.Name = c
		}
	}
	return row
}

// ParseOfficialCompareCSV 把甲方盖章件的 CSV 文本解析成字段行集合。
// 容错：忽略 UTF-8 BOM、空行、表头行；全角标点（逗号 / 括号 / 冒号等）先转半角再分割；
// 有表头则按表头定位列（接口编号 / 字段标识 / 中文名称），无表头则按取值特征归类。
func ParseOfficialCompareCSV(text string) []OfficialCompareRow {
	text = strings.TrimPrefix(strings.TrimSpace(text), "\ufeff")
	text = toHalfWidth(text)
	rows := []OfficialCompareRow{}
	roles := compareHeaderRoles{table: -1, code: -1, name: -1}
	hasHeader := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		cells := splitCompareCSVLine(line)
		if r, ok := detectCompareHeader(cells); ok {
			if !hasHeader {
				roles = r
				hasHeader = true
			}
			continue // 表头行（含重复表头）跳过
		}
		var row OfficialCompareRow
		if hasHeader {
			row = OfficialCompareRow{
				Table: cellAt(cells, roles.table),
				Code:  cellAt(cells, roles.code),
				Name:  cellAt(cells, roles.name),
			}
		} else {
			row = classifyCompareRow(cells)
		}
		if strings.TrimSpace(row.Code) == "" && strings.TrimSpace(row.Name) == "" {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

// officialCompareOurTable 是内置表样归一化后的索引项。
type officialCompareOurTable struct {
	name   string
	fields map[string]string // 字段标识 -> 中文名称
}

// inferCompareTableKey 归属表样：已给表样则原样保留；未给且字段标识在内置表样里唯一命中则取该表样；否则返回空串。
func inferCompareTableKey(current string, candidates []string) string {
	if current != "" {
		return current
	}
	uniq := map[string]struct{}{}
	for _, c := range candidates {
		uniq[c] = struct{}{}
	}
	if len(uniq) == 1 {
		for c := range uniq {
			return c
		}
	}
	return ""
}

// CompareOfficialTemplates 把甲方字段行集合与内置官方表样逐字段比对；无可比对字段返回 errOfficialCompareEmpty。
// 幂等纯函数：不改内置表样，调用方可安全并发。
func CompareOfficialTemplates(rows []OfficialCompareRow) (OfficialCompareResult, error) {
	ours := map[string]*officialCompareOurTable{}
	codeIndex := map[string][]string{} // 字段标识 -> 含该标识的表样（推断归属用）
	for _, tpl := range OfficialTemplates() {
		key := normalizeCompareTable(tpl.Code)
		if key == "" {
			continue
		}
		ot := &officialCompareOurTable{name: tpl.Name, fields: map[string]string{}}
		for _, col := range tpl.Columns {
			code := normalizeCompareCode(col.Key)
			if code == "" {
				continue
			}
			ot.fields[code] = col.Title
			codeIndex[code] = append(codeIndex[code], key)
		}
		ours[key] = ot
	}

	theirs := map[string]map[string]string{} // 表样 -> 字段标识 -> 甲方名称
	for _, r := range rows {
		code := normalizeCompareCode(r.Code)
		if code == "" {
			continue
		}
		key := normalizeCompareTable(r.Table)
		if key == "" || ours[key] == nil {
			key = inferCompareTableKey(key, codeIndex[code])
		}
		if theirs[key] == nil {
			theirs[key] = map[string]string{}
		}
		theirs[key][code] = strings.TrimSpace(r.Name)
	}
	if len(theirs) == 0 {
		return OfficialCompareResult{}, errOfficialCompareEmpty
	}

	keys := make([]string, 0, len(ours)+len(theirs))
	seen := map[string]bool{}
	for k := range ours {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range theirs {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	res := OfficialCompareResult{Tables: []OfficialCompareTable{}}
	for _, key := range keys {
		ot := ours[key]
		th := theirs[key] // 可能为 nil（读 nil map 安全）
		grp := OfficialCompareTable{
			Table:        key,
			Matched:      []OfficialCompareField{},
			NameDiff:     []OfficialCompareNameDiff{},
			MissingInOur: []OfficialCompareField{},
			ExtraInOurs:  []OfficialCompareField{},
		}
		if ot != nil {
			grp.Name = ot.name
			for code, ourTitle := range ot.fields {
				theirName, ok := th[code]
				switch {
				case !ok:
					grp.ExtraInOurs = append(grp.ExtraInOurs, OfficialCompareField{Table: key, Code: code, Name: ourTitle})
				case namesEquivalent(ourTitle, theirName):
					grp.Matched = append(grp.Matched, OfficialCompareField{Table: key, Code: code, Name: ourTitle})
				default:
					grp.NameDiff = append(grp.NameDiff, OfficialCompareNameDiff{Table: key, Code: code, OurName: ourTitle, TheirName: theirName})
				}
			}
		}
		for code, theirName := range th {
			if ot != nil {
				if _, ok := ot.fields[code]; ok {
					continue
				}
			}
			grp.MissingInOur = append(grp.MissingInOur, OfficialCompareField{Table: key, Code: code, Name: theirName})
		}
		if len(grp.Matched)+len(grp.NameDiff)+len(grp.MissingInOur)+len(grp.ExtraInOurs) == 0 {
			continue
		}
		sort.Slice(grp.Matched, func(i, j int) bool { return grp.Matched[i].Code < grp.Matched[j].Code })
		sort.Slice(grp.NameDiff, func(i, j int) bool { return grp.NameDiff[i].Code < grp.NameDiff[j].Code })
		sort.Slice(grp.MissingInOur, func(i, j int) bool { return grp.MissingInOur[i].Code < grp.MissingInOur[j].Code })
		sort.Slice(grp.ExtraInOurs, func(i, j int) bool { return grp.ExtraInOurs[i].Code < grp.ExtraInOurs[j].Code })
		res.Tables = append(res.Tables, grp)
		res.Summary.Tables++
		res.Summary.OK += len(grp.Matched)
		res.Summary.Diff += len(grp.NameDiff) + len(grp.MissingInOur) + len(grp.ExtraInOurs)
	}
	res.Summary.Fields = res.Summary.OK + res.Summary.Diff
	return res, nil
}

// CompareOfficialTemplates POST /report-templates/official/compare
// 官方表样 ↔ 甲方盖章正式件逐字段比对（只读、不落库、不写审计）；输入非法 / 无可比对字段返回 400。
func (h *Handler) CompareOfficialTemplates(c *gin.Context) {
	var body OfficialCompareRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, response.BadRequest("error.report.compare_invalid"))
		return
	}
	rows := append([]OfficialCompareRow(nil), body.Rows...)
	if strings.TrimSpace(body.CSV) != "" {
		rows = append(rows, ParseOfficialCompareCSV(body.CSV)...)
	}
	res, err := CompareOfficialTemplates(rows)
	if err != nil {
		response.Fail(c, response.BadRequest("error.report.compare_invalid"))
		return
	}
	response.OK(c, res)
}
