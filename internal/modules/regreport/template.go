package regreport

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/modules/report"
)

// 上报报文模板（data 字段清单）：对内置上报接口目录里的每个接口（按 (version, number)），
// 给出官方 data 字段清单（key 官方字段标识 / title 中文名 / required K|Y|N / rule 备注）。
//
// 字段来源（严格以归档原文为准，不编造）：
//   - 2020 规范 §7.1 接口字段表（表 7-2 ~ 表 7-26）：见 template_data.go（17 个接口）。
//   - 1207/1208/1301/1302/1303/1304/1305/1501 直接复用 internal/modules/report 的官方表样（OfficialTemplates）。
//   - 2022 规范字段表在官方扫描件中，未取得电子版：对应接口显式标注「归档原文未含该接口字段表」。
//
// 只读、不落库、不写审计；所有返回值都是深拷贝副本。

const (
	// TemplateStatusReady 表示已取得字段表。
	TemplateStatusReady = "已取得字段表"
	// TemplateStatusMissing 表示归档原文未含该接口字段表（字段清单为空）。
	TemplateStatusMissing = "归档原文未含该接口字段表"

	// templateSourceDoc 是报文模板字段表的总体出处。
	templateSourceDoc = "《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）2020 版》§7.1 接口字段表"
)

// ErrInterfaceTemplateNotFound 表示编号不在内置上报接口目录中（HTTP 404）。
var ErrInterfaceTemplateNotFound = errors.New("regreport: 上报接口报文模板不存在")

// TemplateField 是报文 data 的一个字段（官方字段标识 + 中文名 + 必填 + 备注）。
type TemplateField struct {
	Key      string `json:"key"`            // 官方字段标识（如 hwdm）
	Title    string `json:"title"`          // 官方中文名称
	Required string `json:"required"`       // K 主键 / Y 必填 / N 非必填
	Rule     string `json:"rule,omitempty"` // 官方备注（取数口径 / 码值定义 / 取值规则）
}

// InterfaceTemplate 是一条上报接口的报文模板（data 字段清单）。
type InterfaceTemplate struct {
	Number   string          `json:"number"`   // 官方接口编号
	Name     string          `json:"name"`     // 该编号在该版本下的官方名称
	Category string          `json:"category"` // 官方类目
	Version  string          `json:"version"`  // 模板所属规范版本（2020/2022）
	Have     bool            `json:"have"`     // 是否取得字段表
	Status   string          `json:"status"`   // 状态说明（已取得 / 归档原文未含）
	Source   string          `json:"source"`   // 字段表出处（无字段表时为空）
	Fields   []TemplateField `json:"fields"`   // data 字段清单（无字段表时为空数组）
}

// reuseReportTemplate 记录复用 report 模块官方表样的编号 -> report 表样编号。
// 这 8 个编号的字段不重复实现，直接复用 report.OfficialTemplates()，避免两处漂移。
var reuseReportTemplate = map[string]string{
	"1207": "official-1207",
	"1208": "official-1208",
	"1301": "official-1301",
	"1302": "official-1302",
	"1303": "official-1303",
	"1304": "official-1304",
	"1305": "official-1305",
	"1501": "official-1501",
}

// reuseReportTableNo 记录复用编号对应的 2020 规范表号（仅用于出处说明）。
var reuseReportTableNo = map[string]string{
	"1207": "7-15", "1208": "7-16", "1301": "7-18", "1302": "7-19", "1303": "7-20", "1304": "7-21", "1305": "7-22", "1501": "7-26",
}

// ReportInterfaceTemplateSource 返回报文模板字段表的总体出处。
func ReportInterfaceTemplateSource() string { return templateSourceDoc }

// templateFields 返回 (number, version) 的 data 字段清单（深拷贝）与出处；无字段表时返回 false。
// 字段只来源：2020 规范接口字段表（template_data.go）或复用 report 的官方表样；
// 2022 字段表未取得电子版，故除 2020 外一律无字段表。
func templateFields(number, version string) ([]TemplateField, string, bool) {
	if version != IfaceVersion2020 {
		return nil, "", false
	}
	if code, ok := reuseReportTemplate[number]; ok {
		for _, tpl := range report.OfficialTemplates() {
			if tpl.Code != code {
				continue
			}
			fields := make([]TemplateField, 0, len(tpl.Columns))
			for _, c := range tpl.Columns {
				fields = append(fields, TemplateField{Key: c.Key, Title: c.Title, Required: c.Required, Rule: c.Rule})
			}
			return fields, templateSourceDoc + "（表 " + reuseReportTableNo[number] + "，复用 report 官方表样 " + code + "）", true
		}
		return nil, "", false
	}
	if e, ok := extractedTemplates2020[number]; ok {
		return append([]TemplateField(nil), e.Fields...), templateSourceDoc + "（表 " + e.Table + "）", true
	}
	return nil, "", false
}

