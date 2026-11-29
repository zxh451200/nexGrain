package videolink

import (
	"github.com/gin-gonic/gin"

	"nextgrain--git/core/response"
)

// DialParam 是一条 GB/T 28181 平台对接必需参数清单项，纯函数内置、不落库。
// Confirmed 一律 false：参数数值仍待甲方提供（与 calib 参考模板 / stock 参考定额同口径：参考值，待甲方确认）。
type DialParam struct {
	Group     string `json:"group"`     // 分组：平台信息 / 注册与鉴权 / 媒体传输 / 目录与订阅
	Key       string `json:"key"`       // 参数标识（与 videolink 表字段 / GB/T 28181 信令字段对齐）
	Name      string `json:"name"`      // 参数名称
	Required  bool   `json:"required"`  // 是否对接必需
	Confirmed bool   `json:"confirmed"` // 是否已由甲方确认（当前一律 false）
	Basis     string `json:"basis"`     // 依据（国标号 / 条款名）
	Example   string `json:"example"`   // 示例值（仅示意格式，非真实值）
}

// ParamsResp 是 GET /videolinks/params 的响应：扁平参数清单（每项自带 group）+ 口径说明。
// 扁平返回、前端按 group 保序分组展示（分组卡片），与 calib 参考模板「只读 + 口径说明」同风格。
type ParamsResp struct {
	Params []DialParam `json:"params"`
	Note   string      `json:"note"`
}

// paramsNote 是参数清单的口径说明（随接口返回，前端直接展示）。
const paramsNote = "以下为 GB/T 28181-2022 平台对接必需参数清单（依据 GB/T 28181-2022 及相关条款）；" +
	"参数数值（平台 IP / 端口 / 编码 / 账号 / 密码、媒体端口等）仍待甲方提供，全部 confirmed=false，" +
	"落地时按记录逐条确认。媒体转发由甲方既有 GB/T 28181 平台承担，本系统仅做信令对接。"

// builtinDialParams 是内置的平台对接必需参数清单，按「平台信息 / 注册与鉴权 / 媒体传输 / 目录与订阅」分组，
// Key 尽量与 videolink 业务表字段及 GB/T 28181 信令字段对齐。
var builtinDialParams = []DialParam{
	// ---- 平台信息 ----
	{Group: "平台信息", Key: "platformName", Name: "平台名称", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 5.1 互联结构", Example: "省级粮食监管视频平台（GB/T 28181）"},
	{Group: "平台信息", Key: "platformIp", Name: "平台 SIP 服务 IP", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 6.1 SIP 服务器地址", Example: "10.20.30.11"},
	{Group: "平台信息", Key: "platformPort", Name: "平台 SIP 服务端口", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 6.1 SIP 服务器端口（缺省 5060）", Example: "5060"},
	{Group: "平台信息", Key: "platformId", Name: "平台 SIP 域（国标编码）", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 附录 D 统一编码规则", Example: "34020000002000000001"},
	{Group: "平台信息", Key: "transport", Name: "SIP 传输协议", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 6.1 SIP 传输（UDP / TCP）", Example: "UDP"},

	// ---- 注册与鉴权 ----
	{Group: "注册与鉴权", Key: "deviceId", Name: "本端（网关）国标编码", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 附录 D 统一编码规则", Example: "34020000001320000001"},
	{Group: "注册与鉴权", Key: "deviceUser", Name: "设备 SIP 账号", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 6.2 注册与鉴权（Digest）", Example: "34020000001320000001"},
	{Group: "注册与鉴权", Key: "devicePassword", Name: "设备 SIP 密码", Required: true, Confirmed: false,
		Basis: "RFC 2617 Digest 摘要认证（GB/T 28181-2022 引用）", Example: "******（甲方设置，写敏感、不回传）"},
	{Group: "注册与鉴权", Key: "registerExpires", Name: "注册有效期（秒）", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 6.2 注册（Expires）", Example: "3600"},
	{Group: "注册与鉴权", Key: "keepaliveInterval", Name: "心跳周期（秒）", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 6.2 心跳（Keepalive）", Example: "60"},
	{Group: "注册与鉴权", Key: "realm", Name: "认证域（realm）", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 6.2 Digest 认证挑战（WWW-Authenticate）", Example: "3402000000"},

	// ---- 媒体传输 ----
	{Group: "媒体传输", Key: "mediaTransport", Name: "媒体传输方式", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 7 媒体传输（RTP / RTCP）", Example: "RTP / RTCP over UDP"},
	{Group: "媒体传输", Key: "psEncapsulation", Name: "媒体封装", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 附录 B 媒体封装（PS）", Example: "PS 封装（由甲方平台承担）"},
	{Group: "媒体传输", Key: "mediaPortRange", Name: "媒体端口范围", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 7 媒体传输（端口分配）", Example: "30000-30500"},
	{Group: "媒体传输", Key: "streamType", Name: "码流类型", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 7 媒体传输（主 / 子码流）", Example: "主码流"},
	{Group: "媒体传输", Key: "ssrc", Name: "媒体流标识（SSRC）", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 附录 C SSRC 编码规则", Example: "由平台分配"},

	// ---- 目录与订阅 ----
	{Group: "目录与订阅", Key: "channelCode", Name: "通道（设备）编码", Required: true, Confirmed: false,
		Basis: "GB/T 28181-2022 附录 D 统一编码规则", Example: "34020000001320000001"},
	{Group: "目录与订阅", Key: "catalogInterval", Name: "目录查询周期", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 6.3 目录查询（Catalog）", Example: "按需 / 每天"},
	{Group: "目录与订阅", Key: "catalogSumNum", Name: "目录分片数量上限（SumNum）", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 6.3 目录查询（SumNum 分片）", Example: "1000"},
	{Group: "目录与订阅", Key: "subscribeNotify", Name: "订阅通知（目录 / 告警变更）", Required: false, Confirmed: false,
		Basis: "GB/T 28181-2022 8 订阅与通知", Example: "平台主动推送（当前未实现，预留）"},
}

// dialParams 返回内置参数清单的副本；每次返回全新切片，调用方修改不会互相影响。
func dialParams() []DialParam {
	out := make([]DialParam, len(builtinDialParams))
	copy(out, builtinDialParams)
	return out
}

// Params GET /videolinks/params：内置 GB/T 28181-2022 平台对接必需参数清单（只读、不落库、不审计、不下发）。
func (h *Handler) Params(c *gin.Context) {
	response.OK(c, ParamsResp{Params: dialParams(), Note: paramsNote})
}
