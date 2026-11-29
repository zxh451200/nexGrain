/**
 * 确定性 mock 数据（结构与真实接口完全一致，便于无缝切换）。
 * - 使用固定种子的伪随机数，同一进程内多次调用结果一致，不随刷新抖动。
 * - 统一 200~500ms 延时模拟网络。
 * 真实接口口径见 docs-biz/03-接口契约.md 与 patrol 模块契约。
 */
import type {
  AlarmItem,
  DeviceItem,
  GrainCondItem,
  HealthScore,
  HealthScoreInput,
  OverviewStats,
  PageResult,
  PatrolItem,
  PatrolRecord,
  PatrolTemplate,
  TrendPoint,
  TrendSeries,
  UserInfo,
  WfInstView,
  WarehouseSummary,
  ZoneItem,
} from './types';

/* ---------------- 延时与伪随机 ---------------- */

function mulberry32(seed: number): () => number {
  let a = seed >>> 0;
  return function () {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const rand = mulberry32(20261018);

/** 200~500ms 延时（确定性，落在区间内） */
export function mockDelayMs(): number {
  return 200 + Math.floor(rand() * 300);
}

export function mockResponse<T>(data: T, ms?: number): Promise<T> {
  return new Promise<T>((resolve) => {
    setTimeout(() => resolve(data), ms ?? mockDelayMs());
  });
}

export function mockFail(message: string, ms?: number): Promise<never> {
  return new Promise<never>((_, reject) => {
    setTimeout(() => reject(new Error(message)), ms ?? mockDelayMs());
  });
}

function round(value: number, digits = 1): number {
  const f = Math.pow(10, digits);
  return Math.round(value * f) / f;
}

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, Math.round(value)));
}

function pad2(n: number): string {
  return n < 10 ? `0${n}` : `${n}`;
}

/** 后端时间格式：2006-01-02 15:04:05 */
function fmt(d: Date): string {
  return (
    `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ` +
    `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`
  );
}

const NOW = new Date();

function minutesAgo(minutes: number): string {
  return fmt(new Date(NOW.getTime() - minutes * 60 * 1000));
}

function hoursAgo(hours: number): string {
  return fmt(new Date(NOW.getTime() - hours * 60 * 60 * 1000));
}

function snowflake(index: number): string {
  // 18 位雪花样式 ID（JSON 中 ID 一律字符串）
  return String(1873000000000000000 + index * 977 + 13);
}

/* ---------------- 基础数据 ---------------- */

interface WarehouseSeed {
  warehouse: string;
  zone: string;
  grainType: string;
  capacity: number;
  quantity: number;
  temperature: number;
  humidity: number;
  co2: number;
  moisture: number;
  status: string;
  collectedMinutesAgo: number;
}

const WAREHOUSE_SEEDS: WarehouseSeed[] = [
  { warehouse: '1号仓', zone: '东库区', grainType: '小麦', capacity: 5000, quantity: 4820, temperature: 22.5, humidity: 63, co2: 480, moisture: 12.6, status: 'normal', collectedMinutesAgo: 6 },
  { warehouse: '2号仓', zone: '东库区', grainType: '小麦', capacity: 5000, quantity: 4650, temperature: 24.1, humidity: 66, co2: 620, moisture: 13.1, status: 'normal', collectedMinutesAgo: 9 },
  { warehouse: '3号仓', zone: '东库区', grainType: '玉米', capacity: 4000, quantity: 3720, temperature: 26.8, humidity: 71, co2: 1180, moisture: 14.2, status: 'watch', collectedMinutesAgo: 12 },
  { warehouse: '4号仓', zone: '西库区', grainType: '稻谷', capacity: 6000, quantity: 5580, temperature: 28.4, humidity: 74, co2: 1680, moisture: 14.9, status: 'danger', collectedMinutesAgo: 5 },
  { warehouse: '5号仓', zone: '西库区', grainType: '稻谷', capacity: 6000, quantity: 5340, temperature: 23.7, humidity: 64, co2: 540, moisture: 12.9, status: 'normal', collectedMinutesAgo: 15 },
  { warehouse: '6号仓', zone: '西库区', grainType: '大豆', capacity: 3000, quantity: 2760, temperature: 25.2, humidity: 68, co2: 760, moisture: 13.4, status: 'watch', collectedMinutesAgo: 21 },
];

