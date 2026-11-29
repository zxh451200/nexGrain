/**
 * 认证接口。真实路径以 core/auth/handler.go 为准：
 *   POST /auth/login    GET /auth/captcha    POST /auth/refresh
 *   POST /auth/logout   GET /auth/me         GET /auth/methods
 */
import { get, post, USE_MOCK } from './request';
import { mockCaptcha, mockLogin, mockFail, mockResponse } from './mock';
import type { LoginPayload, LoginResult, UserInfo } from './types';

/** GET /auth/captcha → { key, image }（60 秒有效、一次性） */
export function fetchCaptcha(): Promise<{ key: string; image: string }> {
  if (USE_MOCK) return mockResponse(mockCaptcha());
  return get<{ key: string; image: string }>('/auth/captcha');
}

/** POST /auth/login → { accessToken, refreshToken, user } */
export async function login(payload: LoginPayload): Promise<LoginResult> {
  if (USE_MOCK) {
    const res = mockLogin(payload.username, payload.password);
    if (!res) return mockFail('账号或密码错误', 400);
    return mockResponse(res);
  }
  return post<LoginResult>('/auth/login', payload as unknown as Record<string, unknown>);
}

/** GET /auth/me → 当前用户 */
export function fetchProfile(): Promise<UserInfo> {
  if (USE_MOCK) return mockResponse<UserInfo>(mockUserPlaceholder());
  return get<UserInfo>('/auth/me');
}

/** POST /auth/logout */
export async function logout(): Promise<void> {
  if (USE_MOCK) {
    await mockResponse(null);
    return;
  }
  await post<null>('/auth/logout');
}

/** mock 模式下 /auth/me 的兜底用户（真实登录后以 store 持久化的用户为准） */
function mockUserPlaceholder(): UserInfo {
  return {
    id: '1873000000000700100',
    username: 'keeper',
    nickname: '张保管',
    tenantId: '1873000000000000001',
    roles: ['保管员'],
  };
}