package selfcheck

import (
	"regexp"
	"strings"
	"testing"
)

// 上报报文模板跨语言门禁：后端 internal/modules/regreport（template_data.go 的 17 张 + 复用 report 的 8 张）
// 必须与前端 web/src/pages/regreport/regreport.mock.ts 的 REPORT_INTERFACE_TEMPLATE_FIELDS 逐接口一致
// （字段标识 / 中文名 / 必填，顺序一致），且 mock 注册 GET /regreports/interfaces/:number/template。
// report 官方表样已扩到 25 张（2020 规范全部上传接口）：8 张复用编号断言其字段 ≡ report 官方表样列；
// 其余 17 张「抽取」编号断言其字段 ≡ report 官方表样列（key/title/required，顺序一致），防止两处漂移。

var (
	reGoTplEntry  = regexp.MustCompile(`(?m)^\t"([0-9]{4})": \{Table: "7-[0-9]+", Fields: \[\]TemplateField\{$`)
	reGoTplField  = regexp.MustCompile(`\{Key: "([^"]*)", Title: "([^"]*)", Required: "([^"]*)"`)
	reMockKey     = regexp.MustCompile(`(?m)^  '([0-9]{4})\|2020': \[$`)
	reMockField   = regexp.MustCompile(`\{ key: '([^']*)', title: '([^']*)', required: '([^']*)'`)
	reReportIface = regexp.MustCompile(`Interface:\s*"([0-9]{4})"`)
	reReportCol   = regexp.MustCompile(`\{Key: "([^"]*)", Title: "([^"]*)", Type: "[^"]*", Unit: "[^"]*", Required: "([^"]*)"`)
)

// reParseFields 按 key 正则切块，返回 接口编号 -> [key|title|required, ...]。
func reParseFields(src string, keyRe, fieldRe *regexp.Regexp) map[string][]string {
	out := map[string][]string{}
	locs := keyRe.FindAllStringSubmatchIndex(src, -1)
	for i, loc := range locs {
		num := src[loc[2]:loc[3]]
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		block := src[loc[1]:end]
		var triples []string
		for _, m := range fieldRe.FindAllStringSubmatch(block, -1) {
			triples = append(triples, m[1]+"|"+m[2]+"|"+m[3])
		}
		out[num] = triples
	}
	return out
}

// reParseReport 解析 report 官方表样，返回 接口编号 -> [key|title|required, ...]（顺序同源码）。
func reParseReport(t *testing.T, src string) map[string][]string {
	slice := sliceBetween2(t, src, "var officialTemplates = []OfficialTemplate{", "func OfficialTemplates()")
	locs := reReportIface.FindAllStringSubmatchIndex(slice, -1)
	out := map[string][]string{}
	for i, loc := range locs {
		num := slice[loc[2]:loc[3]]
		end := len(slice)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		var triples []string
		for _, m := range reReportCol.FindAllStringSubmatch(slice[loc[1]:end], -1) {
			triples = append(triples, m[1]+"|"+m[2]+"|"+m[3])
		}
		out[num] = triples
	}
	return out
}

func sliceBetween2(t *testing.T, src, start, end string) string {
	t.Helper()
	i := strings.Index(src, start)
	if i < 0 {
		t.Fatalf("未找到起始标记 %q", start)
	}
	rest := src[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		t.Fatalf("未找到结束标记 %q", end)
	}
	return rest[:j]
}

var reReuseNumbers = []string{"1207", "1208", "1301", "1302", "1303", "1304", "1305", "1501"}

func TestRegreportTemplatesMatchMock(t *testing.T) {
	root := repoRoot(t)
	goData := readRepoFile(t, root, "internal", "modules", "regreport", "template_data.go")
	goTplSrc := readRepoFile(t, root, "internal", "modules", "report", "official_templates.go")
	mockSrc := readRepoFile(t, root, "web", "src", "pages", "regreport", "regreport.mock.ts")

	goTpl := reParseFields(goData, reGoTplEntry, reGoTplField)
	report := reParseReport(t, goTplSrc)
	mock := reParseFields(sliceBetween2(t, mockSrc, "const REPORT_INTERFACE_TEMPLATE_FIELDS", "defineMock(["), reMockKey, reMockField)

	if len(goTpl) != 17 {
		t.Fatalf("regreport 抽取的模板 %d 张，期望 17（解析可能与源码格式脱节）", len(goTpl))
	}
	if len(report) != 25 {
		t.Fatalf("report 官方表样 %d 张，期望 25（2020 规范 25 个上传接口）", len(report))
	}
	if len(mock) != 25 {
		t.Fatalf("前端 mock 报文模板 %d 张，期望 25", len(mock))
	}

	// 后端 17 + 复用 report 的 8 = 前端 25，逐接口逐字段一致。
	backend := map[string][]string{}
	for num, fields := range goTpl {
		backend[num] = fields
	}
	for _, num := range reReuseNumbers {
		want, ok := report[num]
		if !ok {
			t.Fatalf("report 官方表样缺编号 %s", num)
		}
		backend[num] = want
	}
	if len(backend) != 25 {
		t.Fatalf("后端报文模板 %d 张，期望 25", len(backend))
	}
	for num, want := range backend {
		got, ok := mock[num]
		if !ok {
			t.Errorf("mock 缺报文模板 %s（后端有、前端无）", num)
			continue
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s 报文模板字段与后端不一致:\\n mock   =%v\\n backend=%v", num, got, want)
		}
	}
	for num := range mock {
		if _, ok := backend[num]; !ok {
			t.Errorf("mock 多出报文模板 %s（前端有、后端无）", num)
		}
	}

	// 8 个复用编号：报文模板字段 ≡ report 官方表样列（顺序一致）。
	for _, num := range reReuseNumbers {
		if strings.Join(mock[num], ",") != strings.Join(report[num], ",") {
			t.Errorf("%s 报文模板与 report 官方表样不一致（两处漂移）", num)
		}
	}

	// 17 个「抽取」编号：report 官方表样列 ≡ template_data.go 抽取字段（key|title|required，顺序一致），防两处漂移。
	for num, fields := range goTpl {
		want, ok := report[num]
		if !ok {
			t.Errorf("report 官方表样缺抽取编号 %s", num)
			continue
		}
		if strings.Join(want, ",") != strings.Join(fields, ",") {
			t.Errorf("%s report 官方表样与 template_data.go 抽取字段不一致（两处漂移）:\n report=%v\n goTpl =%v", num, want, fields)
		}
	}
	if !strings.Contains(mockSrc, "'/regreports/interfaces/:number/template'") {
		t.Error("mock 未注册 GET /regreports/interfaces/:number/template 桩路由")
	}
	t.Logf("后端 25 张报文模板与前端 mock 逐字段一致（其中 8 张复用 report 官方表样）")
}
