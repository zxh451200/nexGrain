package selfcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nextgrain--git/internal/x/point"
)

// TestPointLibraryMockMatchesBackend 门禁：设备页「标准点表库」的前端 mock 桩必须与后端
// internal/x/point.Library() 的分组 key 逐一一致（防止后端增删分组而前端演示漏改；
// 与 calib / loss-surplus 的前后端口径一致门禁同构）。
func TestPointLibraryMockMatchesBackend(t *testing.T) {
	root := repoRoot(t)
	mock := filepath.Join(root, "web", "src", "pages", "device", "device.mock.ts")
	b, err := os.ReadFile(mock)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", mock, err)
	}
	s := string(b)
	if !strings.Contains(s, "/devices/points/library") {
		t.Errorf("前端 device.mock.ts 缺少桩路由 %q（需与后端 internal/modules/device 同步）", "/devices/points/library")
	}
	lib := point.Library()
	if len(lib) < 4 {
		t.Fatalf("后端标准点表库分组数 %d，预期 >= 4", len(lib))
	}
	for _, tpl := range lib {
		if !strings.Contains(s, "key: '"+tpl.Key+"'") {
			t.Errorf("前端 device.mock.ts 缺少标准点表库分组 key %q（后端名称 %q）", tpl.Key, tpl.Name)
		}
		if len(tpl.Points) == 0 {
			t.Errorf("后端标准点表库分组 %q 无样例点", tpl.Key)
		}
	}
}
