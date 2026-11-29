import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Device, DeviceForm, DevicePoint, DevicePointInput } from './api'

let items: Device[] = [
  {
    id: '1880000000000000001',
    name: '1 号仓测温电缆',
    kind: '测温电缆',
    model: '昆仑海岸 KL-DS18B20-30M',
    protocol: 'Modbus-RTU',
    location: '1 号平房仓',
    status: 'online',
    createdAt: '2026-01-07T08:10:00.000Z',
    updatedAt: '2026-01-07T08:10:00.000Z',
  },
  {
    id: '1880000000000000002',
    name: '东库区粮情测控分机',
    kind: '粮情测控分机',
    model: '昆仑海岸 KL-LK2000',
    protocol: 'Modbus-RTU',
    location: '东库区配电间',
    status: 'online',
    createdAt: '2026-01-15T09:25:00.000Z',
    updatedAt: '2026-02-08T15:40:00.000Z',
  },
  {
    id: '1880000000000000003',
    name: '2 号仓气体检测仪',
    kind: '气体检测仪',
    model: '华瑞 GT-903-CO2',
    protocol: 'Modbus-TCP',
    location: '2 号浅圆仓',
    status: 'online',
    createdAt: '2026-02-03T14:05:00.000Z',
    updatedAt: '2026-03-11T10:30:00.000Z',
  },
  {
    id: '1880000000000000004',
    name: '中控室测温主机',
    kind: '测温主机',
    model: '中粮工科 ZWX-M8',
    protocol: 'Modbus-TCP',
    location: '中控室',
    status: 'online',
    createdAt: '2026-03-02T11:15:00.000Z',
    updatedAt: '2026-04-19T16:50:00.000Z',
  },
  {
    id: '1880000000000000005',
    name: '东库区大门门磁',
    kind: '门磁',
    model: '霍尼韦尔 MC-38',
    protocol: '干接点',
    location: '东库区大门',
    status: 'offline',
    createdAt: '2026-04-11T07:35:00.000Z',
    updatedAt: '2026-05-23T09:20:00.000Z',
  },
  {
    id: '1880000000000000006',
    name: '库区周界摄像头',
    kind: '摄像头',
    model: '海康威视 DS-2CD7A47',
    protocol: 'RTSP',
    location: '库区周界',
    status: 'online',
    createdAt: '2026-05-20T13:45:00.000Z',
    updatedAt: '2026-06-28T08:55:00.000Z',
  },
]

// ---- 设备点表（device_point）mock ----
// /devices/points 与 /devices/:id 同为两段路径，必须先注册，否则会被 /devices/:id 抢先匹配。

interface CsvColumns {
  index(name: string): number
}

/** 点表 CSV 固定表头（与后端 point.CSVHeader 一致）。 */
const POINT_CSV_HEADER = [
  'device_code',
  'zone',
  'warehouse',
  'point_type',
  'unit',
  'protocol',
  'address',
  'range',
  'interval',
  'alarm_high',
]

const makePoint = (
  deviceCode: string,
  zone: string,
  warehouse: string,
  pointType: string,
  unit: string,
  protocol: string,
  address: string,
  range: string,
  interval: string,
  alarmHigh: number | null,
  enabled: boolean,
): DevicePoint => {
  const now = new Date().toISOString()
  return { id: genId(), deviceCode, zone, warehouse, pointType, unit, protocol, address, range, interval, alarmHigh, enabled, createdAt: now, updatedAt: now }
}

let pointItems: DevicePoint[] = [
  makePoint('TC-101', '1区', '1号仓', 'temperature', '℃', 'RS485', 'reg=1', '0~50', '5m', 40, true),
  makePoint('TC-102', '1区', '1号仓', 'humidity', '%RH', 'RS485', 'reg=2', '0~100', '5m', 90, true),
  makePoint('CO2-101', '1区', '1号仓', 'co2', 'ppm', 'MQTT', 'mqtt/co2', '0~5000', '1m', 3000, true),
  makePoint('TC-201', '2区', '2号仓', 'temperature', '℃', 'RS485', 'reg=1', '0~50', '5m', 40, true),
  makePoint('TC-202', '2区', '2号仓', 'humidity', '%RH', 'RS485', 'reg=2', '0~100', '5m', 90, true),
  makePoint('PH-301', '3区', '3号仓', 'ph', 'pH', 'Modbus', 'reg=10', '0~14', '10m', null, true),
  makePoint('TC-301', '3区', '3号仓', 'temperature', '℃', 'Modbus', 'reg=1', '-10~50', '5m', 42, true),
  makePoint('W-401', '4区', '4号仓', 'weight', 't', 'RS485', 'reg=3', '0~100', '1m', 80, false),
]

