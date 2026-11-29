package videolink

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/sip"
	logmod "nextgrain--git/modules/log"
	"nextgrain--git/pkg/idgen"
)

// probeTimeout 是单次探测（注册 + 心跳 + 目录）的总超时。
const probeTimeout = 20 * time.Second

// WithStrictProbe 开关「严格探测」。默认关闭：平台不可达时把记录置 failed 并写 lastProbeMessage，
// 仍返回 200（含该记录）；开启后额外返回 502（error.videolink.probe_failed），便于调用方/前端直接感知。
// 语义与 control.WithStrictDispatch / regreport 严格模式一致（见 docs-biz/03 §8）。
func (s *Service) WithStrictProbe(on bool) *Service {
	s.strictProbe = on
	return s
}

// Probe 执行一次 GB/T 28181 信令探测（REGISTER + Keepalive + Catalog），把结果回写该记录：
// 通道总数 / 在线数 / 在线率 / lastProbeAt / lastProbeMessage / status。仅信令，不做媒体转发。
func (s *Service) Probe(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	total, online, perr := probePlatform(ctx, m)
	now := time.Now()
	m.LastProbeAt = &now
	m.ChannelTotal = total
	m.ChannelOnline = online
	m.OnlineRate = onlineRate(online, total)
	if perr != nil {
		m.Status = "failed"
		m.LastProbeMessage = clipMessage(perr.Error())
	} else {
		if m.OnlineRate < 95 {
			m.Status = "abnormal"
		} else {
			m.Status = "normal"
		}
		m.LastProbeMessage = clipMessage(fmt.Sprintf("探测成功：通道 %d 路 / 在线 %d 路", total, online))
	}
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toView(m)
	if perr != nil && s.strictProbe {
		return &v, response.New(http.StatusBadGateway, "error.videolink.probe_failed").WithMsg(m.LastProbeMessage).Wrap(perr)
	}
	return &v, nil
}

// probePlatform 用记录的接入配置发起一次信令探测，返回通道总数与在线数。
func probePlatform(ctx context.Context, m *Videolink) (total, online int, err error) {
	pwd, derr := decryptPassword(m.DevicePassword)
	if derr != nil {
		return 0, 0, derr
	}
	cfg := sipConfig(m, pwd)
	if cfg.PlatformIP == "" || cfg.PlatformPort == 0 {
		return 0, 0, errors.New("未配置平台 IP / 端口")
	}
	if cfg.DeviceID == "" {
		return 0, 0, errors.New("未配置设备编码")
	}
	client := sip.New(cfg)
	defer func() { _ = client.Close() }()
	cctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if err := client.Register(cctx); err != nil {
		return 0, 0, fmt.Errorf("注册失败：%w", err)
	}
	if err := client.Keepalive(cctx); err != nil {
		return 0, 0, fmt.Errorf("心跳失败：%w", err)
	}
	res, err := client.Catalog(cctx)
	if err != nil {
		return 0, 0, fmt.Errorf("目录查询失败：%w", err)
	}
	return res.Total(), res.Online(), nil
}

// sipConfig 把记录里的接入配置映射为信令客户端配置；password 是已解密的设备密码。
func sipConfig(m *Videolink, password string) sip.Config {
	return sip.Config{
		PlatformID:     m.PlatformID,
		PlatformIP:     m.PlatformIP,
		PlatformPort:   m.PlatformPort,
		DeviceID:       m.DeviceID,
		DeviceUser:     m.DeviceUser,
		DevicePassword: password,
		Expires:        time.Hour,
		Timeout:        5 * time.Second,
	}
}

// onlineRate 计算在线率（百分比，保留一位小数）；总数为 0 时返回 0。
func onlineRate(online, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round(float64(online)/float64(total)*1000) / 10
}

// clipMessage 把探测信息截断到 255 字节内（与列宽一致），并保证不截断多字节字符。
func clipMessage(s string) string {
	const max = 255
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// Probe POST /videolinks/:id/probe，无请求体：执行信令探测并回写结果。
func (h *Handler) Probe(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Probe(c.Request.Context(), id)
	respond(c, v, err)
}

// probeAudit 返回写操作审计中间件（模块 videolink / 动作 probe）。
// 与 internal/x/audit 同理：Default() 必须请求时再取——业务模块的 Register 早于内置 log 模块。
func probeAudit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if store := logmod.Default(); store != nil {
			store.Middleware("videolink", "probe")(c)
			return
		}
		c.Next()
	}
}