const ZONES: ZoneItem[] = [
  { id: snowflake(1), name: '东库区', zone: '东库区', grainType: '小麦/玉米', capacity: 14000, status: 'enabled', createdAt: hoursAgo(24 * 210), updatedAt: hoursAgo(24 * 12) },
  { id: snowflake(2), name: '西库区', zone: '西库区', grainType: '稻谷/大豆', capacity: 15000, status: 'enabled', createdAt: hoursAgo(24 * 190), updatedAt: hoursAgo(24 * 9) },
];

const DEVICE_KINDS = ['测温电缆', '温湿度变送器', '气体传感器', '电子虫笼', '水分在线仪'];
const DEVICE_PROTOCOLS = ['ModbusTCP', 'RS485', 'MQTT'];

const DEVICES: DeviceItem[] = [];
WAREHOUSE_SEEDS.forEach((w, wi) => {
  DEVICE_KINDS.forEach((kind, ki) => {
    // 离线设备：4 号仓的气体传感器故意离线，用于演示在线率
    const offline = w.warehouse === '4号仓' && kind === '气体传感器';
    const idx = wi * DEVICE_KINDS.length + ki;
    DEVICES.push({
      id: snowflake(100 + idx),
      name: `${w.warehouse}-${kind}`,
      kind,
      model: `GX-${1000 + ki}`,
      protocol: DEVICE_PROTOCOLS[(wi + ki) % DEVICE_PROTOCOLS.length],
      location: `${w.zone}${w.warehouse}`,
      status: offline ? 'offline' : ki === 4 && wi % 3 === 0 ? 'offline' : 'online',
      createdAt: hoursAgo(24 * 60),
      updatedAt: minutesAgo(10 + idx),
    });
  });
});

function summaryOf(seed: WarehouseSeed): WarehouseSummary {
  return {
    warehouse: seed.warehouse,
    name: `${seed.zone}${seed.warehouse}`,
    zone: seed.zone,
    grainType: seed.grainType,
    quantity: seed.quantity,
    quantityUnit: 't',
    temperature: seed.temperature,
    humidity: seed.humidity,
    co2: seed.co2,
    moisture: seed.moisture,
    status: seed.status,
    collectedAt: minutesAgo(seed.collectedMinutesAgo),
  };
}

const SUMMARIES: WarehouseSummary[] = WAREHOUSE_SEEDS.map(summaryOf);

function grainCondItems(seed: WarehouseSeed): GrainCondItem[] {
  const rows: Array<{ metric: string; value: number; unit: string }> = [
    { metric: 'temperature', value: seed.temperature, unit: '℃' },
    { metric: 'humidity', value: seed.humidity, unit: '%' },
    { metric: 'co2', value: seed.co2, unit: 'ppm' },
    { metric: 'moisture', value: seed.moisture, unit: '%' },
  ];
  return rows.map((r, i) => ({
    id: snowflake(500 + i),
    name: `${seed.warehouse}-${r.metric}`,
    warehouse: seed.warehouse,
    metric: r.metric,
    value: r.value,
    unit: r.unit,
    collectedAt: minutesAgo(seed.collectedMinutesAgo),
    createdAt: minutesAgo(seed.collectedMinutesAgo + 1),
    updatedAt: minutesAgo(seed.collectedMinutesAgo),
  }));
}

