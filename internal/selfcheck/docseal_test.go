package selfcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDocSealMockMatchesBackend 门禁：单证存证页的 mock 桩必须覆盖后端 docseal 的只读接口路径。
func TestDocSealMockMatchesBackend(t *testing.T) {
	root := repoRoot(t)
	mock := filepath.Join(root, "web", "src", "pages", "docseal", "docseal.mock.ts")
	b, err := os.ReadFile(mock)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", mock, err)
	}
	s := string(b)
	for _, want := range []string{"/docseals", "/docseals/spec", "/docseals/chain", "/docseals/verify"} {
		if !strings.Contains(s, want) {
			t.Errorf("前端 docseal.mock.ts 缺少桩路由 %q（需与后端 internal/modules/docseal 同步）", want)
		}
	}
}