const pointOrder = (a: DevicePoint, b: DevicePoint) => a.deviceCode.localeCompare(b.deviceCode, 'zh-Hans-CN')

/** 拆一行 CSV（支持双引号包裹与转义）。 */
function splitCsvLine(line: string): string[] {
  const out: string[] = []
  let cur = ''
  let quoted = false
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if (quoted) {
      if (ch === '"') {
        if (line[i + 1] === '"') {
          cur += '"'
          i++
        } else quoted = false
      } else cur += ch
    } else if (ch === '"') quoted = true
    else if (ch === ',') {
      out.push(cur)
      cur = ''
    } else cur += ch
  }
  out.push(cur)
  return out
}

/** 解析点表 CSV（表头按列名匹配），校验规则对齐后端 point.ParseCSV。 */
function parsePointsCsv(text: string): DevicePointInput[] {
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/).filter((l) => l.trim() !== '')
  if (lines.length === 0) mockError(400, '点表为空')
  const header: CsvColumns = (() => {
    const cols = splitCsvLine(lines[0]).map((h) => h.trim())
    for (const col of ['device_code', 'point_type']) {
      if (!cols.includes(col)) mockError(400, `point: 缺少表头列 ${col}`)
    }
    return { index: (name: string) => cols.indexOf(name) }
  })()
  const cell = (row: string[], name: string) => {
    const i = header.index(name)
    return i < 0 ? '' : (row[i] ?? '').trim()
  }
  const out: DevicePointInput[] = []
  const seen = new Map<string, number>()
  lines.slice(1).forEach((line, i) => {
    const lineNo = i + 2
    const row = splitCsvLine(line)
    const code = cell(row, 'device_code')
    const ptype = cell(row, 'point_type')
    if (!code) mockError(400, `point: 第 ${lineNo} 行 device_code 为空`)
    if (!ptype) mockError(400, `point: 第 ${lineNo} 行 point_type 为空`)
    const prev = seen.get(code)
    if (prev !== undefined) mockError(400, `point: 第 ${lineNo} 行 device_code "${code}" 与第 ${prev} 行重复`)
    seen.set(code, lineNo)
    const alarmRaw = cell(row, 'alarm_high')
    let alarmHigh: number | null = null
    if (alarmRaw !== '') {
      const n = Number(alarmRaw)
      if (Number.isNaN(n)) mockError(400, `point: 第 ${lineNo} 行 alarm_high 非法`)
      alarmHigh = n
    }
    out.push({
      deviceCode: code,
      zone: cell(row, 'zone'),
      warehouse: cell(row, 'warehouse'),
      pointType: ptype,
      unit: cell(row, 'unit'),
      protocol: cell(row, 'protocol'),
      address: cell(row, 'address'),
      range: cell(row, 'range'),
      interval: cell(row, 'interval'),
      alarmHigh,
      enabled: true,
    })
  })
  return out
}

function pointCsv(rows: DevicePoint[]): string {
  const ptr = (v: number | null) => (v === null ? '' : String(v))
  const body = rows.map((p) =>
    [p.deviceCode, p.zone, p.warehouse, p.pointType, p.unit, p.protocol, p.address, p.range, p.interval, ptr(p.alarmHigh)].join(','),
  )
  return `\uFEFF${POINT_CSV_HEADER.join(',')}\r\n${body.join('\r\n')}\r\n`
}