/** 近 24 小时趋势（小时粒度，围绕基线做确定性波动） */
function trendsOf(seed: WarehouseSeed): TrendSeries[] {
  const configs: Array<{ metric: string; unit: string; base: number; amp: number; digits: number }> = [
    { metric: 'temperature', unit: '℃', base: seed.temperature, amp: 2.2, digits: 1 },
    { metric: 'humidity', unit: '%', base: seed.humidity, amp: 4, digits: 0 },
    { metric: 'co2', unit: 'ppm', base: seed.co2, amp: Math.max(120, seed.co2 * 0.25), digits: 0 },
    { metric: 'moisture', unit: '%', base: seed.moisture, amp: 0.4, digits: 1 },
  ];
  return configs.map((cfg) => {
    const points: TrendPoint[] = [];
    let sum = 0;
    let min = Number.POSITIVE_INFINITY;
    let max = Number.NEGATIVE_INFINITY;
    for (let i = 23; i >= 0; i -= 1) {
      const d = new Date(NOW.getTime() - i * 60 * 60 * 1000);
      // 昼夜波动 + 确定性噪声
      const diurnal = Math.sin(((23 - i) / 24) * Math.PI * 2 - Math.PI / 3);
      const noise = (rand() - 0.5) * cfg.amp * 0.6;
      const value = round(cfg.base + diurnal * cfg.amp + noise, cfg.digits);
      sum += value;
      if (value < min) min = value;
      if (value > max) max = value;
      points.push({ at: `${pad2(d.getHours())}:00`, value });
    }
    return {
      metric: cfg.metric,
      unit: cfg.unit,
      points,
      min: round(min, cfg.digits),
      max: round(max, cfg.digits),
      avg: round(sum / points.length, cfg.digits),
    };
  });
}

/* ---------------- 报警 ---------------- */

interface AlarmSeed {
  ruleName: string;
  level: string;
  metric: string;
  warehouse: string;
  value: number;
  unit: string;
  threshold: number;
  status: string;
  minutesAgo: number;
  handledBy?: string;
  remark?: string;
}

const ALARM_SEEDS: AlarmSeed[] = [
  { ruleName: '粮温高温', level: 'danger', metric: 'temperature', warehouse: '4号仓', value: 28.4, unit: '℃', threshold: 25, status: 'open', minutesAgo: 32 },
  { ruleName: 'CO₂ 升高', level: 'danger', metric: 'co2', warehouse: '4号仓', value: 1680, unit: 'ppm', threshold: 1500, status: 'acked', minutesAgo: 95, handledBy: '张保管', remark: '已开仓核查，安排机械通风降低浓度' },
  { ruleName: '水分超标', level: 'danger', metric: 'moisture', warehouse: '4号仓', value: 14.9, unit: '%', threshold: 14, status: 'open', minutesAgo: 140 },
  { ruleName: '粮温关注', level: 'watch', metric: 'temperature', warehouse: '3号仓', value: 26.8, unit: '℃', threshold: 25, status: 'open', minutesAgo: 210 },
  { ruleName: 'CO₂ 缓升', level: 'watch', metric: 'co2', warehouse: '3号仓', value: 1180, unit: 'ppm', threshold: 1000, status: 'acked', minutesAgo: 260, handledBy: '李值班', remark: '加密采集频率，观察 24 小时' },
  { ruleName: '设备在线率', level: 'watch', metric: 'online_rate', warehouse: '4号仓', value: 92, unit: '%', threshold: 95, status: 'open', minutesAgo: 330 },
  { ruleName: '粮温关注', level: 'watch', metric: 'temperature', warehouse: '6号仓', value: 25.2, unit: '℃', threshold: 25, status: 'open', minutesAgo: 420 },
  { ruleName: '仓湿偏高', level: 'watch', metric: 'humidity', warehouse: '3号仓', value: 71, unit: '%', threshold: 70, status: 'resolved', minutesAgo: 660, handledBy: '王保管', remark: '通风后回落至 66%，已归档' },
  { ruleName: '数量账实偏差', level: 'danger', metric: 'deviation', warehouse: '2号仓', value: 2.4, unit: '%', threshold: 2, status: 'resolved', minutesAgo: 900, handledBy: '库主任', remark: '复称后账实一致，系计量误差' },
  { ruleName: 'PH₃ 浓度', level: 'danger', metric: 'ph3', warehouse: '5号仓', value: 0.6, unit: 'ppm', threshold: 0.3, status: 'resolved', minutesAgo: 1440, handledBy: '安全员', remark: '熏蒸散气完成，浓度达标' },
  { ruleName: '虫口计数', level: 'watch', metric: 'pest_count', warehouse: '6号仓', value: 12, unit: '个', threshold: 10, status: 'open', minutesAgo: 1680 },
  { ruleName: '粮温关注', level: 'watch', metric: 'temperature', warehouse: '5号仓', value: 23.7, unit: '℃', threshold: 25, status: 'resolved', minutesAgo: 2100, handledBy: '张保管', remark: '未超阈，例行核查完成' },
];

