package regreport

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/internal/modules/report"
)

// 报文模板（data 字段清单）门禁：
//   - 字段标识 key 非空且表内唯一、required ∈ {K,Y,N}、含官方必备列 czbz/zhgxsj；
//   - 1207/1208/1301/1302/1303/1304/1305/1501 直接复用 report 官方表样，字段（key/title/required 顺序）必须一致（防两处漂移）；
//   - 未知编号 404；编号在目录但归档原文未含字段表时 Have=false + 空字段；
//   - 返回值是深拷贝副本；
//   - 反证：在内存中把模板源文本改坏（required 改 X / 删一列）能被如实报红；测试不写源码文件。

func tplFieldKeys(fields []TemplateField) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.Key
	}
	return out
}

func wantReuseInterfaces() []string {
	return []string{"1207", "1208", "1301", "1302", "1303", "1304", "1305", "1501"}
}

func TestInterfaceTemplateShape(t *testing.T) {
	catalog := ReportInterfaces()
	if len(catalog) == 0 {
		t.Fatal("内置目录为空")
	}
	haveCount := 0
	for _, e := range catalog {
		tpl, err := ReportInterfaceTemplate(e.Number, e.Version)
		if err != nil {
			t.Fatalf("%s/%s 取模板失败: %v", e.Version, e.Number, err)
		}
		if tpl.Number != e.Number {
			t.Errorf("%s 编号不一致: %q", e.Number, tpl.Number)
		}
		if !tpl.Have {
			if tpl.Status != TemplateStatusMissing {
				t.Errorf("%s/%s 无字段表时状态应为 %q，实得 %q", e.Version, e.Number, TemplateStatusMissing, tpl.Status)
			}
			if len(tpl.Fields) != 0 {
				t.Errorf("%s/%s 无字段表时字段清单应为空，实得 %d", e.Version, e.Number, len(tpl.Fields))
			}
			continue
		}
		haveCount++
		if tpl.Status != TemplateStatusReady || tpl.Source == "" {
			t.Errorf("%s/%s 有字段表时状态/出处不得为空: status=%q source=%q", e.Version, e.Number, tpl.Status, tpl.Source)
		}
		if tpl.Version != IfaceVersion2020 {
			t.Errorf("%s/%s 有字段表但版本=%q（字段表只来自 2020 规范）", e.Version, e.Number, tpl.Version)
		}
		keys := map[string]bool{}
		for _, f := range tpl.Fields {
			if f.Key == "" || f.Title == "" {
				t.Errorf("%s/%s 存在空字段标识或空中文名: %+v", e.Version, e.Number, f)
			}
			if keys[f.Key] {
				t.Errorf("%s/%s 字段标识重复: %s", e.Version, e.Number, f.Key)
			}
			keys[f.Key] = true
			switch f.Required {
			case "K", "Y", "N":
			default:
				t.Errorf("%s/%s.%s required 非法: %q", e.Version, e.Number, f.Key, f.Required)
			}
		}
		last := tplFieldKeys(tpl.Fields)
		if len(last) < 2 || last[len(last)-2] != "czbz" || last[len(last)-1] != "zhgxsj" {
			t.Errorf("%s/%s 末两列应为 czbz/zhgxsj，实得 %v", e.Version, e.Number, last)
		}
	}
	if haveCount != 25 {
		t.Errorf("有字段表的接口数 = %d，期望 25（2020 规范 25 个上传接口）", haveCount)
	}
}

func TestInterfaceTemplateReuseMatchesReport(t *testing.T) {
	official := map[string][]string{}
	for _, tpl := range report.OfficialTemplates() {
		official[tpl.Interface] = nil
		for _, c := range tpl.Columns {
			official[tpl.Interface] = append(official[tpl.Interface], c.Key+"|"+c.Title+"|"+c.Required)
		}
	}
	for _, num := range wantReuseInterfaces() {
		want, ok := official[num]
		if !ok {
			t.Fatalf("report 官方表样缺编号 %s", num)
		}
		tpl, err := ReportInterfaceTemplate(num, IfaceVersion2020)
		if err != nil || !tpl.Have {
			t.Fatalf("%s 应复用 report 官方表样: have=%v err=%v", num, tpl.Have, err)
		}
		got := make([]string, 0, len(tpl.Fields))
		for _, f := range tpl.Fields {
			got = append(got, f.Key+"|"+f.Title+"|"+f.Required)
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s 报文模板字段与 report 官方表样不一致:\\n got =%v\\n want=%v", num, got, want)
		}
		if !strings.Contains(tpl.Source, "report") {
			t.Errorf("%s 出处应标注复用 report 官方表样: %q", num, tpl.Source)
		}
	}
}

