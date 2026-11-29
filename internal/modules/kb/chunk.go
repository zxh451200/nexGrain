package kb

import "strings"

// 切片默认参数（按字符 / rune 计）：每片 400 字，相邻片重叠 50 字。
const (
	DefaultChunkSize    = 400
	DefaultChunkOverlap = 50
)

// Chunk 把文本切成带重叠的片段（rune 安全，中文不会被切半）。
// 切分顺序：段落 / 句子边界优先，找不到边界时按 size 硬切；相邻片段重叠 overlap 个字。
// size <= 0 用 DefaultChunkSize，overlap < 0 用 DefaultChunkOverlap；overlap >= size 时收敛为 size/5。
func Chunk(text string, size, overlap int) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimSpace(normalized)
	if normalized == "" {
		return nil
	}
	if size <= 0 {
		size = DefaultChunkSize
	}
	if overlap < 0 {
		overlap = DefaultChunkOverlap
	}
	if overlap >= size {
		overlap = size / 5
	}
	step := size - overlap
	if step <= 0 {
		step = size
	}

	runes := []rune(normalized)
	n := len(runes)
	var out []string
	for pos := 0; pos < n; {
		end := pos + size
		if end >= n {
			if s := strings.TrimSpace(string(runes[pos:])); s != "" {
				out = append(out, s)
			}
			break
		}
		cut := boundary(runes, pos, end, pos+size/2)
		if s := strings.TrimSpace(string(runes[pos:cut])); s != "" {
			out = append(out, s)
		}
		next := cut - overlap
		if next <= pos {
			next = pos + step
		}
		if next <= pos {
			next = pos + 1
		}
		pos = next
	}
	return out
}

// boundary 在 [floor, end) 内从后往前找最近的句子 / 段落边界，返回边界之后的下标；找不到返回 end。
func boundary(runes []rune, pos, end, floor int) int {
	if floor < pos {
		floor = pos
	}
	for i := end - 1; i >= floor; i-- {
		if isBoundary(runes[i]) {
			return i + 1
		}
	}
	return end
}

// isBoundary 是句末 / 段末标点（不含小数点，避免在数字中间断开）。
func isBoundary(r rune) bool {
	switch r {
	case '。', '！', '？', '；', '!', '?', ';', '\n', '…':
		return true
	}
	return false
}