const ALARMS: AlarmItem[] = ALARM_SEEDS.map((a, i) => ({
  id: snowflake(2000 + i),
  ruleName: a.ruleName,
  level: a.level,
  metric: a.metric,
  threshold: a.threshold,
  status: a.status,
  warehouse: a.warehouse,
  value: a.value,
  unit: a.unit,
  handledBy: a.handledBy,
  handledAt: a.status === 'open' ? null : minutesAgo(Math.max(1, a.minutesAgo - 25)),
  remark: a.remark,
  createdAt: minutesAgo(a.minutesAgo),
  updatedAt: minutesAgo(Math.max(1, a.minutesAgo - 25)),
}));

/* ---------------- 巡仓任务 ---------------- */

const PATROL_TEMPLATES: PatrolTemplate[] = [
  { point: '仓房外观', items: ['门窗密闭完好', '仓房无渗漏', '标识牌清晰完整'] },
  { point: '温湿度检查', items: ['测温电缆工作正常', '仓温仓湿记录正常', '局部温升点复核'] },
  { point: '气体与虫害', items: ['CO₂ 浓度在阈值内', '磷化氢浓度无异常', '虫笼检查无虫害'] },
  { point: '设备与安全', items: ['通风设备可正常启动', '消防器材在有效期内', '电气线路无老化'] },
];

const PATROL_SEEDS: Array<{ warehouse: string; route: string; assignee: string; status: string; scheduledHours: number; findings?: string }> = [
  { warehouse: '1号仓', route: '东库区常规巡仓路线 A', assignee: '张保管', status: 'pending', scheduledHours: -6 },
  { warehouse: '3号仓', route: '东库区重点巡仓路线 B', assignee: '李值班', status: 'pending', scheduledHours: -3 },
  { warehouse: '4号仓', route: '西库区高温预警专项巡仓', assignee: '张保管', status: 'in_progress', scheduledHours: 1 },
  { warehouse: '6号仓', route: '西库区常规巡仓路线 A', assignee: '王保管', status: 'pending', scheduledHours: -1 },
  { warehouse: '2号仓', route: '东库区常规巡仓路线 A', assignee: '李值班', status: 'done', scheduledHours: 22, findings: '各项检查正常，测温电缆全部在线' },
  { warehouse: '3号仓', route: '东库区重点巡仓路线 B', assignee: '王保管', status: 'done', scheduledHours: 30, findings: '3 号仓东南角有局部温升，已加密观测' },
  { warehouse: '5号仓', route: '西库区常规巡仓路线 A', assignee: '张保管', status: 'done', scheduledHours: 46, findings: '熏蒸散气已完成，浓度达标' },
  { warehouse: '4号仓', route: '西库区高温预警专项巡仓', assignee: '李值班', status: 'done', scheduledHours: 70, findings: '仓温 28.4℃，已生成报警并安排通风' },
];

const PATROLS: PatrolItem[] = PATROL_SEEDS.map((p, i) => {
  const scheduled = new Date(NOW.getTime() + p.scheduledHours * 60 * 60 * 1000);
  const started = p.status === 'pending' ? null : hoursAgo(Math.max(1, -p.scheduledHours + 1));
  const finished = p.status === 'done' ? hoursAgo(Math.max(0, -p.scheduledHours - 1)) : null;
  return {
    id: snowflake(3000 + i),
    warehouse: p.warehouse,
    route: p.route,
    assignee: p.assignee,
    status: p.status,
    scheduledAt: fmt(scheduled),
    startedAt: started,
    finishedAt: finished,
    findings: p.findings,
    createdAt: hoursAgo(48 + i),
    updatedAt: finished || started || fmt(scheduled),
  };
});

