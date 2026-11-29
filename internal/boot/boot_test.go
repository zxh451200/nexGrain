package boot

import "testing"

// TestOptionsDefault 默认无定制：返回 nil（不改框架行为）。
func TestOptionsDefault(t *testing.T) {
	if got := Options(); got != nil {
		t.Fatalf("默认应返回 nil，实际 %v", got)
	}
}

// TestOptionsStable 纯函数：多次调用结果一致且长度为 0（可直接追加到 core.New）。
func TestOptionsStable(t *testing.T) {
	for i := 0; i < 3; i++ {
		if n := len(Options()); n != 0 {
			t.Fatalf("第 %d 次调用长度=%d，期望 0", i+1, n)
		}
	}
}
