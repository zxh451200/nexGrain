package selfcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCalibTemplatesMockMatchesBackend 门禁：计量标定参考模板页的 mock 桩必须覆盖后端只读接口
// （GET /calibs/templates）且逐条列出内置参考项目（前后端口径一致，依据 GB/T 26882、JJG 539 等）。
func TestCalibTemplatesMockMatchesBackend(t *testing.T) {
	root := repoRoot(t)
	mock := filepath.Join(root, "web", "src", "pages", "calib", "calib.mock.ts")
	b, err := os.ReadFile(mock)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", mock, err)
	}
	s := string(b)
	if !strings.Contains(s, "/calibs/templates") {
		t.Errorf("前端 calib.mock.ts 缺少桩路由 %q（需与后端 internal/modules/calib 同步）", "/calibs/templates")
	}
	for _, want := range []string{"温度仪表", "水分仪表", "衡器", "容重仪表", "安全检测", "防雷接地", "计量溯源", "JJG 539", "GB/T 21431"} {
		if !strings.Contains(s, want) {
			t.Errorf("前端 calib.mock.ts 缺少参考项目关键字 %q", want)
		}
	}
}
