package regreport

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"nextgrain--git/internal/modules/report"
)

// 上报报文预检：按 2020 官方接口字段表校验一批待上报记录，返回结构化问题清单。
//
// 规则依据《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）》2020 版 §7.1 整体说明：
//   - e) 每条数据的必填字段（主键 K + 必填 Y）缺一即整条数据无效；
//   - d) 操作标志 czbz ∈ {i 新增 / u 更新 / d 删除}；
//   - c) 数据主键须与上传数据一一对应（本预检要求 K 非空）；
//   - 单批 ≤ MaxBatchSize（100）条；
//   - 字段数据类型（date = yyyy-MM-dd / datetime = yyyy-MM-dd HH:mm:ss / number = 数值）取自 report 官方表样。
//
// 只读：不落库、不写审计；所有返回值都是新构造的切片。

const (
	// IssueMissingRequired 表示缺少（或为空）官方主键 K / 必填 Y 字段。
	IssueMissingRequired = "missing_required"
	// IssueUnknownField 表示记录含官方字段表之外的字段。
	IssueUnknownField = "unknown_field"
	// IssueBadCzbz 表示操作标志 czbz 非法（只允许 i / u / d）。
	IssueBadCzbz = "bad_czbz"
	// IssueBadFormat 表示日期 / 时间字段格式不符（date=yyyy-MM-dd，datetime=yyyy-MM-dd HH:mm:ss）。
	IssueBadFormat = "bad_format"
	// IssueBadType 表示数值字段不是数字。
	IssueBadType = "bad_type"
	// IssueBatchTooLarge 表示单批记录数超过官方上限（100 条）。
	IssueBatchTooLarge = "batch_too_large"
	// IssueEmptyBatch 表示待校验记录为空。
	IssueEmptyBatch = "empty_batch"
	// IssueNoFieldTable 表示归档原文未含该接口字段表，无法预检。
	IssueNoFieldTable = "no_field_table"
)

// ValidateIssue 是一条预检问题：记录序号 + 字段标识 + 问题码 + 说明。
type ValidateIssue struct {
	Index   int    `json:"index"`   // 记录序号（0 基）；批级问题为 -1
	Field   string `json:"field"`   // 官方字段标识；批级问题为空串
	Code    string `json:"code"`    // 问题码（见上方常量）
	Message string `json:"message"` // 人类可读说明
}

// ValidateResult 是一次预检的结果。
type ValidateResult struct {
	Number         string          `json:"number"`         // 官方接口编号
	Name           string          `json:"name"`           // 该编号在该版本下的官方名称
	Version        string          `json:"version"`        // 命中的规范版本（2020/2022）
	Have           bool            `json:"have"`           // 是否取得官方字段表（未取得则无法预检）
	Records        int             `json:"records"`        // 待校验记录条数
	Valid          bool            `json:"valid"`          // 是否全部通过
	InvalidRecords int             `json:"invalidRecords"` // 不合规记录条数
	Issues         []ValidateIssue `json:"issues"`         // 问题清单（按 记录序号/字段/问题码 排序）
}

