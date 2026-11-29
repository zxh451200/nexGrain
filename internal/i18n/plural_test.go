package i18n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// pluralBaseKeys 是框架区「两语言复数写法不对称」的命名空间键（见 docs-biz/09 §2 框架方清单）：
// 框架区 settings 的 zh 只有基准键、en 只有 _one/_other，i18next 渲染带 count 的文案时
// 基准键 / _one / _other 任一缺失就会直接显示原始 key。用户区按「框架 → 用户」覆盖补齐。
var pluralBaseKeys = []string{
	"settings.security.times",
	"settings.security.minutes",
}

// TestPluralKeysResolvedAfterOverride 是提交前门禁：
// 断言「框架 + 用户」合并后，zh-CN / en-US 两种语言的复数键（基准 + _one + _other）都齐全。
// 这样即便框架区日后自行修好不对称，或用户区覆盖被误删，只要最终合并结果缺项就会红。
func TestPluralKeysResolvedAfterOverride(t *testing.T) {
	root, err := FindRepoRoot("")
	if err != nil {
		t.Fatalf("find repo root: %v", err)
	}
	// 合并顺序与前端一致：框架 → 用户（同名 key 用户覆盖）
	layers := []string{
		filepath.Join(root, "web", "src", "framework", "modules", "settings", "locales"),
		filepath.Join(root, "web", "src", "locales"),
	}
	for _, lang := range []string{"zh-CN", "en-US"} {
		merged := map[string]string{}
		for _, dir := range layers {
			p := filepath.Join(dir, lang+".json")
			raw, readErr := os.ReadFile(p)
			if readErr != nil {
				continue // 该层可能不存在（例如未提供该语言的框架文案）
			}
			var v map[string]any
			if jsonErr := json.Unmarshal(raw, &v); jsonErr != nil {
				t.Fatalf("%s: 解析失败: %v", p, jsonErr)
			}
			for k, val := range FlattenKeys(v) {
				merged[k] = val
			}
		}
		for _, base := range pluralBaseKeys {
			for _, suffix := range []string{"", "_one", "_other"} {
				if _, ok := merged[base+suffix]; !ok {
					t.Errorf("%s 合并后缺 %q：i18next 复数键不全会直接显示原始 key；请检查框架区不对称是否仍需 web/src/locales/%s.json 覆盖补齐（见 docs-biz/09 §2）", lang, base+suffix, lang)
				}
			}
		}
	}

	// 反证保护：框架区一旦被修成两语言对称，也应继续通过（合并结果不变），不会误报。
	t.Logf("复数键检查通过：%d 个命名空间键 × 2 语言 × 3 形态", len(pluralBaseKeys))
}
