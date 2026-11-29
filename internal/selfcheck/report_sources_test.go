package selfcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// reportSourceTriple 是「数据源 = 名称 / 表名 / 期间列」三元组（DateCol 为空串表示不支持按 period 过滤）。
type reportSourceTriple struct{ Name, Table, DateCol string }

func (x reportSourceTriple) String() string { return x.Name + "/" + x.Table + "/" + x.DateCol }

var (
	// goSourceEntry 匹配 template_data.go 里 `"name": {Name: "name", Table: "table"[, DateCol: "col"]}`。
	goSourceEntry = regexp.MustCompile(`"([a-z0-9_]+)":\s*\{Name:\s*"([a-z0-9_]+)",\s*Table:\s*"([a-z0-9_]+)"(?:,\s*DateCol:\s*"([a-z0-9_]+)")?`)
	// mockSourceEntry 匹配 template.mock.ts 里 `{ name: 'n', table: 't', dateCol: 'c' }`。
	mockSourceEntry = regexp.MustCompile(`\{ name: '([a-z0-9_]+)', table: '([a-z0-9_]+)', dateCol: '([a-z0-9_]*)' \}`)
	// mockColumnsKey 匹配 TEMPLATE_SOURCE_COLUMNS 块里缩进两格的 `name: [`。
	mockColumnsKey = regexp.MustCompile(`(?m)^\s{2}([a-z0-9_]+):\s*\[`)
)

func readRepoFile(t *testing.T, root string, parts ...string) string {
	t.Helper()
	p := filepath.Join(append([]string{root}, parts...)...)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读取失败 %s: %v", p, err)
	}
	return string(b)
}

// goReportSources 解析后端内置取数源注册表 templateRowSources。
func goReportSources(t *testing.T, root string) []reportSourceTriple {
	t.Helper()
	src := readRepoFile(t, root, "internal", "modules", "report", "template_data.go")
	var out []reportSourceTriple
	for _, m := range goSourceEntry.FindAllStringSubmatch(src, -1) {
		out = append(out, reportSourceTriple{Name: m[1], Table: m[3], DateCol: m[4]})
	}
	return out
}

// mockReportSources 解析前端 mock 的 TEMPLATE_SOURCES 列表。
func mockReportSources(t *testing.T, root string) []reportSourceTriple {
	t.Helper()
	src := readRepoFile(t, root, "web", "src", "pages", "report", "template.mock.ts")
	var out []reportSourceTriple
	for _, m := range mockSourceEntry.FindAllStringSubmatch(src, -1) {
		out = append(out, reportSourceTriple{Name: m[1], Table: m[2], DateCol: m[3]})
	}
	return out
}

// mockReportSourceColumns 解析前端 mock 的 TEMPLATE_SOURCE_COLUMNS 键（= 有列名提示的源）。
func mockReportSourceColumns(t *testing.T, root string) []string {
	t.Helper()
	src := readRepoFile(t, root, "web", "src", "pages", "report", "template.mock.ts")
	start := strings.Index(src, "const TEMPLATE_SOURCE_COLUMNS")
	if start < 0 {
		t.Fatal("未找到 TEMPLATE_SOURCE_COLUMNS")
	}
	end := strings.Index(src[start:], "\n}\n")
	if end < 0 {
		t.Fatal("TEMPLATE_SOURCE_COLUMNS 块未闭合")
	}
	var out []string
	for _, m := range mockColumnsKey.FindAllStringSubmatch(src[start:start+end], -1) {
		out = append(out, m[1])
	}
	return out
}

func sortedNames(xs []reportSourceTriple) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, x.Name)
	}
	sort.Strings(out)
	return out
}

// TestReportTemplateSourcesMatchMock 门禁：后端 templateRowSources 与前端 mock 的 TEMPLATE_SOURCES
// 必须逐项一致（名称 / 表名 / 期间列），且 TEMPLATE_SOURCE_COLUMNS 的键集合 == 源名集合，防止跨语言漂移。
func TestReportTemplateSourcesMatchMock(t *testing.T) {
	root := repoRoot(t)
	goSrc := goReportSources(t, root)
	mock := mockReportSources(t, root)
	if len(goSrc) == 0 {
		t.Fatal("未解析到 templateRowSources（检查解析正则是否与源码格式同步）")
	}
	if len(mock) == 0 {
		t.Fatal("未解析到 mock TEMPLATE_SOURCES（检查解析正则是否与 mock 格式同步）")
	}
	byNameGo := map[string]reportSourceTriple{}
	for _, x := range goSrc {
		if _, dup := byNameGo[x.Name]; dup {
			t.Errorf("后端注册表数据源重名: %s", x.Name)
		}
		byNameGo[x.Name] = x
	}
	byNameMock := map[string]reportSourceTriple{}
	for _, x := range mock {
		if _, dup := byNameMock[x.Name]; dup {
			t.Errorf("mock TEMPLATE_SOURCES 数据源重名: %s", x.Name)
		}
		byNameMock[x.Name] = x
	}
	for name, g := range byNameGo {
		m, ok := byNameMock[name]
		if !ok {
			t.Errorf("mock 缺数据源 %s（后端有、前端无）", name)
			continue
		}
		if g.String() != m.String() {
			t.Errorf("数据源 %s 不一致：后端 %s，mock %s", name, g, m)
		}
	}
	for name := range byNameMock {
		if _, ok := byNameGo[name]; !ok {
			t.Errorf("mock 多出数据源 %s（前端有、后端无）", name)
		}
	}

	cols := mockReportSourceColumns(t, root)
	if len(cols) == 0 {
		t.Fatal("未解析到 TEMPLATE_SOURCE_COLUMNS 键")
	}
	if got, want := strings.Join(sortedStrings(cols), ","), strings.Join(sortedNames(goSrc), ","); got != want {
		t.Errorf("列名提示覆盖的源与后端注册表不一致：\n mock=%s\n  go =%s", got, want)
	}

	t.Logf("后端 %d 源、mock %d 源、列名提示 %d 源，逐项一致", len(goSrc), len(mock), len(cols))
}

func sortedStrings(xs []string) []string {
	out := append([]string(nil), xs...)
	sort.Strings(out)
	return out
}