const PATROL_DETAIL_ITEMS: Record<string, PatrolRecord[]> = {};
PATROLS.forEach((p) => {
  if (p.status === 'pending') {
    PATROL_DETAIL_ITEMS[p.id] = [];
    return;
  }
  const rows: PatrolRecord[] = [];
  PATROL_TEMPLATES.slice(0, 3).forEach((t) => {
    t.items.forEach((item) => {
      const abnormal = p.status === 'done' && p.warehouse === '3号仓' && item === '局部温升点复核';
      rows.push({
        point: t.point,
        item,
        result: abnormal ? 'abnormal' : 'normal',
        remark: abnormal ? '东南角粮温较上周上升 0.8℃' : '',
        images: [],
      });
    });
  });
  PATROL_DETAIL_ITEMS[p.id] = rows;
});

/* ---------------- 审批实例（wf-insts） ---------------- */

interface WfSeed {
  title: string;
  defKey: string;
  bizType: string;
  status: string;
  hoursAgo: number;
  current: string[];
  done: string[];
  submitter: string;
  vars: Record<string, unknown>;
  history: Array<{ node: string; actor: string; action: string; comment?: string; hoursAgo: number }>;
}

const WF_SEEDS: WfSeed[] = [
  {
    title: '药剂领用申请（磷化铝 8kg）',
    defKey: 'pesticide-countersign',
    bizType: 'pesticide',
    status: 'running',
    hoursAgo: 5,
    current: ['保管员审批'],
    done: ['发起'],
    submitter: '张保管',
    vars: { pesticide: '磷化铝', quantity: 8, unit: 'kg', warehouse: '5号仓' },
    history: [
      { node: '发起', actor: '张保管', action: 'submit', comment: '5 号仓熏蒸补药', hoursAgo: 5 },
    ],
  },
  {
    title: '熏蒸作业审批（4号仓）',
    defKey: 'fumigation-limit',
    bizType: 'control',
    status: 'running',
    hoursAgo: 9,
    current: ['库主任审批', '安全员会签'],
    done: ['发起'],
    submitter: '李值班',
    vars: { warehouse: '4号仓', amount: 68000, agent: '磷化氢' },
    history: [
      { node: '发起', actor: '李值班', action: 'submit', comment: '仓温偏高，需熏蒸处理', hoursAgo: 9 },
    ],
  },
  {
    title: '机械通风作业审批（3号仓）',
    defKey: 'fumigation-limit',
    bizType: 'control',
    status: 'running',
    hoursAgo: 2,
    current: ['保管组长审批'],
    done: ['发起'],
    submitter: '王保管',
    vars: { warehouse: '3号仓', amount: 12000, agent: '机械通风' },
    history: [
      { node: '发起', actor: '王保管', action: 'submit', comment: 'CO₂ 缓升，拟通风换气', hoursAgo: 2 },
    ],
  },
  {
    title: '报废设备处置申请（4台）',
    defKey: 'pesticide-countersign',
    bizType: 'device',
    status: 'running',
    hoursAgo: 26,
    current: ['库主任审批'],
    done: ['发起', '保管员审批'],
    submitter: '李值班',
    vars: { count: 4, kind: '气体传感器' },
    history: [
      { node: '发起', actor: '李值班', action: 'submit', comment: '4 号仓传感器故障，申请报废', hoursAgo: 26 },
      { node: '保管员审批', actor: '张保管', action: 'approve', comment: '情况属实，同意上报', hoursAgo: 24 },
    ],
  },
  {
    title: '药剂领用申请（敌敌畏 3kg）',
    defKey: 'pesticide-countersign',
    bizType: 'pesticide',
    status: 'approved',
    hoursAgo: 52,
    current: [],
    done: ['发起', '保管员审批', '库主任审批'],
    submitter: '王保管',
    vars: { pesticide: '敌敌畏', quantity: 3, unit: 'kg', warehouse: '6号仓' },
    history: [
      { node: '发起', actor: '王保管', action: 'submit', comment: '虫口计数超标', hoursAgo: 52 },
      { node: '保管员审批', actor: '张保管', action: 'approve', comment: '同意', hoursAgo: 50 },
      { node: '库主任审批', actor: '库主任', action: 'approve', comment: '按规范使用', hoursAgo: 48 },
    ],
  },
  {
    title: '临时出入库申请（2号仓）',
    defKey: 'fumigation-limit',
    bizType: 'stock',
    status: 'rejected',
    hoursAgo: 74,
    current: [],
    done: ['发起', '库主任审批'],
    submitter: '李值班',
    vars: { warehouse: '2号仓', quantity: 120, unit: 't' },
    history: [
      { node: '发起', actor: '李值班', action: 'submit', comment: '客户临时提货', hoursAgo: 74 },
      { node: '库主任审批', actor: '库主任', action: 'reject', comment: '手续不全，补齐出库单后再报', hoursAgo: 72 },
    ],
  },
];

