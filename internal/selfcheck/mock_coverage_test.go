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
	// mockRoute 匹配 *.mock.ts 里的桩路由：{ method: 'POST', url: '/pesticides/:id/flow' }。
	mockRoute = regexp.MustCompile(`method:\s*'([A-Z]+)'\s*,\s*url:\s*'([^']+)'`)
	// mockBase 匹配批量 CRUD 桩的基址：createCrudMock({ base: '/jobs' })，视为对所有方法生效。
	mockBase = regexp.MustCompile(`base:\s*'([^']+)'`)
	// pageAPICall 匹配页面里的接口调用字面量：前缀用宽松的 [^()]，泛型可嵌套；
	// 引号形式覆盖单引号、双引号与反引号模板串（反引号用正则转义 \x60 表达）。
	pageAPICall = regexp.MustCompile("\\bapi\\.(get|post|put|delete|patch|upload|download|request)\\b[^()]{0,60}?\\(\\s*['\"\\x60]([^'\"\\x60]+)['\"\\x60]")
)

// mockCoverageWhitelist 是「页面调用了、但没有也不需要 mock 桩」的例外：归一化路径或原始字面量 -> 原因。
// 只有确认该调用在 mock 模式下不经过 axios 适配层时才可加入；否则说明 P0 mock 模式会 404。
var mockCoverageWhitelist = map[string]string{}

// duplicateMockRouteWhitelist 是「同一 method+路径有意在两个 *.mock.ts 里各注册一次」的例外：路由 key -> 原因。
// 空表意味着：每个 method+归一化路径在整个 web 下只能由一个 *.mock.ts 注册（先注册者生效、后者被遮蔽）。
var duplicateMockRouteWhitelist = map[string]string{}

// normalizeRoute 把路径归一化成「段/段」形式：动态段（:id 或 ${...}）统一成 :，
// 以便把前端模板串（/pesticides/${id}/flow）与 mock 声明（/pesticides/:id/flow）对齐。
func normalizeRoute(p string) string {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	var segs []string
	for _, s := range strings.Split(p, "/") {
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, ":") || strings.HasPrefix(s, "$") {
			segs = append(segs, ":")
			continue
		}
		segs = append(segs, s)
	}
	return strings.Join(segs, "/")
}

// mockRoutes 汇总 web 下所有 *.mock.ts 已声明的桩路由，形如 "POST a/b/:c" 与通配的 "ANY a/b"。
func mockRoutes(t *testing.T, root string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, f := range walkFiles(t, root, "web/src", ".ts") {
		if !strings.HasSuffix(f, ".mock.ts") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		s := string(b)
		for _, m := range mockRoute.FindAllStringSubmatch(s, -1) {
			out[m[1]+" "+normalizeRoute(m[2])] = true
		}
		for _, m := range mockBase.FindAllStringSubmatch(s, -1) {
			out["ANY "+normalizeRoute(m[1])] = true
		}
	}
	return out
}

// coveredByMock 判断一次前端调用是否已有桩路由。
// 精确匹配（method/ANY + 归一化路径）优先；当路径含动态段（\${...} / :x，含被静态解析截断的模板串）时，
// 退化为「段前缀」或「同段数 + 末段动态」匹配 —— 这两类写法无法从字面量还原具体段，只能放宽。
func coveredByMock(routes map[string]bool, method, literal, norm string) bool {
	verbs := []string{method, "ANY"}
	for _, v := range verbs {
		if routes[v+" "+norm] {
			return true
		}
	}
	if !strings.Contains(literal, "${") && !strings.HasSuffix(norm, ":") {
		return false
	}
	segs := strings.Split(norm, "/")
	lastDyn := segs[len(segs)-1] == ":"
	head := norm
	if lastDyn && len(segs) > 1 {
		head = strings.Join(segs[:len(segs)-1], "/")
	}
	for _, v := range verbs {
		for key := range routes {
			if !strings.HasPrefix(key, v+" ") {
				continue
			}
			rp := strings.TrimPrefix(key, v+" ")
			if strings.HasPrefix(rp, norm+"/") {
				return true
			}
			if lastDyn && len(strings.Split(rp, "/")) == len(segs) && strings.HasPrefix(rp, head+"/") {
				return true
			}
		}
	}
	return false
}