// ReportInterfaceTemplate 返回 (number, version) 的报文模板（深拷贝副本）。
// version 为空时按 2022 → 2020 回退（缺省回退）；编号不在目录中、或指定版本与目录不符时
// 返回 ErrInterfaceTemplateNotFound（HTTP 404）；编号在目录中但归档原文未含字段表时返回
// Have=false + 空 Fields（HTTP 200）。
func ReportInterfaceTemplate(number, version string) (InterfaceTemplate, error) {
	number = strings.TrimSpace(number)
	version = strings.TrimSpace(version)
	var cands []string
	switch version {
	case "":
		cands = []string{IfaceVersion2022, IfaceVersion2020}
	case IfaceVersion2020, IfaceVersion2022:
		cands = []string{version}
	default:
		return InterfaceTemplate{}, ErrInterfaceTemplateNotFound
	}
	catalog := ReportInterfaces()
	entry, ok := pickInterface(catalog, number, cands)
	if !ok {
		return InterfaceTemplate{}, ErrInterfaceTemplateNotFound
	}
	for _, v := range cands {
		if fields, source, have := templateFields(number, v); have {
			// 命中的模板版本可能是回退后的 2020，故名称/类目取该版本对应的目录条目，避免版本错配。
			e, _ := pickInterface(catalog, number, []string{v})
			return InterfaceTemplate{
				Number: number, Name: e.Name, Category: e.Category, Version: v,
				Have: true, Status: TemplateStatusReady, Source: source, Fields: fields,
			}, nil
		}
	}
	desc := describeInterface(catalog, number, version, entry)
	return InterfaceTemplate{
		Number: number, Name: desc.Name, Category: desc.Category, Version: desc.Version,
		Have: false, Status: TemplateStatusMissing, Source: "", Fields: []TemplateField{},
	}, nil
}

// pickInterface 按候选版本顺序返回目录中命中 (number, version) 的第一条条目。
func pickInterface(catalog []ReportInterface, number string, cands []string) (ReportInterface, bool) {
	for _, v := range cands {
		for _, e := range catalog {
			if e.Number == number && containsVersion(e.Versions, v) {
				return e, true
			}
		}
	}
	return ReportInterface{}, false
}

// describeInterface 在无字段表时挑选用于说明的目录条目：优先指定版本，其次 2022，最后回退 entry。
func describeInterface(catalog []ReportInterface, number, version string, fallback ReportInterface) ReportInterface {
	want := version
	if want == "" {
		want = IfaceVersion2022
	}
	for _, e := range catalog {
		if e.Number == number && e.Version == want {
			return e
		}
	}
	return fallback
}

// ReportInterfaceTemplates 返回内置全部 (版本, 编号) 的报文模板（深拷贝副本），
// 顺序：编号升序，同号按版本 2020→2022。
func ReportInterfaceTemplates() []InterfaceTemplate {
	catalog := ReportInterfaces()
	out := make([]InterfaceTemplate, 0, len(catalog))
	for _, e := range catalog {
		tpl, err := ReportInterfaceTemplate(e.Number, e.Version)
		if err != nil {
			continue
		}
		out = append(out, tpl)
	}
	return out
}

// InterfaceTemplate GET /regreports/interfaces/:number/template：返回某接口的报文模板（只读，不落库、不写审计）。
// 查询参数 version 可选（2020/2022），缺省按 2022 → 2020 回退；编号不在目录中时 404。
func (h *Handler) InterfaceTemplate(c *gin.Context) {
	tpl, err := ReportInterfaceTemplate(c.Param("number"), c.Query("version"))
	if err != nil {
		response.Fail(c, response.NotFound("error.not_found"))
		return
	}
	response.OK(c, tpl)
}
