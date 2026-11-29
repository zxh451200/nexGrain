package selfcheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// e2eScriptRefRe 匹配 README 中对聚焦脚本的引用，形如 e2e/<name>.mjs。
var e2eScriptRefRe = regexp.MustCompile(`e2e/([A-Za-z0-9_.\-]+)\.mjs`)

// e2eMinScripts 是 e2e/ 聚焦脚本的最小数量：目录被清空后本门禁不准空转通过。
const e2eMinScripts = 19

// TestE2EScriptsRegisteredInReadme 门禁：e2e/ 聚焦脚本 ↔ e2e/README.md 登记双向一致。
// 正向：磁盘上每个 *.mjs 都要在 README 里出现；反向：README 引用的 e2e/<name>.mjs 都要真实存在。
func TestE2EScriptsRegisteredInReadme(t *testing.T) {
	root := repoRoot(t)
	e2eDir := filepath.Join(root, "e2e")
	readme := filepath.Join(e2eDir, "README.md")

	rb, err := os.ReadFile(readme)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", readme, err)
	}
	readmeText := string(rb)

	hits, err := filepath.Glob(filepath.Join(e2eDir, "*.mjs"))
	if err != nil {
		t.Fatalf("列出 e2e/*.mjs 失败: %v", err)
	}
	scripts := make([]string, 0, len(hits))
	for _, h := range hits {
		scripts = append(scripts, filepath.Base(h))
	}
	sort.Strings(scripts)

	if len(scripts) < e2eMinScripts {
		t.Fatalf("e2e/ 聚焦脚本仅 %d 个，预期 >= %d（目录被清空时本门禁会空转，故直接失败）", len(scripts), e2eMinScripts)
	}

	t.Run("磁盘脚本都在 README 登记", func(t *testing.T) {
		var missing []string
		for _, name := range scripts {
			// 兼容 e2e/quality.mjs 与 quality.mjs 两种写法：只要文件名后缀命中即可。
			if !strings.Contains(readmeText, name) {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			t.Errorf("e2e/README.md 未登记以下聚焦脚本（漏登记）：%s", strings.Join(missing, ", "))
		}
	})

	t.Run("README 引用都有对应脚本", func(t *testing.T) {
		seen := map[string]bool{}
		var dangling []string
		for _, m := range e2eScriptRefRe.FindAllStringSubmatch(readmeText, -1) {
			name := m[1] + ".mjs"
			if seen[name] {
				continue
			}
			seen[name] = true
			if _, err := os.Stat(filepath.Join(e2eDir, name)); err != nil {
				dangling = append(dangling, "e2e/"+name)
			}
		}
		if len(seen) == 0 {
			t.Fatal("e2e/README.md 未发现任何 e2e/<name>.mjs 引用（README 结构异常）")
		}
		if len(dangling) > 0 {
			sort.Strings(dangling)
			t.Errorf("e2e/README.md 引用了不存在的脚本（疑似已删）：%s", strings.Join(dangling, ", "))
		}
	})

	t.Logf("e2e/ 聚焦脚本 %d 个，README 登记引用 %d 处，双向一致", len(scripts), len(e2eScriptRefRe.FindAllString(readmeText, -1)))
}