const WF_INSTS: WfInstView[] = WF_SEEDS.map((w, i) => ({
  id: snowflake(4000 + i),
  defId: snowflake(900 + i),
  defKey: w.defKey,
  title: w.title,
  bizType: w.bizType,
  businessKey: `BK-${2026000 + i}`,
  status: w.status,
  current: w.current,
  done: w.done,
  vars: { ...w.vars, submitter: w.submitter },
  votes: {},
  history: w.history.map((h) => ({
    at: hoursAgo(h.hoursAgo),
    node: h.node,
    actor: h.actor,
    action: h.action,
    comment: h.comment,
  })),
  createdAt: hoursAgo(w.hoursAgo),
  updatedAt: hoursAgo(Math.max(1, w.hoursAgo - 2)),
}));

/* ---------------- 用户 ---------------- */

const USERS: UserInfo[] = [
  { id: snowflake(7001), username: 'keeper', nickname: '张保管', tenantId: snowflake(1), roles: ['保管员'], perms: ['graincond:list', 'alarm:list', 'alarm:edit', 'patrol:list', 'patrol:edit'] },
  { id: snowflake(7002), username: 'duty', nickname: '李值班', tenantId: snowflake(1), roles: ['值班员'], perms: ['graincond:list', 'alarm:list', 'patrol:list'] },
  { id: snowflake(7003), username: 'master', nickname: '库主任', tenantId: snowflake(1), roles: ['库主任'], perms: ['*'] },
];

/* ---------------- 对外 mock 接口 ---------------- */

export function mockLogin(username: string, password: string): { user: UserInfo; accessToken: string; refreshToken: string } | null {
  const found = USERS.find((u) => u.username === username);
  if (!found || password.length < 1) {
    return null;
  }
  return {
    user: found,
    accessToken: `mock-access-${found.username}-${NOW.getTime()}`,
    refreshToken: `mock-refresh-${found.username}-${NOW.getTime()}`,
  };
}

export function mockCaptcha(): { key: string; image: string } {
  return { key: `cap-${NOW.getTime()}`, image: '' };
}

export function mockZones(): ZoneItem[] {
  return ZONES.map((z) => ({ ...z }));
}

export function mockDevices(): DeviceItem[] {
  return DEVICES.map((d) => ({ ...d }));
}

export function mockWarehouseSummaries(keyword?: string): WarehouseSummary[] {
  const kw = (keyword || '').trim();
  const list = kw
    ? SUMMARIES.filter((s) => s.warehouse.indexOf(kw) >= 0 || (s.zone || '').indexOf(kw) >= 0 || (s.grainType || '').indexOf(kw) >= 0)
    : SUMMARIES;
  return list.map((s) => ({ ...s }));
}

export function mockGrainDetail(warehouse: string): { summary: WarehouseSummary; items: GrainCondItem[]; series: TrendSeries[] } | null {
  const seed = WAREHOUSE_SEEDS.find((w) => w.warehouse === warehouse);
  if (!seed) return null;
  return { summary: summaryOf(seed), items: grainCondItems(seed), series: trendsOf(seed) };
}

export function mockAlarms(query: { level?: string; status?: string; keyword?: string }): AlarmItem[] {
  const kw = (query.keyword || '').trim();
  return ALARMS.filter((a) => {
    if (query.level && a.level !== query.level) return false;
    if (query.status && a.status !== query.status) return false;
    if (kw && a.ruleName.indexOf(kw) < 0 && (a.warehouse || '').indexOf(kw) < 0) return false;
    return true;
  }).map((a) => ({ ...a }));
}

export function mockAlarm(id: string): AlarmItem | null {
  const found = ALARMS.find((a) => a.id === id);
  return found ? { ...found } : null;
}