defineMock([
  {
    method: 'GET',
    url: '/devices/points/library',
    handler: () => {
      const now = new Date().toISOString()
      const mk = (
        deviceCode: string,
        pointType: string,
        unit: string,
        protocol: string,
        address: string,
        range: string,
        interval: string,
        alarmHigh: number | null,
      ): DevicePointInput => ({
        deviceCode,
        zone: '示例库区',
        warehouse: '1号仓',
        pointType,
        unit,
        protocol,
        address,
        range,
        interval,
        alarmHigh,
        enabled: true,
      })
      const view = (p: DevicePointInput) => ({
        id: genId(),
        deviceCode: p.deviceCode,
        zone: p.zone ?? '',
        warehouse: p.warehouse ?? '',
        pointType: p.pointType,
        unit: p.unit ?? '',
        protocol: p.protocol ?? '',
        address: p.address ?? '',
        range: p.range ?? '',
        interval: p.interval ?? '',
        alarmHigh: p.alarmHigh ?? null,
        enabled: p.enabled ?? true,
        createdAt: now,
        updatedAt: now,
      })
      const templates = [
        {
          key: 'grain-temp',
          name: '粮情测温（数字测温电缆）',
          basis: 'LS/T 1707.2-2017 §1 温度检测；LS/T 1813-2017 数字测温电缆',
          points: [
            mk('TC-01-A-01', 'temperature', '℃', 'RS485', 'slave=1;cable=A;layer=1;row=1;col=1', '-40~125', '5m', 25),
            mk('TH-01-WH', 'humidity', '%', 'ModbusTCP', 'ip=192.168.1.20;unit=1;reg=0x0001', '0~100', '5m', 75),
          ],
        },
        {
          key: 'gas',
          name: '气体检测（PH₃ / CO₂ / O₂ / N₂）',
          basis: 'LS/T 1707.2-2017 §4 气体检测',
          points: [
            mk('GS-01-PH3', 'ph3', 'ppm', 'MQTT', 'qc/grain/1/ph3', '0~10', '1m', 1),
            mk('GS-01-CO2', 'co2', 'ppm', 'ModbusTCP', 'ip=192.168.1.21;reg=0x0002', '0~5000', '1m', 1500),
          ],
        },
        {
          key: 'pest',
          name: '虫害在线监测',
          basis: 'LS/T 1707.2-2017 §5 害虫检测；LS/T 1221-2020',
          points: [mk('PE-01-A', 'pest_count', '个', 'MQTT', 'qc/grain/1/pest/a', '0~999', '1h', 10)],
        },
        {
          key: 'moisture',
          name: '在线水分 / 品质',
          basis: 'LS/T 1707.2-2017 §3 粮食品质检测（31 水分）',
          points: [mk('MS-01-A', 'moisture', '%', 'RS485', 'slave=3;reg=0x0020', '8~20', '30m', 14)],
        },
      ].map((tpl) => ({
        key: tpl.key,
        name: tpl.name,
        basis: tpl.basis,
        count: tpl.points.length,
        points: tpl.points.map(view),
      }))
      return { templates, total: templates.reduce((sum, tpl) => sum + tpl.count, 0) }
    },
  },
  {
    method: 'GET',
    url: '/devices/points/library/export',
    handler: () =>
      '\uFEFFtemplate,' +
      POINT_CSV_HEADER.join(',') +
      '\r\ngrain-temp,TC-01-A-01,示例库区,1号仓,temperature,℃,RS485,slave=1;cable=A;layer=1;row=1;col=1,-40~125,5m,25\r\n' +
      'moisture,MS-01-A,示例库区,1号仓,moisture,%,RS485,slave=3;reg=0x0020,8~20,30m,14\r\n',
  },
  {
    method: 'GET',
    url: '/devices/points',
    handler: ({ query }) => {
      let rows = pointItems.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.deviceCode.toLowerCase().includes(kw) || x.warehouse.toLowerCase().includes(kw) || x.address.toLowerCase().includes(kw))
      const zone = String(query.zone ?? '').trim()
      if (zone) rows = rows.filter((x) => x.zone === zone)
      const warehouse = String(query.warehouse ?? '').trim()
      if (warehouse) rows = rows.filter((x) => x.warehouse === warehouse)
      const protocol = String(query.protocol ?? '').trim()
      if (protocol) rows = rows.filter((x) => x.protocol === protocol)
      rows.sort(pointOrder)
      const page = Math.max(1, Number(query.page ?? 1))
      const pageSize = Math.max(1, Number(query.pageSize ?? 10))
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'GET',
    url: '/devices/points/template',
    handler: () =>
      `\uFEFF${POINT_CSV_HEADER.join(',')}\r\nTC-1,1区,1号仓,temperature,℃,RS485,reg=1,0~50,5m,40\r\n`,
  },
  {
    method: 'GET',
    url: '/devices/points/export',
    handler: ({ query }) => {
      let rows = pointItems.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.deviceCode.toLowerCase().includes(kw) || x.warehouse.toLowerCase().includes(kw) || x.address.toLowerCase().includes(kw))
      const warehouse = String(query.warehouse ?? '').trim()
      if (warehouse) rows = rows.filter((x) => x.warehouse === warehouse)
      const protocol = String(query.protocol ?? '').trim()
      if (protocol) rows = rows.filter((x) => x.protocol === protocol)
      rows.sort(pointOrder)
      return pointCsv(rows)
    },
  },
  {
    method: 'POST',
    url: '/devices/points/import',
    handler: ({ body }) => {
      const b = (body ?? {}) as { csv?: string; points?: DevicePointInput[] }
      const rows: DevicePointInput[] = b.csv && b.csv.trim() !== '' ? parsePointsCsv(b.csv) : Array.isArray(b.points) ? b.points : []
      if (rows.length === 0) mockError(400, '点表为空')
      const now = new Date().toISOString()
      let created = 0
      let updated = 0
      for (const r of rows) {
        const idx = pointItems.findIndex((x) => x.deviceCode === r.deviceCode)
        if (idx >= 0) {
          const cur = pointItems[idx]
          pointItems[idx] = {
            ...cur,
            zone: r.zone ?? cur.zone,
            warehouse: r.warehouse ?? cur.warehouse,
            pointType: r.pointType ?? cur.pointType,
            unit: r.unit ?? cur.unit,
            protocol: r.protocol ?? cur.protocol,
            address: r.address ?? cur.address,
            range: r.range ?? cur.range,
            interval: r.interval ?? cur.interval,
            alarmHigh: r.alarmHigh ?? cur.alarmHigh,
            enabled: r.enabled ?? cur.enabled,
            updatedAt: now,
          }
          updated++
        } else {
          pointItems.push({
            id: genId(),
            deviceCode: r.deviceCode,
            zone: r.zone ?? '',
            warehouse: r.warehouse ?? '',
            pointType: r.pointType,
            unit: r.unit ?? '',
            protocol: r.protocol ?? '',
            address: r.address ?? '',
            range: r.range ?? '',
            interval: r.interval ?? '',
            alarmHigh: r.alarmHigh ?? null,
            enabled: r.enabled ?? true,
            createdAt: now,
            updatedAt: now,
          })
          created++
        }
      }
      return { created, updated, total: created + updated }
    },
  },
  {
    method: 'DELETE',
    url: '/devices/points',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',').filter(Boolean)
      pointItems = pointItems.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Device, b: Device) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/devices',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.model.toLowerCase().includes(kw) || x.protocol.toLowerCase().includes(kw) || x.location.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 状态推进：仅接受 online / offline，非法状态返回 400（与后端 /devices/:id/status 一致）
    method: 'POST',
    url: '/devices/:id/status',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const status = String((body as { status?: string } | undefined)?.status ?? '')
      if (status !== 'online' && status !== 'offline') mockError(400, `非法的设备状态: ${status}`)
      const next: Device = { ...cur, status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/devices/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/devices',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as DeviceForm
      const row: Device = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/devices/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Device = { ...cur, ...(body as DeviceForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/devices/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/devices',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/devices/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.name.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.model.toLowerCase().includes(kw) || x.protocol.toLowerCase().includes(kw) || x.location.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.name, r.kind, r.model, r.protocol, r.location, r.status].join(','))
      const content = `\uFEFF名称,类型,型号,协议,位置,状态\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('device.export', `devices-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
