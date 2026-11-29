package selfcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLossSurplusRateBandsMatchMock 门禁：后端参考定额分段标签必须在前端 mock 里同步出现，
// 避免「后端改了口径、前端演示不一致」。口径来源：国粮仓规〔2025〕296 号（docs-biz/10 §6）。
func TestLossSurplusRateBandsMatchMock(t *testing.T) {
	root := repoRoot(t)
	mock := filepath.Join(root, "web", "src", "pages", "stock", "stock.mock.ts")
	b, err := os.ReadFile(mock)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", mock, err)
	}
	s := string(b)
	labels := []string{
		"储存 6 个月以内",
		"储存 6 至 12 个月",
		"储存 12 至 24 个月",
		"储存 24 个月以上",
	}
	for _, l := range labels {
		if !strings.Contains(s, l) {
			t.Errorf("前端 stock.mock.ts 缺少参考定额分段 %q（需与后端 rateBands 同步）", l)
		}
	}
	if !strings.Contains(s, "/stocks/loss-surplus") {
		t.Errorf("前端 stock.mock.ts 缺少损溢核算桩路由")
	}
}
