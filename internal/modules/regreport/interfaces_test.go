package regreport

import (
	"sort"
	"strings"
	"testing"
)

// 期望的官方接口编号，以原文为准：
//   - 2020：docs-biz/_extract/01_数据互通共享技术规范2020.txt §7.1 表 7-1（25 个）。
//   - 2022：docs-biz/_hunt/report.md §「目标 1」7.4.1.1 表 7.1（41 个）。
//
// 编号与名称均不得编造；取不到者应如实标注（此处无「待甲方」项）。
var wantNumbers2020 = []string{
	"1101", "1102", "1103", "1104", "1105", "1106", "1107",
	"1201", "1202", "1203", "1204", "1205", "1206", "1207", "1208", "1209",
	"1301", "1302", "1303", "1304", "1305",
	"1401", "1402", "1403",
	"1501",
}

var wantNumbers2022 = []string{
	"1101", "1102", "1103", "1104", "1105", "1106", "1107", "1108", "1109", "1110", "1111", "1112", "1113", "1114",
	"1201", "1202", "1203", "1204", "1205", "1206", "1207", "1208", "1209", "1210", "1211", "1212",
	"1301", "1302", "1303", "1304", "1305", "1306", "1307", "1308", "1309", "1310",
	"1401", "1402", "1403", "1404", "1405",
}

// 2022 相对 2020 新增（能列出）与 2020 相对 2022 独有的编号。
// 注意：任务书写作「2022 ⊇ 2020 编号集合」，按原文核验并不成立——2020 的 1501（质检）
// 在 2022 改号为 1310，故 2022 并不包含 1501；目录按 2020 ∪ 2022 如实覆盖，不编造。
var wantNew2022 = []string{"1108", "1109", "1110", "1111", "1112", "1113", "1114", "1210", "1211", "1212", "1306", "1307", "1308", "1309", "1310", "1404", "1405"}
var wantOnly2020 = []string{"1501"}

func numSet(ns []string) map[string]bool {
	out := make(map[string]bool, len(ns))
	for _, n := range ns {
		out[n] = true
	}
	return out
}