export function mockAlarmHandle(id: string, status: string, remark?: string): AlarmItem | null {
  const found = ALARMS.find((a) => a.id === id);
  if (!found) return null;
  found.status = status;
  found.remark = remark || found.remark;
  found.handledBy = found.handledBy || '张保管';
  found.handledAt = fmt(new Date());
  found.updatedAt = found.handledAt as string;
  return { ...found };
}

export function mockHealthScore(input: HealthScoreInput = {}): HealthScore {
  const avgTemp = input.temp === undefined ? 25.1 : input.temp;
  const avgMoisture = input.moisture === undefined ? 13.5 : input.moisture;
  const avgCo2 = input.co2 === undefined ? 900 : input.co2;
  const avgHumidity = input.humidity === undefined ? 68 : input.humidity;
  const pestCount = input.pestCount === undefined ? 8 : input.pestCount;
  const days = input.days === undefined ? 180 : input.days;

  const tempScore = clamp(100 - Math.abs(avgTemp - 20) * 5, 40, 100);
  const moistureScore = clamp(100 - Math.abs(avgMoisture - 12.5) * 20, 40, 100);
  const co2Score = clamp(100 - Math.max(0, avgCo2 - 400) / 18, 30, 100);
  const pestScore = clamp(100 - pestCount * 3, 40, 100);
  const humidityScore = clamp(100 - Math.abs(avgHumidity - 62) * 2.4, 40, 100);
  const ageScore = clamp(100 - Math.max(0, days - 365) / 12, 50, 100);

  const dimensions = [
    { key: 'temperature', label: '粮温', score: tempScore, weight: 0.25 },
    { key: 'moisture', label: '水分', score: moistureScore, weight: 0.2 },
    { key: 'co2', label: 'CO₂', score: co2Score, weight: 0.2 },
    { key: 'pest', label: '虫害', score: pestScore, weight: 0.15 },
    { key: 'humidity', label: '仓湿', score: humidityScore, weight: 0.1 },
    { key: 'age', label: '陈化', score: ageScore, weight: 0.1 },
  ];
  const score = Math.round(dimensions.reduce((acc, d) => acc + d.score * (d.weight || 0), 0));
  const grade = score >= 90 ? 'excellent' : score >= 78 ? 'good' : score >= 62 ? 'fair' : 'poor';
  const moldScore = Math.round(clamp(avgTemp * 2 + avgMoisture * 2 + avgCo2 / 60, 0, 100));
  const pestRiskScore = Math.round(clamp(pestCount * 4 + (avgTemp > 26 ? 12 : 0), 0, 100));

  return {
    score,
    grade,
    dimensions,
    advice: [
      avgTemp >= 25 || avgCo2 >= 1500
        ? '存在超阈指标，建议 24 小时内安排机械通风降温并复查。'
        : '当前指标总体平稳，按常规周期巡检即可。',
      '关注 CO₂ 变化趋势，若持续上升需复核霉变风险。',
      '保持仓房密闭，作业期间按规范佩戴防护用具。',
    ],
    risks: {
      mold: {
        score: moldScore,
        level: moldScore >= 75 ? 'high' : moldScore >= 55 ? 'medium' : 'low',
        factors: ['仓温偏高', '水分接近安全上限', 'CO₂ 上升趋势'],
      },
      pest: {
        score: pestRiskScore,
        level: pestRiskScore >= 55 ? 'medium' : 'low',
        factors: ['虫笼计数', '历史虫害记录'],
      },
    },
  };
}
export function mockOverview(): OverviewStats {
  const deviceTotal = DEVICES.length;
  const deviceOnline = DEVICES.filter((d) => d.status === 'online').length;
  const today = ALARMS.filter((a) => a.createdAt && a.createdAt.indexOf(fmt(NOW).slice(0, 10)) === 0);
  const byLevel = { normal: 0, watch: 0, danger: 0 };
  today.forEach((a) => {
    if (a.level === 'danger') byLevel.danger += 1;
    else if (a.level === 'watch') byLevel.watch += 1;
    else byLevel.normal += 1;
  });
  const totalQuantity = WAREHOUSE_SEEDS.reduce((acc, w) => acc + w.quantity, 0);
  const avgTemp = WAREHOUSE_SEEDS.reduce((acc, w) => acc + w.temperature, 0) / WAREHOUSE_SEEDS.length;
  return {
    zoneCount: ZONES.length,
    warehouseCount: WAREHOUSE_SEEDS.length,
    deviceTotal,
    deviceOnline,
    onlineRate: round((deviceOnline / deviceTotal) * 100, 1),
    todayAlarmTotal: byLevel.danger + byLevel.watch,
    todayAlarmByLevel: byLevel,
    stockQuantity: totalQuantity,
    stockUnit: 't',
    avgTemperature: round(avgTemp, 1),
    updatedAt: fmt(NOW),
  };
}

