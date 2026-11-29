package selfcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 本文件把「小程序（uni-app，独立工程 miniapp/）」也纳入跨语言资产一致性门禁：
//   ① pages.json 声明的页面 ↔ miniapp/src/pages/**.vue 双向一致（无孤儿页、无死路由）；
//   ② tabBar 的 pagePath 必须是已声明页面；
//   ③ 小程序 api 层调用的接口一级前缀必须落在后端已注册路由里。
// 与 TestFrontendAPIPrefixesMatchBackend（只扫 web/src/pages）互补，覆盖第二个消费端。

// miniappFrameworkPrefixes 是「由框架区（modules/，不在 internal/plugins 扫描范围内）提供、
// 小程序按契约调用」的一级前缀白名单：登录/验证码/当前用户/登出属于框架 auth 模块。
var miniappFrameworkPrefixes = map[string]bool{"auth": true}

// miniappAPICall 匹配小程序 api 层的接口调用字面量（含带泛型与模板串的写法）：
//
//	return get<PageResult<AlarmItem>>('/alarms', {...})
//	return post<AlarmItem>(`/alarms/${id}/status`, payload)
var miniappAPICall = regexp.MustCompile("\\breturn\\s+(?:get|post|put|delete|del|upload|download)\\s*(?:<[^()]*>)?\\(\\s*[\"'`]([^\"'`]+)[\"'`]")

type miniappPages struct {
	Pages []struct {
		Path string `json:"path"`
	} `json:"pages"`
	TabBar struct {
		List []struct {
			PagePath string `json:"pagePath"`
		} `json:"list"`
	} `json:"tabBar"`
}

func readMiniappPages(t *testing.T, root string) miniappPages {
	t.Helper()
	p := filepath.Join(root, "miniapp", "src", "pages.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", p, err)
	}
	var out miniappPages
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("miniapp/src/pages.json 不是合法 JSON: %v", err)
	}
	if len(out.Pages) == 0 {
		t.Fatal("miniapp/src/pages.json 未声明任何页面")
	}
	return out
}

// TestMiniappPagesMatchVueFiles 门禁：pages.json ↔ .vue 双向一致 + tabBar 指向已声明页面。
func TestMiniappPagesMatchVueFiles(t *testing.T) {
	root := repoRoot(t)
	cfg := readMiniappPages(t, root)

	declared := map[string]bool{}
	for _, pg := range cfg.Pages {
		p := strings.TrimSpace(pg.Path)
		if p == "" {
			t.Errorf("pages.json 存在空 path")
			continue
		}
		if declared[p] {
			t.Errorf("pages.json 重复声明页面: %s", p)
		}
		declared[p] = true
		// path "pages/index/index" 对应文件 miniapp/src/pages/index/index.vue
		vue := filepath.ToSlash(filepath.Join("miniapp/src", p+".vue"))
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(vue))); err != nil {
			t.Errorf("pages.json 声明了 %s，但缺少文件 %s", p, vue)
		}
	}

	// 反向：src/pages 下的 .vue 必须全部已声明，避免孤儿页（无路由、打不开）。
	for _, f := range walkFiles(t, root, "miniapp/src/pages", ".vue") {
		rel := strings.TrimSuffix(strings.TrimPrefix(f, "miniapp/src/"), ".vue") // pages/index/index
		if !declared[rel] {
			t.Errorf("存在未在 pages.json 声明的页面文件: %s", f)
		}
	}

	for _, tb := range cfg.TabBar.List {
		if !declared[strings.TrimSpace(tb.PagePath)] {
			t.Errorf("tabBar.pagePath %q 未在 pages 中声明", tb.PagePath)
		}
	}
	t.Logf("小程序页面 %d 个、tabBar %d 项", len(cfg.Pages), len(cfg.TabBar.List))
}

// TestMiniappAPIPrefixesMatchBackend 门禁：小程序调用的接口一级前缀必须在后端有路由。
func TestMiniappAPIPrefixesMatchBackend(t *testing.T) {
	root := repoRoot(t)
	be := backendPrefixes(t, root)
	if len(be) < 20 {
		t.Fatalf("只解析到 %d 个后端路由前缀，解析正则可能已与源码格式脱节", len(be))
	}

	used := map[string][]string{}
	for _, f := range walkFiles(t, root, "miniapp/src/api", ".ts") {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		for _, m := range miniappAPICall.FindAllStringSubmatch(string(b), -1) {
			if seg := firstSegment(m[1]); seg != "" {
				used[seg] = append(used[seg], f)
			}
		}
	}
	if len(used) < 3 {
		t.Fatalf("只解析到 %d 个小程序接口前缀，解析正则可能已与 api 层写法脱节", len(used))
	}

	var unknown []string
	for seg, files := range used {
		if be[seg] || miniappFrameworkPrefixes[seg] {
			continue
		}
		unknown = append(unknown, seg+" <- "+strings.Join(dedupe(files), ", "))
	}
	sort.Strings(unknown)
	for _, u := range unknown {
		t.Errorf("小程序调用的一级前缀在后端没有路由：%s", u)
	}
	for seg := range miniappFrameworkPrefixes {
		if _, ok := used[seg]; !ok {
			t.Errorf("框架前缀白名单 %s 已无任何小程序调用，请从 miniappFrameworkPrefixes 移除", seg)
		}
	}
	t.Logf("后端前缀 %d 个、小程序前缀 %d 个（框架白名单 %d 个）", len(be), len(used), len(miniappFrameworkPrefixes))
}
