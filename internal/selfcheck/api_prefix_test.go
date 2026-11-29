package selfcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	// backendRoute 匹配业务模块的路由注册：r.GET("/controls/tasks", ...)（r 是 /api/v1 根分组）。
	backendRoute = regexp.MustCompile(`\br\.(?:GET|POST|PUT|DELETE|PATCH|Any)\(\s*"([^"]*)"`)
	// frontendAPICall 匹配页面里的接口调用：api.get<Page<Report>>('/reports', ...)（泛型可嵌套）。
	frontendAPICall = regexp.MustCompile("\\bapi\\.(?:get|post|put|delete|patch|upload|download|request)\\s*(?:<[^()]*>)?\\(\\s*[\"'`]([^\"'`]+)[\"'`]")
	// mockURL 匹配 *.mock.ts 里的桩：{ method: 'GET', url: '/reports' }。
	mockURL = regexp.MustCompile("\\burl:\\s*[\"'`]([^\"'`]+)[\"'`]")
)

// mockOnlyAPIPrefixes 是「前端 mock 专用、后端暂无对应路由」的路径前缀白名单。
// thermal3d：三维温度场点云页（纯前端 Three.js 演示）的场数据由 thermal3d.mock.ts 合成，
// 真实取数需要点表测点坐标（x/y/z），待甲方点表口径一并落地（见 docs-biz/09）。
var mockOnlyAPIPrefixes = map[string]bool{"thermal3d": true}

// walkFiles 递归收集 dir 下扩展名命中的文件（相对仓库根的斜杠路径）。
func walkFiles(t *testing.T, root, dir string, exts ...string) []string {
	t.Helper()
	abs := filepath.Join(root, dir)
	if _, err := os.Stat(abs); err != nil {
		return nil
	}
	var out []string
	err := filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "dist", ".git", "locales":
				return filepath.SkipDir
			}
			return nil
		}
		for _, e := range exts {
			if strings.HasSuffix(p, e) {
				rel, rerr := filepath.Rel(root, p)
				if rerr != nil {
					return rerr
				}
				out = append(out, filepath.ToSlash(rel))
				return nil
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败: %v", dir, err)
	}
	sort.Strings(out)
	return out
}

// firstSegment 取路径的第一段（去掉查询串与前导斜杠）。
func firstSegment(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	for _, seg := range strings.Split(p, "/") {
		if seg != "" {
			return seg
		}
	}
	return ""
}

// backendPrefixes 汇总后端已注册的业务路由一级前缀（如 controls、report-templates、wf-defs）。
func backendPrefixes(t *testing.T, root string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, dir := range []string{"internal", "plugins"} {
		for _, f := range walkFiles(t, root, dir, ".go") {
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
			if err != nil {
				t.Fatalf("读取 %s 失败: %v", f, err)
			}
			for _, m := range backendRoute.FindAllStringSubmatch(string(b), -1) {
				if seg := firstSegment(m[1]); seg != "" {
					out[seg] = true
				}
			}
		}
	}
	return out
}

// frontendPrefixes 汇总前端页面接口调用（api.<verb>(...)）与 *.mock.ts 桩 url 的一级前缀 -> 出现文件。
func frontendPrefixes(t *testing.T, root string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	add := func(seg, file string) {
		if seg == "" {
			return
		}
		out[seg] = append(out[seg], file)
	}
	for _, f := range walkFiles(t, root, "web/src/pages", ".ts", ".tsx") {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		src := string(b)
		for _, m := range frontendAPICall.FindAllStringSubmatch(src, -1) {
			add(firstSegment(m[1]), f)
		}
		if strings.HasSuffix(f, ".mock.ts") {
			for _, m := range mockURL.FindAllStringSubmatch(src, -1) {
				add(firstSegment(m[1]), f)
			}
		}
	}
	return out
}

// TestFrontendAPIPrefixesMatchBackend 门禁：前端页面调用的接口一级前缀必须落在后端已注册路由里，
// 防止「路径前缀写错」（如 /regreport 与 /regreports 混用）到运行时才 404；
// mock 专用前缀走显式白名单，且白名单条目必须仍在使用（否则视为过期、要求清理）。
func TestFrontendAPIPrefixesMatchBackend(t *testing.T) {
	root := repoRoot(t)
	be := backendPrefixes(t, root)
	if len(be) < 20 {
		t.Fatalf("只解析到 %d 个后端路由前缀，解析正则可能已与源码格式脱节", len(be))
	}
	fe := frontendPrefixes(t, root)
	if len(fe) < 20 {
		t.Fatalf("只解析到 %d 个前端接口前缀，解析正则可能已与前端写法脱节", len(fe))
	}
	var unknown []string
	for seg, files := range fe {
		if be[seg] || mockOnlyAPIPrefixes[seg] {
			continue
		}
		unknown = append(unknown, seg+" <- "+strings.Join(dedupe(files), ", "))
	}
	sort.Strings(unknown)
	for _, u := range unknown {
		t.Errorf("前端调用的一级前缀在后端没有路由：%s", u)
	}
	for seg := range mockOnlyAPIPrefixes {
		if _, ok := fe[seg]; !ok {
			t.Errorf("白名单前缀 %s 已无任何前端调用，请从 mockOnlyAPIPrefixes 移除", seg)
		}
	}
	t.Logf("后端前缀 %d 个、前端前缀 %d 个（白名单 %d 个）", len(be), len(fe), len(mockOnlyAPIPrefixes))
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if seen[x] {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}
