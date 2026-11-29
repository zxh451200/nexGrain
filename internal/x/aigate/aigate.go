// Package aigate 是业务模块共用的最小 AI 网关：读 sys_setting(section=ai) 回落 config.yaml 的 ai.*，
// 再用 core/ai 的 Client 调一次 Chat Completions，并把分类错误映射成统一响应。
//
// 这套逻辑原先在 modules/grainqa 里内联；core/ai 只提供底层客户端，每个业务模块都需要「读设置 + 分类错误」
// 的一层封装，故抽到 internal/x/aigate 供 grainqa / kb 等共享，避免复制粘贴。
package aigate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"go.uber.org/zap"
	"gorm.io/gorm"

	coreai "nextgrain--git/core/ai"
	"nextgrain--git/core/config"
	"nextgrain--git/core/response"
	tn "nextgrain--git/core/tenant"
)

// Gateway 是最小 AI 网关。零值不可用，请用 New 装配；New 的 db / cfg / log 允许为零值。
type Gateway struct {
	load   func(ctx context.Context) (coreai.Config, error)
	client coreai.Client
	log    *zap.Logger
}

// New 装配网关；db / cfg / log 允许为零值（测试或 Deps 不完整时不 panic）。
func New(db *gorm.DB, cfg *config.Config, log *zap.Logger) *Gateway {
	if log == nil {
		log = zap.NewNop()
	}
	var fallback coreai.Config
	if cfg != nil {
		fallback = coreai.Config{BaseURL: cfg.AI.BaseURL, APIKey: cfg.AI.APIKey, Model: cfg.AI.Model}
	}
	return &Gateway{load: loadSettings(db, fallback), log: log}
}

// loadSettings 读取 AI 配置：设置页保存在 sys_setting(section=ai)；没有保存过时回落到 fallback。
// sys_setting 是平台级表，用 tenant.Skip 跳过租户隔离（与 modules/ai 一致）。
func loadSettings(db *gorm.DB, fallback coreai.Config) func(ctx context.Context) (coreai.Config, error) {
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

// Status 返回 AI 开关与模型；读配置失败或未启用都返回 enabled=false（细节只进日志）。
func (g *Gateway) Status(ctx context.Context) coreai.StatusInfo {
	cfg, err := g.load(ctx)
	if err != nil {
		g.log.Warn("aigate: load ai settings failed", zap.Error(err))
		return coreai.StatusInfo{}
	}
	if !cfg.Ready() {
		return coreai.StatusInfo{}
	}
	return coreai.StatusInfo{Enabled: true, Model: cfg.Normalize().Model}
}

// config 读一次配置并校验可用；未启用 / 配置不完整返回 coreai.ErrDisabled。
func (g *Gateway) config(ctx context.Context) (coreai.Config, error) {
	cfg, err := g.load(ctx)
	if err != nil {
		return coreai.Config{}, err
	}
	if !cfg.Ready() {
		return coreai.Config{}, coreai.ErrDisabled
	}
	return cfg.Normalize(), nil
}

// Chat 读配置并调一次 Chat Completions（未启用返回 coreai.ErrDisabled）。
// 超时、限流等分类错误原样返回，由 Err 映射。
func (g *Gateway) Chat(ctx context.Context, system, user string, maxTokens int) (*coreai.Result, error) {
	cfg, err := g.config(ctx)
	if err != nil {
		return nil, err
	}
	return g.client.Chat(ctx, cfg, system, user, maxTokens)
}

// Err 把网关错误映射成统一响应（key 与 modules/ai 一致；上游响应体与错误细节不外泄）。
// 非 AI 分类错误返回 nil，由调用方走通用 500。
func Err(err error) *response.Error {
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

// Err 是 Err 的方法形式，便于持有 Gateway 的调用方直接使用。
func (g *Gateway) Err(err error) *response.Error { return Err(err) }

// CleanOutput 把模型输出当不可信数据清洗：去控制字符与尖括号（防注入），归并空行并按字符数截断。
func CleanOutput(s string, max int) string {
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
