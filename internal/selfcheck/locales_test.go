package selfcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// loadUserLocale 读 config/locales/<name>.yaml 并扁平化成 key -> 文案（与 core/i18n 的 flatten 同口径）。
func loadUserLocale(t *testing.T, root, name string) map[string]string {
	t.Helper()
	p := filepath.Join(root, "config", "locales", name)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读取用户区语言包失败 %s: %v", p, err)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(b, &raw); err != nil {
		t.Fatalf("解析 %s 失败: %v", p, err)
	}
	out := map[string]string{}
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			if sub, ok := v.(map[string]any); ok {
				walk(key, sub)
				continue
			}
			out[key] = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	walk("", raw)
	return out
}

// TestUserBackendLocaleParity 门禁：用户区后端语言包 config/locales/{zh-CN,en-US}.yaml 的
// key 集合必须一致、文案非空（与前端 web/src/locales 的 TestLocaleParity 形成前后端双门禁）。
// 未新增后端文案（仅 .gitkeep）时跳过，避免空目录误报。
func TestUserBackendLocaleParity(t *testing.T) {
	root := repoRoot(t)
	zh := loadUserLocale(t, root, "zh-CN.yaml")
	en := loadUserLocale(t, root, "en-US.yaml")
	if len(zh) == 0 && len(en) == 0 {
		t.Skip("用户区未新增后端文案（config/locales 为空）")
	}
	for k, v := range zh {
		if v == "" {
			t.Errorf("zh-CN 文案为空: %s", k)
		}
		if _, ok := en[k]; !ok {
			t.Errorf("en-US 缺 key: %s", k)
		}
	}
	for k, v := range en {
		if v == "" {
			t.Errorf("en-US 文案为空: %s", k)
		}
		if _, ok := zh[k]; !ok {
			t.Errorf("zh-CN 缺 key: %s", k)
		}
	}
}
