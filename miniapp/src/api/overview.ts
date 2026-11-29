/**
 * 概览统计。
 * 真实路径（docs-biz/03-接口契约.md）：
 *   GET /reports/overview   后端 report 模块的只读聚合（仓房/设备/在线/今日报警分级/在库/平均粮温）
 * mock 模式下返回确定性汇总。
 */
import { get, USE_MOCK } from './request';
import { mockOverview, mockResponse } from './mock';
import type { OverviewApi, OverviewStats } from './types';

export async function getOverview(): Promise<OverviewStats> {
  if (USE_MOCK) return mockResponse(mockOverview());

  const o = await get<OverviewApi>('/reports/overview');
  const lv = o.alarmsByLevel || { low: 0, medium: 0, high: 0, critical: 0 };
  // 后端四档 low/medium/high/critical → 移动端三档 normal/watch/danger（high + critical 计为 danger）
  const byLevel = {
    normal: lv.low || 0,
    watch: lv.medium || 0,
    danger: (lv.high || 0) + (lv.critical || 0),
  };
  const deviceTotal = o.devices || 0;
  const deviceOnline = o.onlineDevices || 0;
  return {
    zoneCount: o.warehouses || 0,
    warehouseCount: o.warehouses || 0,
    deviceTotal,
    deviceOnline,
    onlineRate: deviceTotal ? Math.round((deviceOnline / deviceTotal) * 1000) / 10 : 0,
    todayAlarmTotal: o.alarmsToday || 0,
    todayAlarmByLevel: byLevel,
    stockQuantity: o.stockTotal || 0,
    stockUnit: 't',
    avgTemperature: o.avgGrainTemp == null ? 0 : o.avgGrainTemp,
    updatedAt: new Date().toISOString(),
  };
}