package kb

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/aigate"
)

// 问答限额：问题按字符数限长；模型输出清洗后再截断；topK 收敛到合理区间。
const (
	maxQuestionRunes = 200
	maxAnswerRunes   = 4000
	askMaxTokens     = 1024
	defaultTopK      = 5
	maxTopK          = 20
)

// askSystem 是固定系统提示：只用命中片段作答、不得编造、引用要标注。
// 用户问题与命中片段只放在 JSON 编码的 user 内容里（与 core/ai 的安全约定一致）。
const askSystem = "你是粮食仓储领域的知识库助手。只依据用户提供的命中文档片段作答，不得编造片段之外的内容；" +
	"若片段不足以回答，直接说明「资料中没有相关内容」。回答用简体中文，先给结论再列依据，并在句末用【序号】标注引用的片段。"

// Ask 处理 POST /kb/ask：检索 topK 命中 → 命中片段拼进 JSON user → 调模型 → 清洗截断 → {answer, enabled, hits}。
// AI 未启用（含未装配）时仍返回命中片段，enabled=false、answer 为空，不阻塞检索。
func (s *Service) Ask(ctx context.Context, question string, topK int) (Answer, error) {
	q := strings.TrimSpace(question)
	if q == "" || utf8.RuneCountInString(q) > maxQuestionRunes {
		return Answer{}, response.BadRequest("error.bad_request").WithMsg("question 必填且不超过 200 字")
	}
	if topK <= 0 {
		topK = defaultTopK
	}
	if topK > maxTopK {
		topK = maxTopK
	}
	docs, err := s.indexDocs(ctx)
	if err != nil {
		return Answer{}, err
	}
	hits := Rank(q, docs, topK)
	if s.ai == nil {
		return Answer{Hits: hits, Enabled: false}, nil
	}
	res, err := s.ai.Chat(ctx, askSystem, askUser(q, hits), askMaxTokens)
	if err != nil {
		if errors.Is(err, coreai.ErrDisabled) {
			return Answer{Hits: hits, Enabled: false}, nil
		}
		return Answer{}, err
	}
	text := aigate.CleanOutput(res.Content, maxAnswerRunes)
	if text == "" {
		return Answer{}, coreai.ErrBadOutput
	}
	return Answer{Answer: text, Enabled: true, Hits: hits}, nil
}

// askUser 把问题与命中片段编码成 JSON（片段属检索到的文档内容，是不可信数据，只作素材）。
func askUser(question string, hits []Hit) string {
	type cite struct {
		No       int    `json:"no"`
		Title    string `json:"title"`
		Category string `json:"category"`
		Content  string `json:"content"`
	}
	refs := make([]cite, 0, len(hits))
	for i := range hits {
		refs = append(refs, cite{No: i + 1, Title: hits[i].Title, Category: hits[i].Category, Content: hits[i].Snippet})
	}
	payload := struct {
		Question string `json:"question"`
		Refs     []cite `json:"refs"`
	}{Question: question, Refs: refs}
	b, err := json.Marshal(payload)
	if err != nil {
		return question
	}
	return string(b)
}
