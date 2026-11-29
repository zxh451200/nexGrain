package grainqa

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.uber.org/zap"
	"gorm.io/gorm"

	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/config"
	"nextgrain--git/core/response"
	tn "nextgrain--git/core/tenant"
)

// aiGateway 是 grainqa 自用的最小 AI 网关：从 sys_setting(section=ai) 读配置（回落 config.yaml 的 ai.*），
// 再用 coreai.Client 调一次 Chat Completions。逻辑与 modules/ai 一致；modules/ai 是框架区不能改，故在此复制。
type aiGateway struct {
	load   func(ctx context.Context) (coreai.Config, error)
	client coreai.Client
	log    *zap.Logger
}

// newAIGateway 装配网关；db / cfg / log 允许为零值（测试或 Deps 不完整时不 panic）。
func newAIGateway(db *gorm.DB, cfg *config.Config, log *zap.Logger) *aiGateway {
	if log == nil {
		log = zap.NewNop()
	}
	var fallback coreai.Config
	if cfg != nil {
		fallback = coreai.Config{BaseURL: cfg.AI.BaseURL, APIKey: cfg.AI.APIKey, Model: cfg.AI.Model}
	}
	return &aiGateway{load: aiLoader(db, fallback), log: log}
}

// aiLoader 读取 AI 配置：设置页保存在 sys_setting(section=ai)；没有保存过时回落到 fallback。
// sys_setting 是平台级表，用 tenant.Skip 跳过租户隔离（与 modules/ai 一致）。
func aiLoader(db *gorm.DB, fallback coreai.Config) func(ctx context.Context) (coreai.Config, error) {
	return func(ctx context.Context) (coreai.Config, error) {
		if db == nil {
			return coreai.FromSettings(nil, fallback), nil
		}
		var rows []string
		err := db.WithContext(tn.Skip(ctx)).Table("sys_setting").Where("section = ?", "ai").Limit(1).Pluck("content", &rows).Error
		if err != nil {
			return coreai.Config{}, err
		}
		if len(rows) == 0 {
			return coreai.FromSettings(nil, fallback), nil
		}
		var m map[string]any
		if json.Unmarshal([]byte(rows[0]), &m) != nil {
			return coreai.FromSettings(nil, fallback), nil // 内容损坏：按未保存处理
		}
		return coreai.FromSettings(m, fallback), nil
	}
}

// status 与 /ai/status 一致：读配置失败或未启用都返回 enabled=false（细节只进日志）。
func (g *aiGateway) status(ctx context.Context) coreai.StatusInfo {
	cfg, err := g.load(ctx)
	if err != nil {
		g.log.Warn("grainqa status: load ai settings failed", zap.Error(err))
		return coreai.StatusInfo{}
	}
	if !cfg.Ready() {
		return coreai.StatusInfo{}
	}
	return coreai.StatusInfo{Enabled: true, Model: cfg.Normalize().Model}
}

// config 读一次配置并校验可用；未启用 / 配置不完整返回 coreai.ErrDisabled。
func (g *aiGateway) config(ctx context.Context) (coreai.Config, error) {
	cfg, err := g.load(ctx)
	if err != nil {
		return coreai.Config{}, err
	}
	if !cfg.Ready() {
		return coreai.Config{}, coreai.ErrDisabled
	}
	return cfg.Normalize(), nil
}

// chat 调模型；超时、限流等分类错误原样返回，由 aiErr 映射。
func (g *aiGateway) chat(ctx context.Context, cfg coreai.Config, system, user string, maxTokens int) (*coreai.Result, error) {
	return g.client.Chat(ctx, cfg, system, user, maxTokens)
}

// aiErr 把网关错误映射成统一响应（key 与 modules/ai 一致；上游响应体与错误细节不外泄）。
// 非 AI 分类错误返回 nil，由调用方走通用 500。
func aiErr(err error) *response.Error {
	switch {
	case errors.Is(err, coreai.ErrDisabled):
		e := response.New(http.StatusServiceUnavailable, "error.ai_disabled").WithMsg("AI 未启用，请先在系统设置中配置大模型")
		e.Reason = "AI_DISABLED"
		return e
	case errors.Is(err, coreai.ErrRateLimited):
		return response.New(http.StatusTooManyRequests, "error.ai_rate_limited").WithMsg("AI 请求过于频繁，请稍后再试")
	case errors.Is(err, coreai.ErrInputTooLong):
		return response.BadRequest("error.bad_request").WithMsg("输入过长")
	case errors.Is(err, coreai.ErrBadInput):
		return response.BadRequest("error.bad_request")
	case errors.Is(err, coreai.ErrTimeout):
		return response.New(http.StatusGatewayTimeout, "error.ai_timeout").WithMsg("AI 服务响应超时，请重试")
	case errors.Is(err, coreai.ErrBadOutput):
		return response.New(http.StatusBadGateway, "error.ai_bad_output").WithMsg("AI 返回结果不可用，请重试")
	case errors.Is(err, coreai.ErrUpstream):
		return response.New(http.StatusBadGateway, "error.ai_unavailable").WithMsg("AI 服务暂时不可用")
	default:
		return nil
	}
}

// cleanOutput 把模型输出当不可信数据清洗：去控制字符与尖括号（防注入），归并空行并截断长度。
func cleanOutput(s string, max int) string {
	var b strings.Builder
	b.Grow(len(s))
	prevNL := false
	for _, r := range s {
		switch {
		case r == '\r':
			continue
		case r == '\n':
			if prevNL {
				continue
			}
			prevNL = true
			b.WriteRune('\n')
			continue
		case r < 0x20 || r == 0x7f || r == '<' || r == '>':
			continue
		}
		prevNL = false
		b.WriteRune(r)
	}
	return truncate(b.String(), max)
}

// aiStatus 返回 AI 开关与模型（未装配或未启用都返回 enabled=false）。
func (s *Service) aiStatus(ctx context.Context) coreai.StatusInfo {
	if s.ai == nil {
		return coreai.StatusInfo{}
	}
	return s.ai.status(ctx)
}