func TestInterfaceTemplateExtracted(t *testing.T) {
	cases := []struct {
		number string
		count  int
		first  string
	}{
		{"1101", 24, "dwdm"},
		{"1103", 43, "cfdm"},
		{"1201", 45, "rkywdh"},
		{"1204", 37, "ckywdh"},
		{"1403", 29, "hth"},
	}
	for _, c := range cases {
		tpl, err := ReportInterfaceTemplate(c.number, IfaceVersion2020)
		if err != nil || !tpl.Have {
			t.Fatalf("%s 应有字段表: have=%v err=%v", c.number, tpl.Have, err)
		}
		if len(tpl.Fields) != c.count {
			t.Errorf("%s 字段数 = %d，期望 %d", c.number, len(tpl.Fields), c.count)
		}
		if tpl.Fields[0].Key != c.first {
			t.Errorf("%s 首字段 = %q，期望 %q", c.number, tpl.Fields[0].Key, c.first)
		}
	}
	// 页面换页处被拆断的中文名已按原文补全（反证见 TestTemplateSourceRedGreen）。
	tpl, _ := ReportInterfaceTemplate("1103", IfaceVersion2020)
	for _, f := range tpl.Fields {
		if f.Key == "ywfsfqfczz" && f.Title != "有无防鼠防雀防虫装置及设施" {
			t.Errorf("1103.ywfsfqfczz 中文名应补全为「有无防鼠防雀防虫装置及设施」，实得 %q", f.Title)
		}
	}
	tpl2, _ := ReportInterfaceTemplate("1201", IfaceVersion2020)
	for _, f := range tpl2.Fields {
		if f.Key == "djmgryxm" && f.Title != "登记门岗人员姓名" {
			t.Errorf("1201.djmgryxm 中文名应补全为「登记门岗人员姓名」，实得 %q", f.Title)
		}
	}
}

func TestInterfaceTemplateNotFound(t *testing.T) {
	if _, err := ReportInterfaceTemplate("9999", ""); err == nil {
		t.Error("未知编号应报错（前端 404）")
	}
	if _, err := ReportInterfaceTemplate("1101", "2099"); err == nil {
		t.Error("未知版本应报错（前端 404）")
	}
	if _, err := ReportInterfaceTemplate("1307", IfaceVersion2020); err == nil {
		t.Error("1307 不在 2020 目录，指定 2020 应报错")
	}
}

func TestInterfaceTemplateMissingFields(t *testing.T) {
	// 2022 字段表未取得电子版：2022 独有编号无字段表。
	tpl, err := ReportInterfaceTemplate("1307", "")
	if err != nil {
		t.Fatalf("1307 应命中目录（2022）：%v", err)
	}
	if tpl.Have || len(tpl.Fields) != 0 || tpl.Status != TemplateStatusMissing {
		t.Errorf("1307 应标注未含字段表: have=%v fields=%d status=%q", tpl.Have, len(tpl.Fields), tpl.Status)
	}
	// 同号异义：1207 于 2022 是倒仓、无 2022 字段表；指定 2022 应标注未含。
	tpl, err = ReportInterfaceTemplate("1207", IfaceVersion2022)
	if err != nil || tpl.Have {
		t.Errorf("1207/2022 应无字段表: have=%v err=%v", tpl.Have, err)
	}
}

func TestInterfaceTemplateFallbackAndCopy(t *testing.T) {
	// 缺省回退 2022→2020：1101、1207 均取到 2020 字段表。
	f1, err := ReportInterfaceTemplate("1101", "")
	if err != nil || !f1.Have || f1.Version != IfaceVersion2020 {
		t.Fatalf("1101 缺省应回退到 2020: have=%v version=%q err=%v", f1.Have, f1.Version, err)
	}
	f2, err := ReportInterfaceTemplate("1207", "")
	if err != nil || !f2.Have || f2.Version != IfaceVersion2020 || f2.Name == "" {
		t.Fatalf("1207 缺省应回退到 2020（粮食库存）: %+v err=%v", f2, err)
	}

	// 返回副本：改动返回值不污染内置数据。
	before := ReportInterfaceTemplateOrFail(t, "1101")
	mut := ReportInterfaceTemplateOrFail(t, "1101")
	mut.Fields[0].Key = "篡改"
	mut.Fields = append(mut.Fields, TemplateField{Key: "污染列", Title: "x", Required: "N"})
	mut.Name = "篡改"
	after := ReportInterfaceTemplateOrFail(t, "1101")
	if after.Name == "篡改" || after.Fields[0].Key == "篡改" || len(after.Fields) != len(before.Fields) {
		t.Errorf("改动返回值污染了内置模板（应返回深拷贝副本）: %+v", after)
	}
	all := ReportInterfaceTemplates()
	if len(all) != len(ReportInterfaces()) {
		t.Errorf("ReportInterfaceTemplates 条数 = %d，期望 %d", len(all), len(ReportInterfaces()))
	}
}

