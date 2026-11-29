package selfcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDataQualityCodesMatchMock 门禁：后端质检项编码必须在前端 mock 出现（前后端口径一致）。
func TestDataQualityCodesMatchMock(t *testing.T) {
	root := repoRoot(t)
	mock := filepath.Join(root, "web", "src", "pages", "graincond", "graincond.mock.ts")
	b, err := os.ReadFile(mock)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", mock, err)
	}
	s := string(b)
	codes := []string{"missing", "out_of_range", "frozen", "abrupt", "clock_skew", "time_order"}
	for _, code := range codes {
		if !strings.Contains(s, code) {
			t.Errorf("前端 graincond.mock.ts 缺少质检项编码 %q（需与后端 dataqa 同步）", code)
		}
	}
	if !strings.Contains(s, "/grainconds/quality") {
		t.Errorf("前端 graincond.mock.ts 缺少数据质量桩路由")
	}
}
