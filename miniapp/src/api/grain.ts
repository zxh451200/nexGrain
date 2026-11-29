/**
 * 粮情接口。
 * 真实路径（docs-biz/03-接口契约.md）：
 *   GET  /grainconds            列表（page/pageSize/keyword）
 *   GET  /grainconds/:id        详情
 *   POST /grainconds/ingest     触发一次采集（模拟器落库）
 * 说明：移动端「仓房」视图由 /grainconds 按 warehouse 聚合得到；
 *       近 24h 趋势主工程暂无历史序列接口（缺口），真实模式下由本地 mock 兜底。
 */
import { get, post, USE_MOCK } from './request';
import { mockGrainDetail, mockResponse, mockWarehouseSummaries, paginate } from './mock';
import type { GrainCondItem, GrainDetail, PageQuery, PageResult, SeriesApi, TrendSeries, WarehouseSummary } from './types';

const METRIC_ORDER = ['temperature', 'humidity', 'co2', 'moisture'];
const METRIC_UNITS: Record<string, string> = { temperature: '℃', humidity: '%', co2: 'ppm', moisture: '%' };

/** ISO 时间 → HH:mm（趋势横轴标签，与 mock 同风格） */
function hhmm(iso: string): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return iso;
  const p = (n: number) => String(n).padStart(2, '0');
  return `${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** 把 /grainconds 的扁平记录按仓房聚合为移动端摘要 */
function aggregate(rows: GrainCondItem[]): WarehouseSummary[] {
  const map: Record<string, WarehouseSummary> = {};
  rows.forEach((row) => {
    const key = row.warehouse || '未分配';
    if (!map[key]) {
      map[key] = { warehouse: key, name: key, status: 'normal', collectedAt: row.collectedAt || null };
    }
    const item = map[key];
    if (row.metric === 'temperature') item.temperature = row.value;
    else if (row.metric === 'humidity') item.humidity = row.value;
    else if (row.metric === 'co2') item.co2 = row.value;
    else if (row.metric === 'moisture') item.moisture = row.value;
    if (row.collectedAt && (!item.collectedAt || row.collectedAt > item.collectedAt)) item.collectedAt = row.collectedAt;
  });
  return Object.keys(map).map((k) => map[k]);
}

/** 仓房列表（搜索：仓房/库区/粮种） */
export async function listWarehouses(params: PageQuery = {}): Promise<PageResult<WarehouseSummary>> {
  const page = params.page || 1;
  const pageSize = params.pageSize || 20;
  if (USE_MOCK) {
    return mockResponse(paginate(mockWarehouseSummaries(params.keyword), page, pageSize));
  }
  const res = await get<PageResult<GrainCondItem>>('/grainconds', {
    keyword: params.keyword,
    page: 1,
    pageSize: 200,
  });
  const summaries = aggregate(res.list || []);
  const filtered = params.keyword
    ? summaries.filter((s) => s.warehouse.indexOf(params.keyword as string) >= 0)
    : summaries;
  return paginate(filtered, page, pageSize);
}

/** 粮情明细分页（原始记录） */
export async function listGrainConds(params: PageQuery = {}): Promise<PageResult<GrainCondItem>> {
  if (USE_MOCK) {
    const detail = mockGrainDetail('1号仓');
    return mockResponse(paginate(detail ? detail.items : [], params.page || 1, params.pageSize || 10));
  }
  return get<PageResult<GrainCondItem>>('/grainconds', {
    keyword: params.keyword,
    page: params.page || 1,
    pageSize: params.pageSize || 10,
  });
}

/** 仓房粮情详情：指标卡 + 近 24h 趋势 */
export async function getWarehouseDetail(warehouse: string): Promise<GrainDetail | null> {
  if (USE_MOCK) {
    const detail = mockGrainDetail(warehouse);
    if (!detail) return mockResponse(null);
    return mockResponse(detail);
  }
  const res = await get<PageResult<GrainCondItem>>('/grainconds', { keyword: warehouse, page: 1, pageSize: 200 });
  const items = (res.list || []).filter((r) => r.warehouse === warehouse);
  if (!items.length) return null;
  const summary = aggregate(items)[0];
  // 近 24h 趋势走历史序列接口（后端 graincond 模块，只读）；min/max/avg 由前端按点计算。
  const from = new Date(Date.now() - 24 * 3600 * 1000).toISOString();
  const seriesRes = await get<SeriesApi>('/grainconds/series', { warehouse, from, limit: 1000 });
  const order = (m: string) => {
    const i = METRIC_ORDER.indexOf(m);
    return i < 0 ? METRIC_ORDER.length : i;
  };
  const series: TrendSeries[] = (seriesRes.series || [])
    .slice()
    .sort((a, b) => order(a.metric) - order(b.metric))
    .map((g) => {
      const values = (g.points || []).map((p) => p.value);
      const sum = values.reduce((acc, v) => acc + v, 0);
      return {
        metric: g.metric,
        unit: g.unit || METRIC_UNITS[g.metric] || '',
        points: (g.points || []).map((p) => ({ at: hhmm(p.at), value: p.value })),
        min: values.length ? Math.min(...values) : 0,
        max: values.length ? Math.max(...values) : 0,
        avg: values.length ? Math.round((sum / values.length) * 100) / 100 : 0,
      };
    });
  return { summary, items, series };
}

/** POST /grainconds/ingest —— 触发一次采集（用于联调/演示） */
export function ingest(): Promise<{ source: string; collected: number }> {
  if (USE_MOCK) return mockResponse({ source: 'simulator', collected: 4 });
  return post<{ source: string; collected: number }>('/grainconds/ingest');
}
