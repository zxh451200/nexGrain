import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Base, BaseForm } from './api'

let items: Base[] = [
  {
    id: '1880000000000000001',
    name: '1 号平房仓',
    zone: '东库区',
    grainType: '小麦',
    capacity: 1.5,
    status: 'enabled',
    kqdm: 'KQ370102',
    cfdm: 'KQ370102-CF001',
    ajdh: 'AJ-01',
    hwdm: 'HW-001',
    xzqh: '370102',
    jd: 117.120128,
    wd: 36.651216,
    cflx: '平房仓',
    cfzt: '在用',
    createdAt: '2026-01-06T08:15:00.000Z',
    updatedAt: '2026-01-06T08:15:00.000Z',
  },
  {
    id: '1880000000000000002',
    name: '2 号浅圆仓',
    zone: '东库区',
    grainType: '玉米',
    capacity: 2,
    status: 'enabled',
    kqdm: 'KQ370102',
    cfdm: 'KQ370102-CF002',
    ajdh: 'AJ-02',
    hwdm: 'HW-002',
    xzqh: '370102',
    jd: 117.121503,
    wd: 36.652884,
    cflx: '浅圆仓',
    cfzt: '在用',
    createdAt: '2026-01-18T09:40:00.000Z',
    updatedAt: '2026-02-03T14:05:00.000Z',
  },
  {
    id: '1880000000000000003',
    name: '3 号立筒仓',
    zone: '西库区',
    grainType: '稻谷',
    capacity: 0.8,
    status: 'disabled',
    kqdm: 'KQ370104',
    cfdm: 'KQ370104-CF003',
    ajdh: 'AJ-03',
    hwdm: 'HW-003',
    xzqh: '370104',
    jd: 116.992734,
    wd: 36.670214,
    cflx: '立筒仓',
    cfzt: '空仓',
    createdAt: '2026-02-12T10:20:00.000Z',
    updatedAt: '2026-03-01T16:30:00.000Z',
  },
  {
    id: '1880000000000000004',
    name: '4 号平房仓',
    zone: '西库区',
    grainType: '大豆',
    capacity: 1.2,
    status: 'enabled',
    kqdm: 'KQ370104',
    cfdm: 'KQ370104-CF004',
    ajdh: 'AJ-04',
    hwdm: 'HW-004',
    xzqh: '370104',
    jd: 116.990118,
    wd: 36.668973,
    cflx: '平房仓',
    cfzt: '轮换中',
    createdAt: '2026-03-09T07:55:00.000Z',
    updatedAt: '2026-04-21T11:10:00.000Z',
  },
  {
    id: '1880000000000000005',
    name: '5 号楼房仓',
    zone: '南库区',
    grainType: '小麦',
    capacity: 0.6,
    status: 'enabled',
    kqdm: 'KQ370112',
    cfdm: 'KQ370112-CF005',
    ajdh: 'AJ-05',
    hwdm: 'HW-005',
    xzqh: '370112',
    jd: 117.065321,
    wd: 36.681457,
    cflx: '楼房仓',
    cfzt: '待入粮',
    createdAt: '2026-04-15T13:25:00.000Z',
    updatedAt: '2026-05-27T09:05:00.000Z',
  },
  {
    id: '1880000000000000006',
    name: '6 号浅圆仓',
    zone: '南库区',
    grainType: '玉米',
    capacity: 1,
    status: 'disabled',
    kqdm: 'KQ370112',
    cfdm: 'KQ370112-CF006',
    ajdh: 'AJ-06',
    hwdm: 'HW-006',
    xzqh: '370112',
    jd: 117.066904,
    wd: 36.682991,
    cflx: '浅圆仓',
    cfzt: '空仓',
    createdAt: '2026-05-22T15:45:00.000Z',
    updatedAt: '2026-06-30T10:15:00.000Z',
  },
]

// ---- 编码生成（LS/T 1714-2018 与 2020 上报接口）mock 桩 ----
// 与后端 internal/modules/base/codegen.go 同口径；位数/取值以归档原文为准（见 docs-biz/02 §5）。
const USCC_CHARS = '0123456789ABCDEFGHJKLMNPQRTUWXY'
const HOUSE_WIDTH: Record<string, number> = { 'ls-t-1714': 3, 'interface-2020': 4 }

const zpad = (n: number, width: number) => String(n).padStart(width, '0')

function seqValue(field: string, raw: unknown, width: number, min: number, max: number): string {
  const v = String(raw ?? '').trim()
  if (v === '') mockError(400, `缺少 ${field} 顺序码`)
  if (!/^[0-9]+$/.test(v)) mockError(400, `${field} 顺序码只能是数字: ${v}`)
  if (v.length > width) mockError(400, `${field} 顺序码超过 ${width} 位: ${v}`)
  const n = Number(v)
  if (n < min || n > max) mockError(400, `${field} 顺序码取值应在 ${zpad(min, width)}–${zpad(max, width)} 之间: ${v}`)
  return zpad(n, width)
}

