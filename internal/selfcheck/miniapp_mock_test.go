package selfcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 本文件把「小程序 api 层（miniapp/src/api/）的离线可跑能力」纳入门禁：
//   ① 每个 api 模块里每个导出的接口函数都恰好有一条 if (USE_MOCK) 分支
//      （P0 全量走 mock；缺分支意味着该函数在演示/联调时才会真的走网络）；
//   ② api 层引用的 mock 助手（mockXxx）必须有定义（mock.ts 导出，或同文件内本地函数）；
//   ③ mock.ts 的导出不应是死代码（未被任何 api 模块引用），除非在 miniappMockUnusedWhitelist 里注明原因。
// 与 web 的 TestPageAPICallsHaveMockRoutes（页面调用 ↔ *.mock.ts 桩路由）同构，覆盖第二个消费端。

// miniappNonAPIFiles 是请求适配层 / 类型 / 桩本身，不参与 api 函数 mock 分支统计。
var miniappNonAPIFiles = map[string]bool{"mock.ts": true, "request.ts": true, "types.ts": true}

var (
	// miniappMockBranch 匹配 mock 分支开关。
	miniappMockBranch = regexp.MustCompile(`if\s*\(\s*USE_MOCK\s*\)`)
	// miniappExportFunc 匹配 api 模块导出的接口函数（含 async）。
	miniappExportFunc = regexp.MustCompile(`(?m)^export\s+(?:async\s+)?function\s+(\w+)`)
	// miniappMockUse 匹配 api 层引用到的 mock 助手名（mock 开头驼峰）。
	miniappMockUse = regexp.MustCompile(`\b(mock[A-Z]\w*)\b`)
	// miniappMockDef 匹配 mock 助手定义（导出或本地 function / const）。
	miniappMockDef = regexp.MustCompile(`\b(?:export\s+)?(?:async\s+)?function\s+(mock[A-Z]\w*)|\b(?:export\s+)?const\s+(mock[A-Z]\w*)\s*[:=]`)
)

// miniappMockUnusedWhitelist：mock.ts 中「有定义但暂未被 api 层引用」的导出 -> 原因。
// 空表意味着 mock.ts 的每个 mockXxx 导出都必须被某个 api 模块引用。
var miniappMockUnusedWhitelist = map[string]string{
	"mockDelayMs": "mockResponse / mockFail 内部使用的延迟助手，不对 api 层直接暴露",
	"mockZones":   "预留：库区列表页（P1）尚未接入小程序",
	"mockDevices": "预留：设备列表页（P1）尚未接入小程序",
}

// miniappAPIFiles 返回参与统计的 api 模块（排除 request/mock/types）。
func miniappAPIFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, f := range walkFiles(t, root, "miniapp/src/api", ".ts") {
		if miniappNonAPIFiles[filepath.Base(f)] {
			continue
		}
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// TestMiniappAPIFunctionsHaveMockBranch 门禁：api 层每个导出函数都有且仅有一条 mock 分支。
func TestMiniappAPIFunctionsHaveMockBranch(t *testing.T) {
	root := repoRoot(t)
	files := miniappAPIFiles(t, root)
	if len(files) < 4 {
		t.Fatalf("只发现 %d 个小程序 api 模块，扫描路径可能已与 miniapp/src/api 结构脱节", len(files))
	}
	total := 0
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		s := string(b)
		if !strings.Contains(s, "USE_MOCK") || !strings.Contains(s, "./request") {
			t.Errorf("%s 未从 ./request 导入 USE_MOCK", f)
		}
		funcs := miniappExportFunc.FindAllStringSubmatch(s, -1)
		if len(funcs) == 0 {
			t.Errorf("%s 未导出任何接口函数", f)
			continue
		}
		branches := len(miniappMockBranch.FindAllString(s, -1))
		if branches != len(funcs) {
			t.Errorf("%s：导出接口函数 %d 个，但 if (USE_MOCK) 分支 %d 个（应逐函数各一条）", f, len(funcs), branches)
		}
		total += len(funcs)
	}
	t.Logf("小程序 api 模块 %d 个、接口函数 %d 个，逐函数各一条 mock 分支", len(files), total)
}

// TestMiniappMockHelpersAreDefined 门禁：api 层引用的 mock 助手必须有定义，且 mock.ts 无死导出。
func TestMiniappMockHelpersAreDefined(t *testing.T) {
	root := repoRoot(t)
	files := miniappAPIFiles(t, root)
	if len(files) < 4 {
		t.Fatalf("只发现 %d 个小程序 api 模块", len(files))
	}

	mockB, err := os.ReadFile(filepath.Join(root, "miniapp", "src", "api", "mock.ts"))
	if err != nil {
		t.Fatalf("读取 miniapp/src/api/mock.ts 失败: %v", err)
	}
	defined := map[string]bool{}
	exported := map[string]bool{}
	for _, m := range miniappMockDef.FindAllStringSubmatch(string(mockB), -1) {
		name := m[1]
		if name == "" {
			name = m[2]
		}
		defined[name] = true
		exported[name] = true
	}

	used := map[string][]string{}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f, err)
		}
		s := string(b)
		// 同文件内的本地 mock 函数同样算定义（如 auth.ts 的 mockUserPlaceholder）。
		for _, m := range miniappMockDef.FindAllStringSubmatch(s, -1) {
			name := m[1]
			if name == "" {
				name = m[2]
			}
			defined[name] = true
		}
		for _, m := range miniappMockUse.FindAllStringSubmatch(s, -1) {
			used[m[1]] = append(used[m[1]], f)
		}
	}
	if len(used) < 10 {
		t.Fatalf("只解析到 %d 个 mock 助手引用，解析正则可能已与 api 层写法脱节", len(used))
	}

	var undef []string
	for name, fs := range used {
		if !defined[name] {
			undef = append(undef, name+" <- "+strings.Join(dedupe(fs), ", "))
		}
	}
	sort.Strings(undef)
	for _, u := range undef {
		t.Errorf("api 层引用了未定义的 mock 助手：%s", u)
	}

	var dead []string
	for name := range exported {
		if _, ok := used[name]; ok {
			continue
		}
		if miniappMockUnusedWhitelist[name] == "" {
			dead = append(dead, name)
		}
	}
	sort.Strings(dead)
	for _, d := range dead {
		t.Errorf("mock.ts 导出的 %s 未被任何 api 模块引用（死代码），请删除或加入 miniappMockUnusedWhitelist", d)
	}
	for name := range miniappMockUnusedWhitelist {
		if !exported[name] {
			t.Errorf("白名单 %s 已不在 mock.ts 导出，请从 miniappMockUnusedWhitelist 移除", name)
		}
	}
	t.Logf("mock 助手定义 %d 个、api 层引用 %d 个、豁免 %d 个", len(exported), len(used), len(miniappMockUnusedWhitelist))
}
