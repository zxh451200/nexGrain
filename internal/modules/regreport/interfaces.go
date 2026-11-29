package regreport

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// 上报接口目录（内置只读，见 docs-biz/03 §4 与 docs-biz/10 §2.1）：
// 逐条对应官方上传接口清单，编号/名称/类目取自原文（不编造；原文未列出者标注「待甲方」），
// 供前端「上报接口目录」只读展示与筛选。不落库、不写审计。
//
// 来源：
//   - 2020《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）》§7.1 表 7-1：25 个接口。
//   - 2022《粮食购销领域监管信息化规范》V2022 §7.4.1.1 表 7.1：41 个接口。
// Source（字段来源）为本地取数模块（我方映射，非官方字段），仅示意 data 由哪个业务模块取数。

const (
	// IfaceVersion2020 / IfaceVersion2022 是目录条目适用的规范版本。
	IfaceVersion2020 = "2020"
	IfaceVersion2022 = "2022"
)

// 官方类目（以原文为准；2020 与 2022 的类目命名不同，故并存）。
const (
	IfaceCatBase         = "基础信息"    // 11，2020/2022 同名
	IfaceCatIssue2020    = "粮食出入库"   // 12（2020）
	IfaceCatDaily2020    = "粮库日常管理"  // 13（2020）
	IfaceCatPlan2020     = "轮换计划及合同" // 14（2020）
	IfaceCatQuality2020  = "质检"      // 15（2020）
	IfaceCatPurchase2022 = "粮食购销"    // 12（2022）
	IfaceCatManage2022   = "粮库管理"    // 13（2022）
	IfaceCatAdmin2022    = "行政管理"    // 14（2022）
)

// interfaceSourceDoc 是目录的出处（接口返回的 source 字段）。
const interfaceSourceDoc = "《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）2020 版》§7.1 表 7-1（25 个上传接口）；《粮食购销领域监管信息化规范》V2022 §7.4.1.1 表 7.1（41 个上传接口）"

// ReportInterface 是一条官方上传接口目录项（只读）。
type ReportInterface struct {
	Number   string   `json:"number"`   // 官方接口编号，如 "1207"
	Name     string   `json:"name"`     // 该编号在本条目所属版本下的官方名称
	Category string   `json:"category"` // 所属类目（官方命名）
	Version  string   `json:"version"`  // 条目所属规范版本（2020/2022）
	Versions []string `json:"versions"` // 该编号同名同义覆盖的版本（含两者：1101~1106）
	Source   string   `json:"source"`   // 报文 data 的字段来源模块（本地映射，非官方字段）
}