function previewCodes(query: Record<string, unknown>) {
  const mode = String(query.mode ?? '').trim() || 'ls-t-1714'
  const houseWidth = HOUSE_WIDTH[mode]
  if (!houseWidth) mockError(400, `未知口径: ${mode}`)
  const ent = String(query.enterprise ?? '').trim()
  if (ent === '') mockError(400, '缺少企业代码')
  if (ent.length !== 18) mockError(400, `企业代码应为 18 位，实际 ${ent.length} 位`)
  for (const ch of ent) if (!USCC_CHARS.includes(ch)) mockError(400, `企业代码含非法字符: ${ch}`)
  const houseMax = houseWidth === 4 ? 9999 : 999
  const area = seqValue('area', query.area, 3, 0, 999)
  const house = seqValue('house', query.house, houseWidth, 1, houseMax)
  const room = seqValue('room', query.room, 3, 0, 999)
  const location = seqValue('location', query.location, 2, 1, 99)
  const areaCode = ent + area
  const houseCode = areaCode + house
  const roomCode = houseCode + room
  const locationCode = roomCode + location
  return {
    mode,
    area: areaCode,
    house: houseCode,
    room: roomCode,
    location: locationCode,
    lengths: { area: areaCode.length, house: houseCode.length, room: roomCode.length, location: locationCode.length },
  }
}

const CODES_SPEC = {
  source: 'LS/T 1714-2018《粮油仓储设施标识编码规则》；《数据互通共享技术规范 2020 版》7.1.1.2～7.1.1.5（口径以省级平台现行要求为准）',
  enterprise: {
    key: 'enterprise',
    name: '仓储企业代码',
    width: 18,
    min: '',
    max: '',
    charset: '0-9A-Z（不含 I/O/S/V/Z）',
    note: '统一社会信用代码（GB 32100）',
  },
  segments: [
    { key: 'area', name: '库区顺序码', width: 3, min: '000', max: '999', charset: '数字', note: '001–999；中储粮中心库本级取 000' },
    { key: 'house', name: '仓房（油罐）顺序码', width: 3, min: '001', max: '999', charset: '数字', note: 'LS/T 原版 3 位；2020 接口 4 位' },
    { key: 'room', name: '廒间顺序码', width: 3, min: '000', max: '999', charset: '数字', note: '无廒间取 001；罩棚等取 999；油罐取值存疑' },
    { key: 'location', name: '货位顺序码', width: 2, min: '01', max: '99', charset: '数字', note: '不区分货位取 01' },
  ],
  modes: [
    { mode: 'ls-t-1714', standard: 'LS/T 1714-2018 原版', houseWidth: 3, widths: { area: 3, house: 3, room: 3, location: 2 }, lengths: { area: 21, house: 24, room: 27, location: 29 } },
    { mode: 'interface-2020', standard: '数据互通共享技术规范 2020（1103/1104/1105 上报接口）', houseWidth: 4, widths: { area: 3, house: 4, room: 3, location: 2 }, lengths: { area: 21, house: 25, room: 28, location: 30 } },
  ],
  differences: [
    '仓房（油罐）顺序码：LS/T 1714 原版 3 位（仓房 24 位）→ 2020 上报接口 4 位（仓房 25 位，不足补 0）。',
    '廒间/货位随仓房段变化：LS/T 原版 27/29；2020 接口 28/30。',
  ],
  openItems: [
    '廒间（油罐）取值存疑：归档原文 000，docs-biz/10 §4.2 转录为 001，待甲方确认。',
    '报文字段长度两代并存，以省级平台现行要求为准。',
  ],
}

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Base, b: Base) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/bases',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.zone.toLowerCase().includes(kw) || x.grainType.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 状态推进：仅接受 enabled / disabled，非法状态返回 400（与后端 /bases/:id/status 一致）
    method: 'POST',
    url: '/bases/:id/status',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const status = String((body as { status?: string } | undefined)?.status ?? '')
      if (status !== 'enabled' && status !== 'disabled') mockError(400, `非法的库房状态: ${status}`)
      const next: Base = { ...cur, status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/bases/codes/spec', handler: () => CODES_SPEC },
  { method: 'GET', url: '/bases/codes/preview', handler: ({ query }) => previewCodes(query) },
  { method: 'GET', url: '/bases/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/bases',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as BaseForm
      const row: Base = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/bases/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Base = { ...cur, ...(body as BaseForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/bases/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/bases',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/bases/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.name.toLowerCase().includes(kw) || x.zone.toLowerCase().includes(kw) || x.grainType.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.name, r.zone, r.grainType, r.capacity, r.status].join(','))
      const content = `\uFEFF名称,区域,粮种,容量,状态\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('base.export', `bases-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
