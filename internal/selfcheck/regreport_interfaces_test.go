package selfcheck

import (
	"regexp"
	"strings"
	"testing"
)

// 上报接口目录跨语言门禁：后端 internal/modules/regreport/interfaces.go 的内置目录必须与前端
// web/src/pages/regreport/regreport.mock.ts 的 REPORT_INTERFACES 逐项一致（编号 / 名称 / 类目 /
// 适用版本集合 / 取数模块），且 mock 注册 GET /regreports/interfaces。编号与名称以官方原文为准
// （2020 规范 25 个、2022 规范 41 个），任何一侧改动都要同步，防止漂移。

type ifaceEntry struct{ name, category, versions, source string }

var (
	ifaceYears  = regexp.MustCompile("[0-9]{4}")
	goIfaceRe   = regexp.MustCompile(`Number:.*?"([0-9]+)".*?"([^"]*)".*?"([^"]*)".*?Versions:(.*?)Source:.*?"([^"]*)"`)
	mockIfaceRe = regexp.MustCompile(`number:.*?'([0-9]+)'.*?'([^']*)'.*?'([^']*)'.*?versions:(.*?)source:.*?'([^']*)'`)
)

// ifaceVersions 从版本串（"2020", "2022" 或 '2020', '2022'）里抽出年份集合，规范化为 "2020,2022"。
func ifaceVersions(raw string) string {
	return strings.Join(ifaceYears.FindAllString(raw, -1), ",")
}

func parseIfaces(re *regexp.Regexp, src string) map[string]ifaceEntry {
	out := map[string]ifaceEntry{}
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		v := ifaceVersions(m[4])
		out[m[1]+"|"+v] = ifaceEntry{name: m[2], category: m[3], versions: v, source: m[5]}
	}
	return out
}

// between 取 s 中 start 与其后首个 end 之间的内容。
func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	rest := s[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func TestRegreportInterfacesMatchMock(t *testing.T) {
	root := repoRoot(t)
	goSrc := readRepoFile(t, root, "internal", "modules", "regreport", "interfaces.go")
	mockSrc := readRepoFile(t, root, "web", "src", "pages", "regreport", "regreport.mock.ts")

	goMap := parseIfaces(goIfaceRe, sliceBetween(t, goSrc, "var reportInterfaces = []ReportInterface{", "func ReportInterfaceSource()"))
	mockMap := parseIfaces(mockIfaceRe, sliceBetween(t, mockSrc, "const REPORT_INTERFACES: ReportInterfaceEntry[] = [", "defineMock(["))

	if len(goMap) == 0 {
		t.Fatal("未解析到后端内置上报接口目录（检查解析正则是否与源码格式同步）")
	}
	if len(goMap) != len(mockMap) {
		t.Errorf("后端内置目录 %d 条 != 前端 mock %d 条", len(goMap), len(mockMap))
	}
	for key, g := range goMap {
		m, ok := mockMap[key]
		if !ok {
			t.Errorf("mock 缺接口 %s（后端有、前端无）", key)
			continue
		}
		if g != m {
			t.Errorf("接口 %s 不一致：后端 %+v，mock %+v", key, g, m)
		}
	}
	for key := range mockMap {
		if _, ok := goMap[key]; !ok {
			t.Errorf("mock 多出接口 %s（前端有、后端无）", key)
		}
	}

	goDoc := between(goSrc, "interfaceSourceDoc = \"", "\"")
	mockDoc := between(mockSrc, "REPORT_INTERFACE_SOURCE_DOC = '", "'")
	if goDoc == "" || goDoc != mockDoc {
		t.Errorf("目录出处不一致:\n 后端=%q\n mock=%q", goDoc, mockDoc)
	}

	if !strings.Contains(mockSrc, "'/regreports/interfaces'") {
		t.Error("mock 未注册 GET /regreports/interfaces 桩路由")
	}
	t.Logf("后端内置上报接口目录 %d 条与前端 mock 逐项一致", len(goMap))
}