func catalogNumbers(es []ReportInterface) map[string]bool {
	out := make(map[string]bool, len(es))
	for _, e := range es {
		out[e.Number] = true
	}
	return out
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func unionSet(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

func diffSet(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		if !b[k] {
			out[k] = true
		}
	}
	return out
}

func subset(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func keysSorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestReportInterfaceCatalogShape(t *testing.T) {
	list := ReportInterfaces()
	if len(list) == 0 {
		t.Fatal("内置上报接口目录为空")
	}
	catOK := map[string]bool{
		IfaceCatBase: true, IfaceCatIssue2020: true, IfaceCatDaily2020: true, IfaceCatPlan2020: true,
		IfaceCatQuality2020: true, IfaceCatPurchase2022: true, IfaceCatManage2022: true, IfaceCatAdmin2022: true,
	}
	seen := map[string]bool{}
	for _, e := range list {
		if e.Number == "" || e.Name == "" || e.Category == "" || e.Source == "" {
			t.Errorf("编号/名称/类目/来源不得为空: %+v", e)
		}
		if e.Version != IfaceVersion2020 && e.Version != IfaceVersion2022 {
			t.Errorf("%s 版本非法: %q（只允许 2020/2022）", e.Number, e.Version)
		}
		if len(e.Versions) == 0 {
			t.Errorf("%s 适用版本为空", e.Number)
		}
		for _, v := range e.Versions {
			if v != IfaceVersion2020 && v != IfaceVersion2022 {
				t.Errorf("%s 适用版本项非法: %q", e.Number, v)
			}
		}
		if e.Versions[0] != e.Version {
			t.Errorf("%s Versions[0]=%q 与 Version=%q 不一致", e.Number, e.Versions[0], e.Version)
		}
		if !catOK[e.Category] {
			t.Errorf("%s 类目非法: %q", e.Number, e.Category)
		}
		k := e.Version + ":" + e.Number
		if seen[k] {
			t.Errorf("(版本,编号) 重复: %s", k)
		}
		seen[k] = true
	}
}

func TestReportInterfaceVersionCoverage(t *testing.T) {
	v2020 := FilterReportInterfaces(IfaceVersion2020, "")
	v2022 := FilterReportInterfaces(IfaceVersion2022, "")
	if len(v2020) != len(wantNumbers2020) {
		t.Errorf("2020 目录条数 = %d，期望 %d", len(v2020), len(wantNumbers2020))
	}
	if got := catalogNumbers(v2020); !sameSet(got, numSet(wantNumbers2020)) {
		t.Errorf("2020 目录编号集合与原文不一致:\n got=%v\n want=%v", keysSorted(got), wantNumbers2020)
	}
	if len(v2022) != len(wantNumbers2022) {
		t.Errorf("2022 目录条数 = %d，期望 %d", len(v2022), len(wantNumbers2022))
	}
	if got := catalogNumbers(v2022); !sameSet(got, numSet(wantNumbers2022)) {
		t.Errorf("2022 目录编号集合与原文不一致:\n got=%v\n want=%v", keysSorted(got), wantNumbers2022)
	}
	all := catalogNumbers(ReportInterfaces())
	union := unionSet(numSet(wantNumbers2020), numSet(wantNumbers2022))
	if !sameSet(all, union) {
		t.Errorf("目录编号集合 != 2020 ∪ 2022:\n got=%v\n want=%v", keysSorted(all), keysSorted(union))
	}
	if !subset(numSet(wantNumbers2020), all) {
		t.Error("2020 ⊂ 目录 不成立（2020 全部编号应列入目录）")
	}
	if !subset(numSet(wantNumbers2022), all) {
		t.Error("2022 ⊂ 目录 不成立（2022 全部编号应列入目录）")
	}
	new2022 := diffSet(numSet(wantNumbers2022), numSet(wantNumbers2020))
	if !sameSet(new2022, numSet(wantNew2022)) {
		t.Errorf("2022 新增编号集合与记录不一致:\n got=%v\n want=%v", keysSorted(new2022), wantNew2022)
	}
	for _, n := range wantNew2022 {
		if !all[n] {
			t.Errorf("2022 新增编号 %s 未列入目录（必须能列出）", n)
		}
	}
	only2020 := diffSet(numSet(wantNumbers2020), numSet(wantNumbers2022))
	if !sameSet(only2020, numSet(wantOnly2020)) {
		t.Errorf("2020 独有编号 != %v（按原文，2022 质检改号 1310，2022 不包含 1501）", wantOnly2020)
	}
}

func TestReportInterfaceFilter(t *testing.T) {
	if len(FilterReportInterfaces("", "")) != len(ReportInterfaces()) {
		t.Error("空过滤应返回全部目录")
	}
	for _, e := range FilterReportInterfaces("", IfaceCatBase) {
		if e.Category != IfaceCatBase {
			t.Errorf("类目过滤失效: %s 类目=%q", e.Number, e.Category)
		}
	}
	if got := len(FilterReportInterfaces(IfaceVersion2020, IfaceCatBase)); got != 7 {
		t.Errorf("2020 基础信息 = %d，期望 7（1101~1107）", got)
	}
	if got := len(FilterReportInterfaces(IfaceVersion2022, IfaceCatBase)); got != 14 {
		t.Errorf("2022 基础信息 = %d，期望 14（1101~1114）", got)
	}
	if got := FilterReportInterfaces("2099", ""); len(got) != 0 {
		t.Errorf("未知版本应返回空列表，实得 %d", len(got))
	}
	if got := FilterReportInterfaces("", "不存在的类目"); len(got) != 0 {
		t.Errorf("未知类目应返回空列表，实得 %d", len(got))
	}
}

func TestReportInterfacesReturnsCopy(t *testing.T) {
	before := ReportInterfaces()
	n := len(before)
	first := before[0]
	mut := ReportInterfaces()
	mut[0].Number = "篡改"
	mut[0].Versions[0] = "篡改"
	mut = append(mut, ReportInterface{Number: "9999"})
	if len(mut) != n+1 {
		t.Errorf("返回副本追加后长度异常：%d != %d", len(mut), n+1)
	}
	after := ReportInterfaces()
	if len(after) != n {
		t.Errorf("返回副本被污染：长度 %d != %d", len(after), n)
	}
	if after[0].Number != first.Number {
		t.Errorf("返回副本被污染：编号 %q != %q", after[0].Number, first.Number)
	}
	if after[0].Versions[0] != first.Versions[0] {
		t.Errorf("返回副本被污染：Versions[0] %q != %q", after[0].Versions[0], first.Versions[0])
	}
}

func TestReportInterfaceSourceDoc(t *testing.T) {
	s := ReportInterfaceSource()
	if !strings.Contains(s, "2020") || !strings.Contains(s, "2022") {
		t.Errorf("目录出处应同时标注 2020 与 2022 规范: %q", s)
	}
}
