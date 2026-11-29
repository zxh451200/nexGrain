package grainqa

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// 输入 / 输出限额：问题按字符数限长（与既有 AI 过滤一致），模型输出清洗后、落库前再截断。
const (
	maxQuestionRunes = 200  // 问题长度上限（字符）
	maxTitleRunes    = 60   // 落库 title 的截断长度
	maxAnswerRunes   = 4000 // 回答 / 建议清洗后的长度上限
	askMaxTokens     = 1024 // 问答的补全 token 上限
	adviceMaxTokens  = 2048 // 处置建议的补全 token 上限
)

// Answer 是问答 / 处置建议的返回体；id 与 createdAt 来自落库记录。
type Answer struct {
	ID        idgen.ID  `json:"id"`
	Answer    string    `json:"answer"`
	Sources   []string  `json:"sources"`
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"createdAt"`
}

// generateInput 描述一次 AI 生成：落库元信息 + 提示词构造与 token 上限。
type generateInput struct {
	title     string
	question  string
	system    string
	buildUser func(facts string) string
	maxTokens int
}

// normalizePeriod 归一化报告周期：缺省或空串默认 week，只接受 week / month。
func normalizePeriod(p string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "", "week":
		return "week", nil
	case "month":
		return "month", nil
	default:
		return "", response.BadRequest("error.bad_request").WithMsg("period 仅支持 week 或 month")
	}
}

// periodLabel 是周期的中文名，用于提示词素材与落库标题。
func periodLabel(period string) string {
	if period == "month" {
		return "月报"
	}
	return "周报"
}

// truncate 按字符数截断（不会切断多字节字符），并去掉首尾空白。
func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	i := 0
	for pos := range s {
		if i == max {
			return strings.TrimSpace(s[:pos])
		}
		i++
	}
	return s
}

// Ask 处理 POST /grainqa/ask：校验问题 → 读 AI 配置 → 汇总只读事实 → 调模型 → 清洗 → 落库 → 返回。
func (s *Service) Ask(ctx context.Context, question string) (*Answer, error) {
	q := strings.TrimSpace(question)
	if q == "" || utf8.RuneCountInString(q) > maxQuestionRunes {
		return nil, response.BadRequest("error.bad_request").WithMsg("question 必填且不超过 200 字")
	}
	return s.generate(ctx, generateInput{
		title:     truncate(q, maxTitleRunes),
		question:  q,
		system:    askSystem,
		buildUser: func(facts string) string { return askUser(q, facts) },
		maxTokens: askMaxTokens,
	})
}

// ReportAdvice 处理 POST /grainqa/report-advice：按周期生成处置建议。
func (s *Service) ReportAdvice(ctx context.Context, period string) (*Answer, error) {
	p, err := normalizePeriod(period)
	if err != nil {
		return nil, err
	}
	label := periodLabel(p)
	return s.generate(ctx, generateInput{
		title:     "处置建议·" + label,
		question:  "生成" + label + "粮情处置建议",
		system:    adviceSystem,
		buildUser: func(facts string) string { return adviceUser(p, facts) },
		maxTokens: adviceMaxTokens,
	})
}

// generate 是问答与建议共用的编排：先确认 AI 可用（未启用直接失败，不查库），再汇总事实、
// 调用模型、清洗输出、落库，最后返回带 id 与 createdAt 的结果。
func (s *Service) generate(ctx context.Context, in generateInput) (*Answer, error) {
	if s.ai == nil {
		return nil, coreai.ErrDisabled // 未装配（正常不会发生）：按未启用处理
	}
	cfg, err := s.ai.config(ctx)
	if err != nil {
		return nil, err
	}
	f, err := s.collect(ctx)
	if err != nil {
		return nil, err
	}
	summary, sources := buildFacts(f)
	res, err := s.ai.chat(ctx, cfg, in.system, in.buildUser(summary), in.maxTokens)
	if err != nil {
		return nil, err
	}
	text := cleanOutput(res.Content, maxAnswerRunes)
	if text == "" {
		return nil, coreai.ErrBadOutput
	}
	row := &Grainqa{Title: in.title, Question: in.question, Answer: text, Source: "ai", Status: "1"}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	return &Answer{ID: row.ID, Answer: text, Sources: sources, Model: cfg.Model, CreatedAt: row.CreatedAt}, nil
}
