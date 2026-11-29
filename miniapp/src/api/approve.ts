/**
 * 审批待办接口（BPMN，docs-biz/03-接口契约.md §7）。
 *   GET  /wf-insts                 实例列表（keyword/status/page/pageSize）
 *   GET  /wf-insts/:id             实例详情
 *   POST /wf-insts/:id/approve     通过 body {comment}
 *   POST /wf-insts/:id/reject      驳回 body {comment}
 */
import { get, post, USE_MOCK } from './request';
import { mockFail, mockResponse, mockWfAction, mockWfInst, mockWfInsts, paginate } from './mock';
import type { PageResult, WfInstView } from './types';

export interface ApproveQuery {
  status?: string;
  keyword?: string;
  page?: number;
  pageSize?: number;
}

/** 审批实例列表 */
export async function listInsts(query: ApproveQuery = {}): Promise<PageResult<WfInstView>> {
  const page = query.page || 1;
  const pageSize = query.pageSize || 20;
  if (USE_MOCK) {
    return mockResponse(paginate(mockWfInsts({ status: query.status, keyword: query.keyword }), page, pageSize));
  }
  return get<PageResult<WfInstView>>('/wf-insts', {
    status: query.status,
    keyword: query.keyword,
    page,
    pageSize,
  });
}

export async function getInst(id: string): Promise<WfInstView | null> {
  if (USE_MOCK) {
    const found = mockWfInst(id);
    if (!found) return mockFail('审批实例不存在', 404);
    return mockResponse(found);
  }
  return get<WfInstView>(`/wf-insts/${id}`);
}

/** 通过 */
export async function approveInst(id: string, comment?: string): Promise<WfInstView | null> {
  if (USE_MOCK) {
    const found = mockWfAction(id, 'approve', comment);
    if (!found) return mockFail('审批实例不存在', 404);
    return mockResponse(found);
  }
  return post<WfInstView>(`/wf-insts/${id}/approve`, { comment: comment || '' });
}

/** 驳回 */
export async function rejectInst(id: string, comment?: string): Promise<WfInstView | null> {
  if (USE_MOCK) {
    const found = mockWfAction(id, 'reject', comment);
    if (!found) return mockFail('审批实例不存在', 404);
    return mockResponse(found);
  }
  return post<WfInstView>(`/wf-insts/${id}/reject`, { comment: comment || '' });
}