// TestPageAPICallsHaveMockRoutes
// P0 全量走 mock / 模拟器，缺桩会在演示与 e2e 里表现为运行时 404（pesticide 流转曾漏桩）。
func TestPageAPICallsHaveMockRoutes(t *testing.T) {
	root := repoRoot(t)
	routes := mockRoutes(t, root)
	if len(routes) < 100 {
		t.Fatalf("只解析到 %d 条 mock 桩路由，解析正则可能已与 mock 写法脱节", len(routes))
	}
	pagesDir := filepath.Join(root, "web", "src", "pages")
	entries, err := os.ReadDir(pagesDir)
	if err != nil {
		t.Fatalf("读取页面目录失败: %v", err)
	}
	var problems []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(pagesDir, e.Name())
		files, ferr := os.ReadDir(dir)
		if ferr != nil {
			t.Fatalf("读取 %s 失败: %v", e.Name(), ferr)
		}
		hasMock := false
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".mock.ts") {
				hasMock = true
			}
		}
		if !hasMock {
			continue
		}
		for _, f := range files {
			name := f.Name()
			if f.IsDir() || strings.HasSuffix(name, ".mock.ts") {
				continue
			}
			if !strings.HasSuffix(name, ".ts") && !strings.HasSuffix(name, ".tsx") {
				continue
			}
			b, rerr := os.ReadFile(filepath.Join(dir, name))
			if rerr != nil {
				t.Fatalf("读取 %s 失败: %v", name, rerr)
			}
			for _, m := range pageAPICall.FindAllStringSubmatch(string(b), -1) {
				literal := m[2]
				if strings.HasSuffix(literal, "/") {
					continue // 拼接式路径（'/videolinks/' + id + '/check'）字面量不完整，跳过
				}
				method := strings.ToUpper(m[1])
				switch method {
				case "DEL":
					method = "DELETE"
				case "REQUEST", "UPLOAD", "DOWNLOAD":
					method = "ANY"
				}
				norm := normalizeRoute(literal)
				if coveredByMock(routes, method, literal, norm) {
					continue
				}
				if _, ok := mockCoverageWhitelist[norm]; ok {
					continue
				}
				if _, ok := mockCoverageWhitelist[literal]; ok {
					continue
				}
				problems = append(problems, e.Name()+"/"+name+"  "+method+" "+norm)
			}
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Errorf("页面调用的接口在 *.mock.ts 里没有桩路由（P0 mock 模式会 404）：%s", p)
	}
	t.Logf("mock 桩路由 %d 条，缺少桩的调用 %d 处", len(routes), len(problems))
}

// TestMockRoutesUniqueAcrossPages 门禁：同一个 method+路径不能由两个 *.mock.ts 各注册一次。
// Vite 按目录名排序 eager glob 页面 mock，后注册的同名路由会被先注册的遮蔽 ——
// 这正是「大屏聚合接口被 /reports/:id 吞掉」与「wf-* 桩被 wfdesign 遮蔽」两类真 bug 的共同成因。
func TestMockRoutesUniqueAcrossPages(t *testing.T) {
	root := repoRoot(t)
	owners := map[string]map[string]bool{}
	for _, f := range walkFiles(t, root, "web/src", ".ts") {
		if !strings.HasSuffix(f, ".mock.ts") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		for _, m := range mockRoute.FindAllStringSubmatch(string(b), -1) {
			key := m[1] + " " + normalizeRoute(m[2])
			if owners[key] == nil {
				owners[key] = map[string]bool{}
			}
			owners[key][f] = true
		}
	}
	if len(owners) < 100 {
		t.Fatalf("只解析到 %d 条 mock 桩路由，解析正则可能已与 mock 写法脱节", len(owners))
	}
	var keys []string
	for k, files := range owners {
		if len(files) > 1 && duplicateMockRouteWhitelist[k] == "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		var files []string
		for f := range owners[k] {
			files = append(files, f)
		}
		sort.Strings(files)
		t.Errorf("mock 桩路由被重复注册（先注册者生效、后者被遮蔽）：%s <- %s", k, strings.Join(files, ", "))
	}
	t.Logf("mock 桩路由 %d 条，跨文件重复 %d 条", len(owners), len(keys))
}
