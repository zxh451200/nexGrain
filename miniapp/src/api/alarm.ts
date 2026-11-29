/**
 * 报警接口（docs-biz/03-接口契约.md §3、§6）。
 *   GET  /alarms                列表（page/pageSize/keyword）
 *   GET  /alarms/:id            详情
 *   POST /alarms/:id/status     处置推进 body {status: acked|resolved}（+ 处置意见）
 *   POST /alarms/health-score   粮情健康综合评分（只读，aimodel.Input）
 * 注：契约中处置接口为 /alarms/:id/status（状态机 open→acked→resolved），
 *     没有 /alarms/:id/handle；处置意见随请求体一并提交。
 */
import { get, post, USE_MOCK } from './request';
import { mockAlarms, mockAlarm, mockAlarmHandle, mockHealthScore, mockFail, mockResponse, paginate } from './mock';
import type { AlarmHandlePayload, AlarmItem, HealthScore, HealthScoreInput, PageQuery, PageResult } from './types';

export interface AlarmQuery extends PageQuery {
  level?: string;
  status?: string;
}

/** 报警列表（按级别/状态/关键词筛选） */
export async function listAlarms(query: AlarmQuery = {}): Promise<PageResult<AlarmItem>> {
  const page = query.page || 1;
  const pageSize = query.pageSize || 20;
  if (USE_MOCK) {
    return mockResponse(paginate(mockAlarms({ level: query.level, status: query.status, keyword: query.keyword }), page, pageSize));
  }
  return get<PageResult<AlarmItem>>('/alarms', {
    page,
    pageSize,
    keyword: query.keyword,
    level: query.level,
    status: query.status,
  });
}

/** 报警详情 */
export async function getAlarm(id: string): Promise<AlarmItem | null> {
  if (USE_MOCK) {
    const found = mockAlarm(id);
    if (!found) return mockFail('报警不存在或已删除', 404);
    return mockResponse(found);
  }
  return get<AlarmItem>(`/alarms/${id}`);
}

/** 处置报警（open → acked → resolved） */
export async function handleAlarm(id: string, payload: AlarmHandlePayload): Promise<AlarmItem | null> {
  if (USE_MOCK) {
    const found = mockAlarmHandle(id, payload.status, payload.remark);
    if (!found) return mockFail('报警不存在或已删除', 404);
    return mockResponse(found);
  }
  return post<AlarmItem>(`/alarms/${id}/status`, payload as unknown as Record<string, unknown>);
}

/** 粮情健康评分（六维加权） */
export async function getHealthScore(input: HealthScoreInput = {}): Promise<HealthScore> {
  if (USE_MOCK) return mockResponse(mockHealthScore(input));
  return post<HealthScore>('/alarms/health-score', input as unknown as Record<string, unknown>);
}