package videolink

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/sip"
	logmod "nextgrain--git/modules/log"
	"nextgrain--git/pkg/idgen"
)

// recordInfoLayout 是 GB/T 28181 回放查询时间格式（与平台约定一致）。
const recordInfoLayout = "2006-01-02T15:04:05"

// RecordInfoRequest 是回放查询的可选请求体；两个字段都留空时用默认时间窗（最近 24 小时）。
type RecordInfoRequest struct {
	StartTime string `json:"startTime" binding:"max=32"`
	EndTime   string `json:"endTime" binding:"max=32"`
}

// RecordInfoItem 是回放记录条目（接口表示，字段名对齐 GB/T 28181 常见字段）。
type RecordInfoItem struct {
	DeviceID   string `json:"deviceId"`
	Name       string `json:"name"`
	FilePath   string `json:"filePath"`
	Address    string `json:"address"`
	StartTime  string `json:"startTime"`
	EndTime    string `json:"endTime"`
	Secrecy    string `json:"secrecy"`
	Type       string `json:"type"`
	RecorderID string `json:"recorderId"`
	FileSize   string `json:"fileSize"`
}

// RecordInfoView 是回放查询的返回体：成功 ok=true 带 sumNum/items；非严格失败 ok=false 带 message。
type RecordInfoView struct {
	OK      bool             `json:"ok"`
	SumNum  int              `json:"sumNum"`
	Items   []RecordInfoItem `json:"items"`
	Message string           `json:"message,omitempty"`
}

// RecordInfo 执行一次历史回放信令查询（REGISTER + RecordInfo）：不落库、不改该记录。
// 失败语义对齐 Probe：非严格默认把失败原因放进 ok=false 的返回体、仍返回 200；
// 严格模式（WithStrictProbe(true)）额外返回 502 error.videolink.record_info_failed。
func (s *Service) RecordInfo(ctx context.Context, id idgen.ID, req RecordInfoRequest) (*RecordInfoView, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	res, perr := recordInfoPlatform(ctx, m, req)
	if perr != nil {
		view := &RecordInfoView{OK: false, Items: []RecordInfoItem{}, Message: clipMessage(perr.Error())}
		if s.strictProbe {
			return view, response.New(http.StatusBadGateway, "error.videolink.record_info_failed").WithMsg(view.Message).Wrap(perr)
		}
		return view, nil
	}
	return &RecordInfoView{
		OK:      true,
		SumNum:  res.SumNum,
		Items:   toRecordInfoItems(res.Items),
		Message: fmt.Sprintf("回放记录 %d 条", res.SumNum),
	}, nil
}

// recordInfoPlatform 用记录的接入配置发起 REGISTER（含 Digest 认证）+ RecordInfo 查询。
func recordInfoPlatform(ctx context.Context, m *Videolink, req RecordInfoRequest) (*sip.RecordInfoResult, error) {
	pwd, derr := decryptPassword(m.DevicePassword)
	if derr != nil {
		return nil, derr
	}
	cfg := sipConfig(m, pwd)
	if cfg.PlatformIP == "" || cfg.PlatformPort == 0 {
		return nil, errors.New("未配置平台 IP / 端口")
	}
	if cfg.DeviceID == "" {
		return nil, errors.New("未配置设备编码")
	}
	client := sip.New(cfg)
	defer func() { _ = client.Close() }()
	cctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if err := client.Register(cctx); err != nil {
		return nil, fmt.Errorf("注册失败：%w", err)
	}
	start, end := recordInfoWindow(req.StartTime, req.EndTime)
	res, err := client.RecordInfo(cctx, start, end, "all")
	if err != nil {
		return nil, fmt.Errorf("回放查询失败：%w", err)
	}
	return res, nil
}

// recordInfoWindow 归一查询时间窗：留空时默认最近 24 小时（结束于当前时刻）。
func recordInfoWindow(start, end string) (string, string) {
	now := time.Now()
	s := strings.TrimSpace(start)
	e := strings.TrimSpace(end)
	if s == "" {
		s = now.Add(-24 * time.Hour).Format(recordInfoLayout)
	}
	if e == "" {
		e = now.Format(recordInfoLayout)
	}
	return s, e
}

// toRecordInfoItems 把信令层的回放条目映射为接口表示。
func toRecordInfoItems(items []sip.RecordItem) []RecordInfoItem {
	out := make([]RecordInfoItem, 0, len(items))
	for _, it := range items {
		out = append(out, RecordInfoItem{
			DeviceID:   it.DeviceID,
			Name:       it.Name,
			FilePath:   it.FilePath,
			Address:    it.Address,
			StartTime:  it.StartTime,
			EndTime:    it.EndTime,
			Secrecy:    it.Secrecy,
			Type:       it.Type,
			RecorderID: it.RecorderID,
			FileSize:   it.FileSize,
		})
	}
	return out
}

// RecordInfo POST /videolinks/:id/record-info：可选请求体 {startTime,endTime}；不落库、不改记录。
func (h *Handler) RecordInfo(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var req RecordInfoRequest
	if c.Request != nil && c.Request.ContentLength > 0 {
		if !response.BindJSON(c, &req) {
			return
		}
	}
	v, err := h.svc.RecordInfo(c.Request.Context(), id, req)
	respond(c, v, err)
}

// recordInfoAudit 返回写操作审计中间件（模块 videolink / 动作 record-info）。
// 与 probe 同理：Default() 必须请求时再取——业务模块的 Register 早于内置 log 模块。
func recordInfoAudit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if store := logmod.Default(); store != nil {
			store.Middleware("videolink", "record-info")(c)
			return
		}
		c.Next()
	}
}