// ValidateRecords 按 (number, version) 的官方字段表预检一批记录。
// 编号不在内置目录中时返回 ErrInterfaceTemplateNotFound（调用方转 404）；
// 编号在目录中但归档原文未含字段表时返回 Have=false + 一条 no_field_table 问题。
func ValidateRecords(number, version string, records []Record) (ValidateResult, error) {
	tpl, err := ReportInterfaceTemplate(number, version)
	if err != nil {
		return ValidateResult{}, err
	}
	res := ValidateResult{
		Number: tpl.Number, Name: tpl.Name, Version: tpl.Version,
		Have: tpl.Have, Records: len(records),
	}
	if !tpl.Have {
		res.Issues = append(res.Issues, ValidateIssue{Index: -1, Code: IssueNoFieldTable, Message: "归档原文未含该接口字段表，无法预检"})
		res.InvalidRecords = 0
		return res, nil
	}

	if len(records) == 0 {
		res.Issues = append(res.Issues, ValidateIssue{Index: -1, Code: IssueEmptyBatch, Message: "待校验记录为空"})
	}
	if len(records) > MaxBatchSize {
		res.Issues = append(res.Issues, ValidateIssue{
			Index: -1, Code: IssueBatchTooLarge,
			Message: fmt.Sprintf("单批最多 %d 条，实际 %d 条，请分批", MaxBatchSize, len(records)),
		})
	}

	required := make(map[string]string, len(tpl.Fields))
	for _, f := range tpl.Fields {
		required[f.Key] = f.Required
	}
	types := reportColumnTypes(tpl.Number)

	bad := map[int]bool{}
	add := func(index int, field, code, message string) {
		res.Issues = append(res.Issues, ValidateIssue{Index: index, Field: field, Code: code, Message: message})
		if index >= 0 {
			bad[index] = true
		}
	}

	for i, rec := range records {
		for _, f := range tpl.Fields {
			if f.Required != "K" && f.Required != "Y" {
				continue
			}
			if v, ok := rec[f.Key]; !ok || isEmptyValue(v) {
				label := "必填"
				if f.Required == "K" {
					label = "主键"
				}
				add(i, f.Key, IssueMissingRequired, "缺少"+label+"字段（官方要求 "+label+" 缺失则整条数据无效）")
			}
		}
		for k := range rec {
			if _, ok := required[k]; !ok {
				add(i, k, IssueUnknownField, "不在官方字段表中，上报前应剔除")
			}
		}
		if v, ok := rec["czbz"]; ok && !isEmptyValue(v) {
			s, isStr := v.(string)
			if !isStr || (s != CzbzInsert && s != CzbzUpdate && s != CzbzDelete) {
				add(i, "czbz", IssueBadCzbz, "操作标志 czbz 只允许 i（新增）/ u（更新）/ d（删除）")
			}
		}
		for k, ty := range types {
			v, ok := rec[k]
			if !ok || isEmptyValue(v) {
				continue
			}
			switch ty {
			case "date":
				if s, isStr := v.(string); !isStr || !isDateString(s) {
					add(i, k, IssueBadFormat, "日期格式应为 yyyy-MM-dd")
				}
			case "datetime":
				if s, isStr := v.(string); !isStr || !isDateTimeString(s) {
					add(i, k, IssueBadFormat, "时间格式应为 yyyy-MM-dd HH:mm:ss")
				}
			case "number":
				if !isNumericValue(v) {
					add(i, k, IssueBadType, "数值字段应为数字")
				}
			}
		}
	}

	sort.SliceStable(res.Issues, func(a, b int) bool {
		x, y := res.Issues[a], res.Issues[b]
		if x.Index != y.Index {
			return x.Index < y.Index
		}
		if x.Field != y.Field {
			return x.Field < y.Field
		}
		return x.Code < y.Code
	})
	res.InvalidRecords = len(bad)
	res.Valid = len(res.Issues) == 0
	if res.Issues == nil {
		res.Issues = []ValidateIssue{}
	}
	return res, nil
}

// reportColumnTypes 取某 2020 接口编号在 report 官方表样中的 字段标识 -> 类型 映射。
// 编号不在官方表样中（如仅 2022 存在的编号）时返回空映射（跳过类型校验）。
func reportColumnTypes(number string) map[string]string {
	out := map[string]string{}
	for _, tpl := range report.OfficialTemplates() {
		if tpl.Interface != number {
			continue
		}
		for _, c := range tpl.Columns {
			out[c.Key] = c.Type
		}
	}
	return out
}

// isEmptyValue 判断取值是否为空（nil、空串、纯空白串）。
func isEmptyValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	default:
		return false
	}
}

func isDateString(s string) bool {
	_, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	return err == nil
}

func isDateTimeString(s string) bool {
	_, err := time.Parse(TimeLayout, strings.TrimSpace(s))
	return err == nil
}

// isNumericValue 判断取值是否为数字：JSON 数字（float64 / json.Number）或可解析为数字的字符串。
func isNumericValue(v any) bool {
	switch t := v.(type) {
	case float64, float32, int, int32, int64, json.Number:
		return true
	case string:
		_, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return err == nil
	default:
		return false
	}
}

// ValidateRule 是一条预检问题码的说明（供前端「问题码说明」展示）。
type ValidateRule struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ValidateRules 返回全部预检问题码及其说明（只读、顺序稳定，共 8 条）。
func ValidateRules() []ValidateRule {
	return []ValidateRule{
		{IssueMissingRequired, "缺少（或为空）官方主键 K / 必填 Y 字段：官方要求 K / Y 缺失则整条数据无效"},
		{IssueUnknownField, "记录含官方字段表之外的字段，上报前应剔除"},
		{IssueBadCzbz, "操作标志 czbz 只允许 i（新增）/ u（更新）/ d（删除）"},
		{IssueBadFormat, "日期 / 时间字段格式不符：date=yyyy-MM-dd，datetime=yyyy-MM-dd HH:mm:ss"},
		{IssueBadType, "数值字段不是数字"},
		{IssueBatchTooLarge, fmt.Sprintf("单批记录数超过官方上限（%d 条），请分批", MaxBatchSize)},
		{IssueEmptyBatch, "待校验记录为空（批级问题）"},
		{IssueNoFieldTable, "归档原文未含该接口字段表，无法预检（批级问题）"},
	}
}
