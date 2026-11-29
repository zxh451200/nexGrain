/**
 * 与主工程对齐的数据契约类型。
 * 口径来源：docs-biz/03-接口契约.md（统一响应 / 分页 / 各模块 Form+View）、
 * docs-biz/04-报警规则明细.md（报警 level / status）、patrol 模块契约（巡仓任务）。
 */

/** 统一响应：成功 code=0 */
export interface ApiResponse<T> {
  code: number;
  message: string;
  data: T;
  reason?: string;
}

/** 分页结果：data = { list, total, page, pageSize } */
export interface PageResult<T> {
  list: T[];
  total: number;
  page: number;
  pageSize: number;
}

export interface PageQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
}

/** 通用基础列：View = Form 字段 + id + createdAt + updatedAt */
export interface BaseView {
  id: string;
  createdAt?: string;
  updatedAt?: string;
}

/** base 库区 */
export interface ZoneItem extends BaseView {
  name: string;
  zone?: string;
  grainType?: string;
  capacity?: number;
  status?: string;
}

/** device 设备 */
export interface DeviceItem extends BaseView {
  name: string;
  kind?: string;
  model?: string;
  protocol?: string;
  location?: string;
  status?: string;
}

/** graincond 粮情记录：name/warehouse/metric/value/unit/collectedAt */
export interface GrainCondItem extends BaseView {
  name: string;
  warehouse: string;
  metric: string;
  value: number;
  unit: string;
  collectedAt?: string | null;
}

/** 仓房粮情摘要（由 grainconds 按 warehouse 聚合，移动端列表用） */
export interface WarehouseSummary {
  warehouse: string;
  name: string;
  zone?: string;
  grainType?: string;
  quantity?: number;
  quantityUnit?: string;
  /** 仓均粮温 ℃ */
  temperature?: number | null;
  /** 仓湿 % */
  humidity?: number | null;
  /** CO₂ ppm */
  co2?: number | null;
  /** 水分 % */
  moisture?: number | null;
  /** 综合状态：normal | watch | danger */
  status: string;
  /** 最近采集时间 */
  collectedAt?: string | null;
}

/** 24h 趋势点 */
export interface TrendPoint {
  /** HH:mm 或 ISO 时间 */
  at: string;
  value: number;
}

export interface TrendSeries {
  metric: string;
  unit: string;
  points: TrendPoint[];
  min: number;
  max: number;
  avg: number;
}

/** 仓房粮情详情 */
export interface GrainDetail {
  summary: WarehouseSummary;
  items: GrainCondItem[];
  series: TrendSeries[];
}

/** alarm 报警记录 */
export interface AlarmItem extends BaseView {
  ruleName: string;
  level: string; // normal | watch | danger
  metric?: string;
  threshold?: number;
  status: string; // open | acked | resolved
  warehouse?: string;
  value?: number;
  unit?: string;
  /** 处置留痕（详情页展示） */
  handledBy?: string;
  handledAt?: string | null;
  remark?: string;
}

export interface AlarmHandlePayload {
  /** open → acked → resolved */
  status: 'open' | 'acked' | 'resolved';
  remark?: string;
}

/** 健康评分（POST /alarms/health-score） */
export interface Risk {
  score: number; // 0-100
  level: string; // low | medium | high | critical
  factors: string[];
}

export interface HealthDimension {
  key: string;
  label: string;
  score: number;
  weight?: number;
}

export interface HealthScore {
  score: number;
  grade: string; // excellent | good | fair | poor
  dimensions: HealthDimension[];
  advice: string[];
  risks: { mold: Risk; pest: Risk };
}

export interface HealthScoreInput {
  temp?: number;
  moisture?: number;
  co2?: number;
  days?: number;
  pestCount?: number;
  humidity?: number;
}

/** patrol 巡仓任务（与后端 patrol 模块契约对齐） */
export interface PatrolItem extends BaseView {
  warehouse: string;
  route?: string;
  assignee?: string;
  status: string; // pending | in_progress | done
  scheduledAt?: string | null;
  startedAt?: string | null;
  finishedAt?: string | null;
  findings?: string;
}

export interface PatrolTemplate {
  point: string;
  items: string[];
}

export interface PatrolRecord {
  point: string;
  item: string;
  result: string; // normal | abnormal
  remark?: string;
  images?: string[];
}

export interface PatrolFinishPayload {
  findings?: string;
  items?: PatrolRecord[];
}

/** wf-insts 审批实例（BPMN，docs-biz/03 §7） */
export interface WfHistoryItem {
  at?: string;
  node?: string;
  actor?: string;
  action?: string;
  comment?: string;
}

export interface WfInstView extends BaseView {
  defId?: string;
  defKey?: string;
  title: string;
  bizType?: string;
  businessKey?: string;
  status: string; // running | approved | rejected
  current?: string[];
  done?: string[];
  vars?: Record<string, unknown>;
  votes?: Record<string, Record<string, string>>;
  history?: WfHistoryItem[];
}

/** 概览统计（由多个列表接口聚合，移动端首页用） */
export interface OverviewStats {
  zoneCount: number;
  warehouseCount: number;
  deviceTotal: number;
  deviceOnline: number;
  onlineRate: number;
  todayAlarmTotal: number;
  todayAlarmByLevel: { normal: number; watch: number; danger: number };
  stockQuantity: number;
  stockUnit: string;
  avgTemperature: number;
  updatedAt: string;
}

/** GET /reports/overview 返回（后端 report 模块的只读聚合） */
export interface OverviewApi {
  warehouses: number;
  devices: number;
  onlineDevices: number;
  alarmsToday: number;
  alarmsByLevel: { low: number; medium: number; high: number; critical: number };
  stockTotal: number;
  avgGrainTemp: number | null;
}

/** GET /grainconds/series 返回（后端 graincond 模块的历史序列） */
export interface SeriesPointApi {
  at: string;
  value: number;
}

export interface SeriesGroupApi {
  metric: string;
  unit: string;
  points: SeriesPointApi[];
}

export interface SeriesApi {
  start: string;
  end: string;
  series: SeriesGroupApi[];
}

/** 用户（core/auth User） */
export interface UserInfo {
  id: string;
  username: string;
  nickname: string;
  avatar?: string;
  tenantId?: string;
  roles: string[];
  perms?: string[];
}

export interface LoginPayload {
  type?: 'password' | 'phone';
  username: string;
  password: string;
  captcha?: string;
  captchaKey?: string;
}

/** POST /auth/login → Pair(accessToken/refreshToken) + user */
export interface LoginResult {
  accessToken: string;
  refreshToken: string;
  user: UserInfo;
}
