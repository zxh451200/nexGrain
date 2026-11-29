import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { RecordInfoItem, Videolink, VideolinkForm } from './api'

/** P0 示例：视频联网对接（甲方已有 GB/T 28181 平台，本系统只做目录/在线率/状态与调阅跳转，不自建流媒体）。 */
let items: Videolink[] = [
  {
    id: '1880000000000000031',
    platform: '省级粮食监管视频平台（GB/T 28181）',
    channelNo: '34020000001320000001',
    onlineRate: 99.2,
    status: 'normal',
    platformIp: '10.20.30.11',
    platformPort: 5060,
    platformId: '34020000002000000001',
    deviceId: '34020000001320000001',
    deviceUser: '34020000001320000001',
    channelTotal: 12,
    channelOnline: 12,
    lastProbeAt: '2026-06-21T00:30:00.000Z',
    lastProbeMessage: '探测成功：通道 12 路 / 在线 12 路',
    createdAt: '2026-03-05T01:10:00.000Z',
    updatedAt: '2026-06-21T00:30:00.000Z',
  },
  {
    id: '1880000000000000032',
    platform: '省级粮食监管视频平台（GB/T 28181）',
    channelNo: '34020000001320000002',
    onlineRate: 92.5,
    status: 'abnormal',
    platformIp: '10.20.30.11',
    platformPort: 5060,
    platformId: '34020000002000000001',
    deviceId: '34020000001320000002',
    deviceUser: '34020000001320000002',
    channelTotal: 12,
    channelOnline: 11,
    lastProbeAt: '2026-06-21T00:30:00.000Z',
    lastProbeMessage: '探测成功：通道 12 路 / 在线 11 路',
    createdAt: '2026-03-05T01:10:00.000Z',
    updatedAt: '2026-06-21T00:30:00.000Z',
  },
  {
    id: '1880000000000000033',
    platform: '库内综合安防平台',
    channelNo: '34020000001320000011',
    onlineRate: 100,
    status: 'normal',
    platformIp: '10.20.31.5',
    platformPort: 5060,
    platformId: '34020000002000000005',
    deviceId: '34020000001320000011',
    deviceUser: '34020000001320000011',
    channelTotal: 6,
    channelOnline: 6,
    lastProbeAt: '2026-06-20T23:05:00.000Z',
    lastProbeMessage: '探测成功：通道 6 路 / 在线 6 路',
    createdAt: '2026-03-18T07:45:00.000Z',
    updatedAt: '2026-06-20T23:05:00.000Z',
  },
  {
    id: '1880000000000000034',
    platform: '库内综合安防平台',
    channelNo: '34020000001320000012',
    onlineRate: 88,
    status: 'abnormal',
    platformIp: '10.20.31.5',
    platformPort: 5060,
    platformId: '34020000002000000005',
    deviceId: '34020000001320000012',
    deviceUser: '34020000001320000012',
    channelTotal: 6,
    channelOnline: 5,
    lastProbeAt: '2026-06-19T16:40:00.000Z',
    lastProbeMessage: '探测成功：通道 6 路 / 在线 5 路',
    createdAt: '2026-03-18T07:45:00.000Z',
    updatedAt: '2026-06-19T16:40:00.000Z',
  },
  {
    id: '1880000000000000035',
    platform: '直属库视频汇聚平台',
    channelNo: '34020000001320000021',
    onlineRate: 96.8,
    status: 'normal',
    platformIp: '',
    platformPort: 0,
    platformId: '',
    deviceId: '',
    deviceUser: '',
    channelTotal: 0,
    channelOnline: 0,
    lastProbeAt: null,
    lastProbeMessage: '',
    createdAt: '2026-04-09T02:20:00.000Z',
    updatedAt: '2026-06-21T01:15:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Videolink, b: Videolink) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/videolinks',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.platform.toLowerCase().includes(kw) || x.channelNo.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 对接参数清单（只读）：复刻后端 internal/modules/videolink/params.go 的 Params
    // （GB/T 28181-2022 平台对接必需参数，按组分；全部 confirmed=false —— 数值仍待甲方提供）
    method: 'GET',
    url: '/videolinks/params',
    handler: () => ({
      params: [
        { group: '平台信息', key: 'platformName', name: '平台名称', required: true, confirmed: false, basis: 'GB/T 28181-2022 5.1 互联结构', example: '省级粮食监管视频平台（GB/T 28181）' },
        { group: '平台信息', key: 'platformIp', name: '平台 SIP 服务 IP', required: true, confirmed: false, basis: 'GB/T 28181-2022 6.1 SIP 服务器地址', example: '10.20.30.11' },
        { group: '平台信息', key: 'platformPort', name: '平台 SIP 服务端口', required: true, confirmed: false, basis: 'GB/T 28181-2022 6.1 SIP 服务器端口（缺省 5060）', example: '5060' },
        { group: '平台信息', key: 'platformId', name: '平台 SIP 域（国标编码）', required: true, confirmed: false, basis: 'GB/T 28181-2022 附录 D 统一编码规则', example: '34020000002000000001' },
        { group: '平台信息', key: 'transport', name: 'SIP 传输协议', required: false, confirmed: false, basis: 'GB/T 28181-2022 6.1 SIP 传输（UDP / TCP）', example: 'UDP' },
        { group: '注册与鉴权', key: 'deviceId', name: '本端（网关）国标编码', required: true, confirmed: false, basis: 'GB/T 28181-2022 附录 D 统一编码规则', example: '34020000001320000001' },
        { group: '注册与鉴权', key: 'deviceUser', name: '设备 SIP 账号', required: true, confirmed: false, basis: 'GB/T 28181-2022 6.2 注册与鉴权（Digest）', example: '34020000001320000001' },
        { group: '注册与鉴权', key: 'devicePassword', name: '设备 SIP 密码', required: true, confirmed: false, basis: 'RFC 2617 Digest 摘要认证（GB/T 28181-2022 引用）', example: '******（甲方设置，写敏感、不回传）' },
        { group: '注册与鉴权', key: 'registerExpires', name: '注册有效期（秒）', required: true, confirmed: false, basis: 'GB/T 28181-2022 6.2 注册（Expires）', example: '3600' },
        { group: '注册与鉴权', key: 'keepaliveInterval', name: '心跳周期（秒）', required: false, confirmed: false, basis: 'GB/T 28181-2022 6.2 心跳（Keepalive）', example: '60' },
        { group: '注册与鉴权', key: 'realm', name: '认证域（realm）', required: false, confirmed: false, basis: 'GB/T 28181-2022 6.2 Digest 认证挑战（WWW-Authenticate）', example: '3402000000' },
        { group: '媒体传输', key: 'mediaTransport', name: '媒体传输方式', required: true, confirmed: false, basis: 'GB/T 28181-2022 7 媒体传输（RTP / RTCP）', example: 'RTP / RTCP over UDP' },
        { group: '媒体传输', key: 'psEncapsulation', name: '媒体封装', required: true, confirmed: false, basis: 'GB/T 28181-2022 附录 B 媒体封装（PS）', example: 'PS 封装（由甲方平台承担）' },
        { group: '媒体传输', key: 'mediaPortRange', name: '媒体端口范围', required: false, confirmed: false, basis: 'GB/T 28181-2022 7 媒体传输（端口分配）', example: '30000-30500' },
        { group: '媒体传输', key: 'streamType', name: '码流类型', required: false, confirmed: false, basis: 'GB/T 28181-2022 7 媒体传输（主 / 子码流）', example: '主码流' },
        { group: '媒体传输', key: 'ssrc', name: '媒体流标识（SSRC）', required: false, confirmed: false, basis: 'GB/T 28181-2022 附录 C SSRC 编码规则', example: '由平台分配' },
        { group: '目录与订阅', key: 'channelCode', name: '通道（设备）编码', required: true, confirmed: false, basis: 'GB/T 28181-2022 附录 D 统一编码规则', example: '34020000001320000001' },
        { group: '目录与订阅', key: 'catalogInterval', name: '目录查询周期', required: false, confirmed: false, basis: 'GB/T 28181-2022 6.3 目录查询（Catalog）', example: '按需 / 每天' },
        { group: '目录与订阅', key: 'catalogSumNum', name: '目录分片数量上限（SumNum）', required: false, confirmed: false, basis: 'GB/T 28181-2022 6.3 目录查询（SumNum 分片）', example: '1000' },
        { group: '目录与订阅', key: 'subscribeNotify', name: '订阅通知（目录 / 告警变更）', required: false, confirmed: false, basis: 'GB/T 28181-2022 8 订阅与通知', example: '平台主动推送（当前未实现，预留）' },
      ],
      note: '以下为 GB/T 28181-2022 平台对接必需参数清单（依据 GB/T 28181-2022 及相关条款）；参数数值（平台 IP / 端口 / 编码 / 账号 / 密码、媒体端口等）仍待甲方提供，全部 confirmed=false，落地时按记录逐条确认。媒体转发由甲方既有 GB/T 28181 平台承担，本系统仅做信令对接。',
    }),
  },
  { method: 'GET', url: '/videolinks/:id', handler: ({ params }) => find(params.id) },
  {
    // 在线率巡检：复刻后端 internal/modules/videolink/logic.go 的 Check
    // （在线率 < 95% 判 abnormal，否则 normal，并回写状态）
    method: 'POST',
    url: '/videolinks/:id/check',
    handler: ({ params }) => {
      const cur = find(params.id)
      const status = cur.onlineRate < 95 ? 'abnormal' : 'normal'
      const row: Videolink = { ...cur, status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? row : x))
      return row
    },
  },
  {
    // 信令探测：复刻后端 internal/modules/videolink/probe.go 的 Probe（REGISTER + Keepalive + Catalog）。
    // 未配置平台 IP / 设备编码的记录返回 502，用于演示「失败原因提示」；其余按现有通道数回写在线率与状态。
    method: 'POST',
    url: '/videolinks/:id/probe',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (!cur.platformIp || !cur.deviceId) mockError(502, '未配置平台 IP / 设备编码，无法发起信令探测')
      const onlineRate = cur.channelTotal > 0 ? Math.round((cur.channelOnline / cur.channelTotal) * 1000) / 10 : 0
      const row: Videolink = {
        ...cur,
        onlineRate,
        status: onlineRate < 95 ? 'abnormal' : 'normal',
        lastProbeAt: new Date().toISOString(),
        lastProbeMessage: `探测成功：通道 ${cur.channelTotal} 路 / 在线 ${cur.channelOnline} 路`,
        updatedAt: new Date().toISOString(),
      }
      items = items.map((x) => (x.id === cur.id ? row : x))
      return row
    },
  },
  {
    // 历史回放：复刻后端 record-info（GB/T 28181 RecordInfo 信令，只查信令、不落库）。
    // 返回演示用的 3 条回放记录；deviceId 用该记录的通道编码示意。
    method: 'POST',
    url: '/videolinks/:id/record-info',
    handler: ({ params }) => {
      const cur = find(params.id)
      const ch = cur.channelNo || cur.deviceId || '34020000001320000001'
      const items: RecordInfoItem[] = [
        { deviceId: ch, name: '1号仓东侧', filePath: `/records/${ch}/20261020_080000.mp4`, address: '1号仓', startTime: '2026-10-20T08:00:00', endTime: '2026-10-20T08:15:00', secrecy: '0', type: 'time', recorderId: cur.id, fileSize: '128.5' },
        { deviceId: ch, name: '1号仓东侧', filePath: `/records/${ch}/20261020_103000.mp4`, address: '1号仓', startTime: '2026-10-20T10:30:00', endTime: '2026-10-20T10:45:00', secrecy: '0', type: 'time', recorderId: cur.id, fileSize: '132.0' },
        { deviceId: ch, name: '1号仓东侧', filePath: `/records/${ch}/20261020_140000.mp4`, address: '1号仓', startTime: '2026-10-20T14:00:00', endTime: '2026-10-20T14:12:00', secrecy: '0', type: 'alarm', recorderId: cur.id, fileSize: '96.8' },
      ]
      return { ok: true, sumNum: items.length, items, message: `回放记录 ${items.length} 条` }
    },
  },
  {
    method: 'POST',
    url: '/videolinks',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as VideolinkForm
      const row: Videolink = { ...f, id: genId(), channelTotal: 0, channelOnline: 0, lastProbeAt: null, lastProbeMessage: '', createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/videolinks/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Videolink = { ...cur, ...(body as VideolinkForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/videolinks/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/videolinks',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
