package selfcheck

import (
	"strings"
	"testing"
)

// 官方表样（内置只读）跨语言门禁：后端 official_templates.go 的 25 张内置表样（2020 规范 25 个上传接口）必须与前端
// template.mock.ts 的 OFFICIAL_TEMPLATES 逐表一致（编号集合、接口编号、列字段标识的顺序）。
// 官方列定义来自 2020《数据互通共享技术规范》接口字段表，任何一侧改动都要同步，防止漂移。

type officialEntry struct {
	iface string
	keys  []string
}

// parseOfficial 从源码里抽出「编号 -> (接口编号, 列字段标识列表)」。
// codeMarker 形如 "official-（含前导引号）；ifaceMarker 为 Interface / interface 属性名；keyToken 为 Key / key。
func parseOfficial(src, codeMarker, ifaceMarker, keyToken string) map[string]officialEntry {
	out := map[string]officialEntry{}
	for _, part := range strings.Split(src, codeMarker)[1:] {
		code, rest, ok := cutDigits(part)
		if !ok {
			continue
		}
		e := officialEntry{iface: firstQuotedAfter(rest, ifaceMarker)}
		idx := 0
		for {
			f := strings.Index(rest[idx:], keyToken)
			if f < 0 {
				break
			}
			idx += f
			name, next, ok2 := keyNameAt(rest, idx, keyToken)
			if ok2 {
				e.keys = append(e.keys, name)
			}
			if next > idx {
				idx = next
			} else {
				idx++
			}
		}
		out["official-"+code] = e
	}
	return out
}

func cutDigits(s string) (string, string, bool) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return "", s, false
	}
	return s[:i], s[i:], true
}

// keyNameAt 判断位置 i 处是否为形如 Key: "xxx" / key: 'xxx' 的字段标识定义。
func keyNameAt(s string, i int, keyToken string) (string, int, bool) {
	if i > 0 {
		c := s[i-1]
		if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return "", i + len(keyToken), false
		}
	}
	j := i + len(keyToken)
	for j < len(s) && s[j] == ' ' {
		j++
	}
	if j >= len(s) || s[j] != ':' {
		return "", i + len(keyToken), false
	}
	j++
	for j < len(s) && s[j] == ' ' {
		j++
	}
	if j >= len(s) || (s[j] != '"' && s[j] != '\'') {
		return "", i + len(keyToken), false
	}
	q := s[j]
	j++
	end := strings.IndexByte(s[j:], q)
	if end < 0 {
		return "", i + len(keyToken), false
	}
	return s[j : j+end], j + end + 1, true
}

// firstQuotedAfter 取属性名 marker 之后首个引号内的内容（接口编号）。
func firstQuotedAfter(s, marker string) string {
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	rest := s[i+len(marker):]
	q := strings.IndexAny(rest, "\"'")
	if q < 0 {
		return ""
	}
	quote := rest[q]
	rest2 := rest[q+1:]
	end := strings.IndexByte(rest2, quote)
	if end < 0 {
		return ""
	}
	return rest2[:end]
}

func TestOfficialTemplatesMatchMock(t *testing.T) {
	root := repoRoot(t)
	goSrc := readRepoFile(t, root, "internal", "modules", "report", "official_templates.go")
	mockSrc := readRepoFile(t, root, "web", "src", "pages", "report", "template.mock.ts")

	goMap := parseOfficial(sliceBetween(t, goSrc, "var officialTemplates = []OfficialTemplate{", "func OfficialTemplates()"), "\"official-", "Interface", "Key")
	mockMap := parseOfficial(sliceBetween(t, mockSrc, "const OFFICIAL_TEMPLATES: OfficialTemplate[] = [", "defineMock(["), "'official-", "interface", "key")

	if len(goMap) != 25 {
		t.Fatalf("后端内置官方表样解析到 %d 张，期望 25 张（解析正则可能与源码格式脱节）", len(goMap))
	}
	if len(mockMap) != len(goMap) {
		t.Fatalf("前端 mock 官方表样 %d 张 != 后端 %d 张", len(mockMap), len(goMap))
	}
	for code, g := range goMap {
		m, ok := mockMap[code]
		if !ok {
			t.Errorf("mock 缺官方表样 %s（后端有、前端无）", code)
			continue
		}
		if g.iface != m.iface {
			t.Errorf("%s 接口编号不一致：后端 %q，mock %q", code, g.iface, m.iface)
		}
		if len(g.keys) == 0 || len(m.keys) == 0 {
			t.Errorf("%s 列字段解析为空（后端 %d、mock %d）", code, len(g.keys), len(m.keys))
			continue
		}
		if strings.Join(g.keys, ",") != strings.Join(m.keys, ",") {
			t.Errorf("%s 列字段不一致：\n 后端=%s\n mock=%s", code, strings.Join(g.keys, ","), strings.Join(m.keys, ","))
		}
	}
	for code := range mockMap {
		if _, ok := goMap[code]; !ok {
			t.Errorf("mock 多出官方表样 %s（前端有、后端无）", code)
		}
	}
	if !strings.Contains(mockSrc, "'/report-templates/official'") {
		t.Error("mock 未注册 GET /report-templates/official 桩路由")
	}
	t.Logf("后端 %d 张官方表样与前端 mock 逐表一致", len(goMap))
}

// sliceBetween 取 src 中 [start, end) 之间的内容。
func sliceBetween(t *testing.T, src, start, end string) string {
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
