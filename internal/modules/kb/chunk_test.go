package kb

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestChunkEmpty 空串 / 纯空白 / 纯换行都返回空切片。
func TestChunkEmpty(t *testing.T) {
	for _, in := range []string{"", "   ", "\n\n", "\r\n", " \t\n "} {
		if got := Chunk(in, 0, 0); len(got) != 0 {
			t.Fatalf("Chunk(%q)=%v, 期望空", in, got)
		}
	}
}

// TestChunkShort 不超长时整段作为一片返回。
func TestChunkShort(t *testing.T) {
	got := Chunk("这是一段很短的正文。", 0, 0)
	if len(got) != 1 || got[0] != "这是一段很短的正文。" {
		t.Fatalf("got=%v", got)
	}
}

// TestChunkLongNoBoundary 无标点的长文本按 size 硬切：1000 字 / size400 / overlap50 → 3 片。
func TestChunkLongNoBoundary(t *testing.T) {
	text := strings.Repeat("甲乙丙丁戊己庚辛壬癸", 100)
	if got := Chunk(text, 400, 50); len(got) != 3 {
		t.Fatalf("chunks=%d, 期望 3", len(got))
	}
}

// TestChunkOverlap 相邻片按 overlap 个字重叠。
func TestChunkOverlap(t *testing.T) {
	text := strings.Repeat("甲乙丙丁戊己庚辛壬癸", 100)
	got := Chunk(text, 400, 50)
	if len(got) < 2 {
		t.Fatalf("chunks=%d, 期望 >=2", len(got))
	}
	a, b := []rune(got[0]), []rune(got[1])
	if len(a) < 50 || len(b) < 50 {
		t.Fatalf("长度异常: %d / %d", len(a), len(b))
	}
	if string(a[len(a)-50:]) != string(b[:50]) {
		t.Fatalf("重叠不正确:\n尾 %q\n首 %q", string(a[len(a)-50:]), string(b[:50]))
	}
}

// TestChunkBoundaryPreferred size 后半段出现句子边界时优先在边界处断开。
func TestChunkBoundaryPreferred(t *testing.T) {
	text := strings.Repeat("甲", 300) + "。" + strings.Repeat("乙", 300)
	got := Chunk(text, 400, 0)
	if len(got) < 2 {
		t.Fatalf("chunks=%v", got)
	}
	if !strings.HasSuffix(got[0], "。") {
		t.Fatalf("未在句号处断开: %q", got[0])
	}
}

// TestChunkRuneSafe 中文按 rune 切分：每片合法 UTF-8、不超长、重叠正确。
func TestChunkRuneSafe(t *testing.T) {
	text := strings.Repeat("测", 900)
	got := Chunk(text, 100, 10)
	if len(got) < 2 {
		t.Fatalf("chunks=%d", len(got))
	}
	for i, c := range got {
		if !utf8.ValidString(c) {
			t.Fatalf("第 %d 片非法 UTF-8", i)
		}
		if strings.ContainsRune(c, utf8.RuneError) {
			t.Fatalf("第 %d 片含替换字符（可能切断了多字节字符）", i)
		}
		if n := utf8.RuneCountInString(c); n > 100 {
			t.Fatalf("第 %d 片超长: %d", i, n)
		}
	}
	a, b := []rune(got[0]), []rune(got[1])
	if string(a[len(a)-10:]) != string(b[:10]) {
		t.Fatalf("重叠不正确")
	}
}