func ReportInterfaceTemplateOrFail(t *testing.T, number string) InterfaceTemplate {
	t.Helper()
	tpl, err := ReportInterfaceTemplate(number, IfaceVersion2020)
	if err != nil {
		t.Fatalf("%s 取模板失败: %v", number, err)
	}
	return tpl
}

func TestInterfaceTemplateHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := NewHandler(NewService(nil))
	g := e.Group("/api/v1")
	g.GET("/regreports/interfaces/:number/template", h.InterfaceTemplate)
	g.GET("/regreports/:id", func(c *gin.Context) { c.String(http.StatusOK, "detail") })

	// 已知编号：200 且有字段。
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/regreports/interfaces/1101/template", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "\"dwdm\"") {
		t.Fatalf("1101 模板应 200 且含 dwdm: %d %s", w.Code, w.Body.String())
	}
	// 未知编号：404，且不被 /regreports/:id 吞掉。
	w = httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/regreports/interfaces/9999/template", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("未知编号应 404，实得 %d %s", w.Code, w.Body.String())
	}
	// 未含字段表：200 + have=false。
	w = httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/regreports/interfaces/1307/template?version=2022", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "\"have\":false") {
		t.Fatalf("1307 应 200 且 have=false: %d %s", w.Code, w.Body.String())
	}
}

// ---------- 反证：源数据被改坏时如实报红（只在内存构造变异，不写源码） ----------

var srcFieldLine = regexp.MustCompile(`\{Key: "([^"]*)", Title: "([^"]*)", Required: "([^"]*)"`)
var srcEntryLine = regexp.MustCompile(`(?m)^\t"(\d{4})": \{Table: "([^"]*)", Fields: \[\]TemplateField\{$`)

// validateTemplateSource 对 template_data.go 文本做结构校验（与 TestInterfaceTemplateShape 同口径）。
func validateTemplateSource(src string) []string {
	var problems []string
	entries := srcEntryLine.FindAllStringIndex(src, -1)
	for i, loc := range entries {
		end := len(src)
		if i+1 < len(entries) {
			end = entries[i+1][0]
		}
		block := src[loc[1]:end]
		var keys []string
		for _, m := range srcFieldLine.FindAllStringSubmatch(block, -1) {
			keys = append(keys, m[1])
			switch m[3] {
			case "K", "Y", "N":
			default:
				problems = append(problems, "required 非法: "+m[1]+"="+m[3])
			}
		}
		seen := map[string]bool{}
		for _, k := range keys {
			if k == "" || seen[k] {
				problems = append(problems, "字段标识空或重复: "+k)
			}
			seen[k] = true
		}
		if len(keys) < 2 || keys[len(keys)-2] != "czbz" || keys[len(keys)-1] != "zhgxsj" {
			problems = append(problems, "末两列应为 czbz/zhgxsj")
		}
	}
	return problems
}

func TestTemplateSourceRedGreen(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败")
	}
	path := filepath.Join(filepath.Dir(file), "template_data.go")
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	if probs := validateTemplateSource(string(orig)); len(probs) != 0 {
		t.Fatalf("原始 template_data.go 不应报红: %v", probs)
	}

	// 反证 1：把某字段 required 改成 X。
	mutA := bytes.Replace(orig, []byte(`Required: "K"`), []byte(`Required: "X"`), 1)
	if bytes.Equal(mutA, orig) {
		t.Fatal("未找到可改的 Required: \"K\"")
	}
	if probs := validateTemplateSource(string(mutA)); len(probs) == 0 {
		t.Error("required 改成 X 后应如实报红，但没有")
	}

	// 反证 2：删掉一列（czbz）。
	idx := bytes.Index(orig, []byte(`{Key: "czbz", Title: "操作标志"`))
	if idx < 0 {
		t.Fatal("未找到 czbz 列")
	}
	lineStart := bytes.LastIndexByte(orig[:idx], '\n') + 1
	lineEnd := bytes.IndexByte(orig[idx:], '\n')
	mutB := append(append([]byte{}, orig[:lineStart]...), orig[idx+lineEnd+1:]...)
	if probs := validateTemplateSource(string(mutB)); len(probs) == 0 {
		t.Error("删掉 czbz 列后应如实报红，但没有")
	}

	// 变异只在内存中构造：测试期间源码文件必须保持不变（进程被中断也不会留下改坏的源码）。
	if after := mustRead(t, path); !bytes.Equal(after, orig) {
		t.Fatalf("测试期间源码文件被改动: %s", path)
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", p, err)
	}
	return b
}