// reportInterfaces 是内置上报接口目录（顺序：编号升序，同号按版本 2020→2022）。
// 同号在 2020/2022 语义相同者（1101~1106）合并为一条，Versions 记两者；
// 同号而异义者（如 1207 于 2020=粮食库存 / 2022=倒仓）各记一条，Number 会重复——按 (Version, Number) 唯一。
var reportInterfaces = []ReportInterface{
	{Number: "1101", Name: "单位信息", Category: "基础信息", Version: "2020", Versions: []string{"2020", "2022"}, Source: "base"},
	{Number: "1102", Name: "库区信息", Category: "基础信息", Version: "2020", Versions: []string{"2020", "2022"}, Source: "base"},
	{Number: "1103", Name: "仓房信息", Category: "基础信息", Version: "2020", Versions: []string{"2020", "2022"}, Source: "base"},
	{Number: "1104", Name: "廒间信息", Category: "基础信息", Version: "2020", Versions: []string{"2020", "2022"}, Source: "base"},
	{Number: "1105", Name: "货位信息", Category: "基础信息", Version: "2020", Versions: []string{"2020", "2022"}, Source: "base"},
	{Number: "1106", Name: "油罐信息", Category: "基础信息", Version: "2020", Versions: []string{"2020", "2022"}, Source: "base"},
	{Number: "1107", Name: "文件信息", Category: "基础信息", Version: "2020", Versions: []string{"2020"}, Source: "base"},
	{Number: "1107", Name: "设备信息", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "device"},
	{Number: "1108", Name: "药剂信息", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "pesticide"},
	{Number: "1109", Name: "文件信息", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "base"},
	{Number: "1110", Name: "库区绘图点位标注", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "base"},
	{Number: "1111", Name: "库区视频监控设备点位标注", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "device"},
	{Number: "1112", Name: "人员信息", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "duty"},
	{Number: "1113", Name: "企业信用信息", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "base"},
	{Number: "1114", Name: "财务数据", Category: "基础信息", Version: "2022", Versions: []string{"2022"}, Source: "report"},
	{Number: "1201", Name: "粮食入库信息", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1201", Name: "合同", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1202", Name: "粮食入库检验信息", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "quality"},
	{Number: "1202", Name: "粮食入库", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1203", Name: "粮食入库结算信息", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1203", Name: "粮食入库检验", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "quality"},
	{Number: "1204", Name: "粮食出库信息", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1204", Name: "粮食入库结算", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1205", Name: "粮食出库结算信息", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1205", Name: "粮食出库", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1206", Name: "倒仓信息", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1206", Name: "粮食出库结算", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1207", Name: "粮食库存数据", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1207", Name: "倒仓", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1208", Name: "损溢单数据", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "quantity"},
	{Number: "1208", Name: "粮食库存", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1209", Name: "粮食性质转变单数据", Category: "粮食出入库", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1209", Name: "损溢单", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "quantity"},
	{Number: "1210", Name: "粮食性质转变单", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1211", Name: "廒间库存", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "quantity"},
	{Number: "1212", Name: "客户信息", Category: "粮食购销", Version: "2022", Versions: []string{"2022"}, Source: "stock"},
	{Number: "1301", Name: "温湿度检测", Category: "粮库日常管理", Version: "2020", Versions: []string{"2020"}, Source: "graincond"},
	{Number: "1301", Name: "安全管理", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "safety"},
	{Number: "1302", Name: "害虫检测", Category: "粮库日常管理", Version: "2020", Versions: []string{"2020"}, Source: "graincond"},
	{Number: "1302", Name: "温湿度检测", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "graincond"},
	{Number: "1303", Name: "气体检测", Category: "粮库日常管理", Version: "2020", Versions: []string{"2020"}, Source: "graincond"},
	{Number: "1303", Name: "害虫检测", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "graincond"},
	{Number: "1304", Name: "通风作业", Category: "粮库日常管理", Version: "2020", Versions: []string{"2020"}, Source: "graincond"},
	{Number: "1304", Name: "气体检测", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "graincond"},
	{Number: "1305", Name: "熏蒸作业", Category: "粮库日常管理", Version: "2020", Versions: []string{"2020"}, Source: "graincond"},
	{Number: "1305", Name: "通风作业", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "graincond"},
	{Number: "1306", Name: "熏蒸作业", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "graincond"},
	{Number: "1307", Name: "仓内视频图像", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "videoai"},
	{Number: "1308", Name: "视频监控异常事件告警基本信息", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "videoai"},
	{Number: "1309", Name: "违规预警信息", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "alarm"},
	{Number: "1310", Name: "质检", Category: "粮库管理", Version: "2022", Versions: []string{"2022"}, Source: "quality"},
	{Number: "1401", Name: "轮换计划信息", Category: "轮换计划及合同", Version: "2020", Versions: []string{"2020"}, Source: "quantity"},
	{Number: "1401", Name: "储备规模", Category: "行政管理", Version: "2022", Versions: []string{"2022"}, Source: "quantity"},
	{Number: "1402", Name: "轮换计划明细信息", Category: "轮换计划及合同", Version: "2020", Versions: []string{"2020"}, Source: "quantity"},
	{Number: "1402", Name: "储备计划信息", Category: "行政管理", Version: "2022", Versions: []string{"2022"}, Source: "quantity"},
	{Number: "1403", Name: "合同信息", Category: "轮换计划及合同", Version: "2020", Versions: []string{"2020"}, Source: "stock"},
	{Number: "1403", Name: "轮换计划信息", Category: "行政管理", Version: "2022", Versions: []string{"2022"}, Source: "quantity"},
	{Number: "1404", Name: "轮换计划明细信息", Category: "行政管理", Version: "2022", Versions: []string{"2022"}, Source: "quantity"},
	{Number: "1405", Name: "项目信息", Category: "行政管理", Version: "2022", Versions: []string{"2022"}, Source: "report"},
	{Number: "1501", Name: "质检", Category: "质检", Version: "2020", Versions: []string{"2020"}, Source: "quality"},
}

// ReportInterfaceSource 返回目录出处（source 字段）。
func ReportInterfaceSource() string { return interfaceSourceDoc }

// ReportInterfaces 返回内置上报接口目录的深拷贝副本（调用方可安全修改，不污染内置数据）。
func ReportInterfaces() []ReportInterface { return cloneInterfaces(reportInterfaces) }

// FilterReportInterfaces 按 version（2020/2022，匹配 Versions）与 category（官方类目名）过滤；
// 两者留空时不筛选。始终返回深拷贝副本。
func FilterReportInterfaces(version, category string) []ReportInterface {
	version = strings.TrimSpace(version)
	category = strings.TrimSpace(category)
	out := make([]ReportInterface, 0, len(reportInterfaces))
	for _, e := range reportInterfaces {
		if version != "" && !containsVersion(e.Versions, version) {
			continue
		}
		if category != "" && e.Category != category {
			continue
		}
		out = append(out, cloneInterface(e))
	}
	return out
}

func cloneInterfaces(in []ReportInterface) []ReportInterface {
	out := make([]ReportInterface, len(in))
	for i, e := range in {
		out[i] = cloneInterface(e)
	}
	return out
}

func cloneInterface(e ReportInterface) ReportInterface {
	e.Versions = append([]string(nil), e.Versions...)
	return e
}

func containsVersion(vs []string, v string) bool {
	for _, x := range vs {
		if x == v {
			return true
		}
	}
	return false
}

// Interfaces GET /regreports/interfaces：返回上报接口目录（只读，不落库、不写审计）。
// 支持 ?version=2020|2022 与 ?category=<类目> 过滤；返回 {source, list}。
func (h *Handler) Interfaces(c *gin.Context) {
	response.OK(c, gin.H{
		"source": interfaceSourceDoc,
		"list":   FilterReportInterfaces(c.Query("version"), c.Query("category")),
	})
}
