/**
 * 巡仓任务接口（与后端 patrol 模块契约对齐）。
 *   GET    /patrols                     分页列表
 *   GET    /patrols/:id                 详情
 *   POST   /patrols                     新建
 *   PUT    /patrols/:id                 更新
 *   DELETE /patrols/:id                 删除
 *   GET    /patrols/templates           内置检查项模板 [{point, items:[]}]
 *   GET    /patrols/:id/items           明细
 *   POST   /patrols/:id/start           置为进行中
 *   POST   /patrols/:id/finish          完成 body {findings?, items?}
 *   POST   /patrols/:id/report          异常上报 body {point,item,result,remark?,images?}
 */
import { get, post, put, del, USE_MOCK } from './request';
import {
  mockFail,
  mockPatrol,
  mockPatrolFinish,
  mockPatrolItems,
  mockPatrolReport,
  mockPatrolStart,
  mockPatrolTemplates,
  mockPatrols,
  mockResponse,
  paginate,
} from './mock';
import type { PageResult, PatrolFinishPayload, PatrolItem, PatrolRecord, PatrolTemplate } from './types';

export interface PatrolQuery {
  status?: string;
  keyword?: string;
  page?: number;
  pageSize?: number;
}

/** 巡仓任务列表（三态：pending | in_progress | done） */
export async function listPatrols(query: PatrolQuery = {}): Promise<PageResult<PatrolItem>> {
  const page = query.page || 1;
  const pageSize = query.pageSize || 20;
  if (USE_MOCK) {
    const kw = (query.keyword || '').trim();
    const list = mockPatrols(query.status).filter((p) => !kw || p.warehouse.indexOf(kw) >= 0 || (p.route || '').indexOf(kw) >= 0);
    return mockResponse(paginate(list, page, pageSize));
  }
  return get<PageResult<PatrolItem>>('/patrols', {
    status: query.status,
    keyword: query.keyword,
    page,
    pageSize,
  });
}

export async function getPatrol(id: string): Promise<PatrolItem | null> {
  if (USE_MOCK) {
    const found = mockPatrol(id);
    if (!found) return mockFail('巡仓任务不存在或已删除', 404);
    return mockResponse(found);
  }
  return get<PatrolItem>(`/patrols/${id}`);
}

export async function createPatrol(body: Partial<PatrolItem>): Promise<PatrolItem> {
  if (USE_MOCK) {
    return mockResponse({
      id: String(Date.now()),
      warehouse: body.warehouse || '未指定仓房',
      route: body.route,
      assignee: body.assignee,
      status: 'pending',
      scheduledAt: body.scheduledAt || null,
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    } as PatrolItem);
  }
  return post<PatrolItem>('/patrols', body as unknown as Record<string, unknown>);
}

export async function updatePatrol(id: string, body: Partial<PatrolItem>): Promise<PatrolItem> {
  if (USE_MOCK) {
    const found = mockPatrol(id);
    if (!found) return mockFail('巡仓任务不存在或已删除', 404);
    return mockResponse({ ...found, ...body } as PatrolItem);
  }
  return put<PatrolItem>(`/patrols/${id}`, body as unknown as Record<string, unknown>);
}

export async function removePatrol(id: string): Promise<null> {
  if (USE_MOCK) return mockResponse(null);
  return del<null>(`/patrols/${id}`);
}

/** 内置检查项模板 */
export async function getPatrolTemplates(): Promise<PatrolTemplate[]> {
  if (USE_MOCK) return mockResponse(mockPatrolTemplates());
  return get<PatrolTemplate[]>('/patrols/templates');
}

/** 任务明细（已登记的检查项记录） */
export async function getPatrolItems(id: string): Promise<PatrolRecord[]> {
  if (USE_MOCK) return mockResponse(mockPatrolItems(id));
  return get<PatrolRecord[]>(`/patrols/${id}/items`);
}

/** 开始执行 → 置为进行中 */
export async function startPatrol(id: string): Promise<PatrolItem | null> {
  if (USE_MOCK) {
    const found = mockPatrolStart(id);
    if (!found) return mockFail('巡仓任务不存在或已删除', 404);
    return mockResponse(found);
  }
  return post<PatrolItem>(`/patrols/${id}/start`);
}

/** 完成巡仓（可携带检查项结果与发现） */
export async function finishPatrol(id: string, payload: PatrolFinishPayload = {}): Promise<PatrolItem | null> {
  if (USE_MOCK) {
    const found = mockPatrolFinish(id, payload.findings, payload.items);
    if (!found) return mockFail('巡仓任务不存在或已删除', 404);
    return mockResponse(found);
  }
  return post<PatrolItem>(`/patrols/${id}/finish`, payload as unknown as Record<string, unknown>);
}

/** 异常上报（单条检查项） */
export async function reportPatrol(id: string, record: PatrolRecord): Promise<PatrolRecord> {
  if (USE_MOCK) return mockResponse(mockPatrolReport(id, record));
  return post<PatrolRecord>(`/patrols/${id}/report`, record as unknown as Record<string, unknown>);
}