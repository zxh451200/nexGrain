package kb

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"nextgrain--git/pkg/idgen"
)

// snippetRunes 是命中片段的展示长度（字符）。
const snippetRunes = 120

// stopwords 是中文高频虚词：作为查询词没有区分度，检索时忽略（文档侧仍照常分词）。
var stopwords = map[string]bool{
	"的": true, "了": true, "和": true, "与": true, "或": true, "及": true, "是": true,
	"在": true, "有": true, "为": true, "对": true, "等": true, "这": true, "那": true,
	"也": true, "就": true, "都": true, "并": true, "而": true, "之": true, "其": true,
	"以": true, "于": true, "由": true, "向": true,
}

// ChunkDoc 是参与检索的片段：文档元信息（标题 / 分类）+ 片段正文。
type ChunkDoc struct {
	ID       idgen.ID
	DocID    idgen.ID
	Title    string
	Category string
	Content  string
}

// Hit 是一条检索命中。
type Hit struct {
	DocID    idgen.ID `json:"docId"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Score    float64  `json:"score"`
	Snippet  string   `json:"snippet"`
}

// Rank 用 BM25-lite 对片段打分排序，返回前 topK 条命中（topK <= 0 返回全部）。
// 对中文友好：汉字按单字 + 相邻 bigram 入词，英文 / 数字按词；无命中返回 nil。确定性输出。
func Rank(query string, chunks []ChunkDoc, topK int) []Hit {
	if len(chunks) == 0 {
		return nil
	}
	terms := uniqueTokens(tokenize(query))
	if len(terms) == 0 {
		return nil
	}

	type stat struct {
		tf         map[string]int
		titleTerms map[string]bool
		dl         int
	}
	stats := make([]stat, len(chunks))
	df := make(map[string]int, len(terms))
	total := 0
	for i := range chunks {
		toks := tokenize(chunks[i].Content)
		tf := make(map[string]int, len(toks))
		for _, tk := range toks {
			tf[tk]++
		}
		tt := make(map[string]bool)
		for _, tk := range tokenize(chunks[i].Title) {
			tt[tk] = true
		}
		stats[i] = stat{tf: tf, titleTerms: tt, dl: len(toks)}
		total += len(toks)
		for _, term := range terms {
			if tf[term] > 0 {
				df[term]++
			}
		}
	}
	avgdl := float64(total) / float64(len(chunks))
	if avgdl <= 0 {
		avgdl = 1
	}
	const k1, b = 1.5, 0.75

	hits := make([]Hit, 0, len(chunks))
	for i := range chunks {
		var score float64
		for _, term := range terms {
			tf := stats[i].tf[term]
			if tf == 0 {
				continue
			}
			idf := math.Log(1 + (float64(len(chunks)-df[term])+0.5)/(float64(df[term])+0.5))
			denom := float64(tf) + k1*(1-b+b*float64(stats[i].dl)/avgdl)
			score += idf * float64(tf) * (k1 + 1) / denom
			if stats[i].titleTerms[term] {
				score += idf * 0.5 // 标题命中给固定加权
			}
		}
		if score <= 0 {
			continue
		}
		hits = append(hits, Hit{
			DocID:    chunks[i].DocID,
			Title:    chunks[i].Title,
			Category: chunks[i].Category,
			Score:    score,
			Snippet:  snippet(chunks[i].Content, terms),
		})
	}
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(a, c int) bool {
		if hits[a].Score != hits[c].Score {
			return hits[a].Score > hits[c].Score
		}
		return hits[a].DocID < hits[c].DocID
	})
	if topK > 0 && len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}

// tokenize 分词：汉字按单字 + 相邻 bigram；英文字母 / 数字按词（小写）；其余作分隔符。
func tokenize(s string) []string {
	var out []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, strings.ToLower(string(word)))
			word = word[:0]
		}
	}
	var prevHan rune
	hasPrev := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			flush()
			out = append(out, string(r))
			if hasPrev {
				out = append(out, string(prevHan)+string(r))
			}
			prevHan, hasPrev = r, true
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word = append(word, r)
			hasPrev = false
		default:
			flush()
			hasPrev = false
		}
	}
	flush()
	return out
}

// uniqueTokens 去重、去停用词并保持出现顺序，空串忽略。
func uniqueTokens(tokens []string) []string {
	seen := make(map[string]bool, len(tokens))
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if t == "" || seen[t] || stopwords[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// snippet 取正文中含查询词的一段（命中词居中，带省略号）；无命中则取开头。
func snippet(content string, terms []string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	rs := []rune(content)
	lower := strings.ToLower(content)
	idx := -1
	for _, term := range terms {
		if term == "" {
			continue
		}
		if p := strings.Index(lower, strings.ToLower(term)); p >= 0 && (idx < 0 || p < idx) {
			idx = p
		}
	}
	if idx < 0 {
		return ellipsis(rs, 0, len(rs))
	}
	start := utf8.RuneCountInString(content[:idx]) - snippetRunes/2
	if start < 0 {
		start = 0
	}
	end := start + snippetRunes
	if end > len(rs) {
		end = len(rs)
		if start = end - snippetRunes; start < 0 {
			start = 0
		}
	}
	return ellipsis(rs, start, end)
}

// ellipsis 取 rs[start:end] 并在截断处补省略号。
func ellipsis(rs []rune, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(rs) {
		end = len(rs)
	}
	if start > end {
		start = end
	}
	s := string(rs[start:end])
	if start > 0 {
		s = "…" + s
	}
	if end < len(rs) {
		s += "…"
	}
	return s
}