export function mockPatrols(status?: string): PatrolItem[] {
  const list = status ? PATROLS.filter((p) => p.status === status) : PATROLS;
  return list.map((p) => ({ ...p }));
}

export function mockPatrol(id: string): PatrolItem | null {
  const found = PATROLS.find((p) => p.id === id);
  return found ? { ...found } : null;
}

export function mockPatrolTemplates(): PatrolTemplate[] {
  return PATROL_TEMPLATES.map((t) => ({ point: t.point, items: [...t.items] }));
}

export function mockPatrolItems(id: string): PatrolRecord[] {
  const rows = PATROL_DETAIL_ITEMS[id] || [];
  return rows.map((r) => ({ ...r, images: r.images ? [...r.images] : [] }));
}

export function mockPatrolStart(id: string): PatrolItem | null {
  const found = PATROLS.find((p) => p.id === id);
  if (!found) return null;
  found.status = 'in_progress';
  found.startedAt = fmt(new Date());
  found.updatedAt = found.startedAt as string;
  return { ...found };
}

export function mockPatrolFinish(id: string, findings?: string, items?: PatrolRecord[]): PatrolItem | null {
  const found = PATROLS.find((p) => p.id === id);
  if (!found) return null;
  found.status = 'done';
  found.findings = findings || found.findings;
  found.startedAt = found.startedAt || fmt(new Date());
  found.finishedAt = fmt(new Date());
  found.updatedAt = found.finishedAt as string;
  if (items && items.length) PATROL_DETAIL_ITEMS[id] = items.map((r) => ({ ...r }));
  else if (!PATROL_DETAIL_ITEMS[id]) PATROL_DETAIL_ITEMS[id] = [];
  return { ...found };
}

export function mockPatrolReport(id: string, record: PatrolRecord): PatrolRecord {
  const rows = PATROL_DETAIL_ITEMS[id] || (PATROL_DETAIL_ITEMS[id] = []);
  rows.push({ ...record, images: record.images ? [...record.images] : [] });
  return { ...record };
}

export function mockWfInsts(query: { status?: string; keyword?: string }): WfInstView[] {
  const kw = (query.keyword || '').trim();
  return WF_INSTS.filter((w) => {
    if (query.status && w.status !== query.status) return false;
    if (kw && w.title.indexOf(kw) < 0) return false;
    return true;
  }).map((w) => ({ ...w }));
}

export function mockWfInst(id: string): WfInstView | null {
  const found = WF_INSTS.find((w) => w.id === id);
  return found ? { ...found } : null;
}

export function mockWfAction(id: string, action: 'approve' | 'reject', comment?: string): WfInstView | null {
  const found = WF_INSTS.find((w) => w.id === id);
  if (!found) return null;
  const node = (found.current && found.current[0]) || '审批';
  found.history = found.history || [];
  found.history.push({ at: fmt(new Date()), node, actor: '张保管', action, comment: comment || '' });
  found.done = [...(found.done || []), node];
  found.current = (found.current || []).slice(1);
  if (action === 'reject' || found.current.length === 0) {
    found.status = action === 'reject' ? 'rejected' : 'approved';
  }
  found.updatedAt = fmt(new Date());
  return { ...found };
}

/** 供分页封装复用 */
export function paginate<T>(list: T[], page = 1, pageSize = 10): PageResult<T> {
  const p = page < 1 ? 1 : page;
  const size = pageSize < 1 ? 10 : pageSize;
  const start = (p - 1) * size;
  return { list: list.slice(start, start + size), total: list.length, page: p, pageSize: size };
}

export const MOCK_USERS = USERS;