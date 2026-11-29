/**
 * 统一请求封装。
 *
 * - baseURL 指向 NexAdmin 主工程 /api/v1（移动端默认联调地址，可改）。
 * - token 从本地存储读取（登录后写入），放在 Authorization: Bearer 头。
 * - 统一响应 {code,data,message}：code === 0 视为成功，返回 data；否则抛出 message。
 * - 401：清理登录态并跳转登录页。
 * - USE_MOCK：默认 true，先跑通 mock；接入真实接口时改为 false。
 */
import type { ApiResponse } from './types';
import { TOKEN_KEY, getStorage, removeStorage, REFRESH_TOKEN_KEY, USER_KEY } from '@/utils/storage';

/** 主工程 API 根路径。生产/联调按部署域名替换（小程序需在后台配置 HTTPS 域名白名单）。 */
export const BASE_URL = 'http://localhost:8080/api/v1';

/** 是否使用本地 mock 数据 */
export const USE_MOCK = true;

/** 请求超时（毫秒） */
export const REQUEST_TIMEOUT = 15000;

type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE';

export interface RequestOptions {
  url: string;
  method?: HttpMethod;
  data?: Record<string, unknown>;
  header?: Record<string, string>;
  /** 失败时是否自动 toast（默认 true） */
  toast?: boolean;
}

function currentToken(): string {
  return getStorage<string>(TOKEN_KEY, '');
}

/** 退出登录并回到登录页（401 时调用） */
export function forceLogout(): void {
  removeStorage(TOKEN_KEY);
  removeStorage(REFRESH_TOKEN_KEY);
  removeStorage(USER_KEY);
  uni.reLaunch({ url: '/pages/login/login' });
}

function isAbsolute(url: string): boolean {
  return /^https?:\/\//.test(url);
}

/** 单次请求：解析统一响应 */
export function request<T>(options: RequestOptions): Promise<T> {
  const token = currentToken();
  const header: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.header || {}),
  };
  if (token) header.Authorization = `Bearer ${token}`;

  return new Promise<T>((resolve, reject) => {
    uni.request({
      url: isAbsolute(options.url) ? options.url : BASE_URL + options.url,
      method: options.method || 'GET',
      data: options.data,
      header,
      timeout: REQUEST_TIMEOUT,
      success: (res) => {
        const status = res.statusCode;
        const body = res.data as ApiResponse<T> | undefined;
        if (status === 401) {
          forceLogout();
          reject(new Error('登录已过期，请重新登录'));
          return;
        }
        if (status >= 200 && status < 300) {
          if (body && typeof body.code === 'number') {
            if (body.code === 0) {
              resolve(body.data);
              return;
            }
            reject(new Error(body.message || `请求失败(${body.code})`));
            return;
          }
          // 非标准包体：原样返回
          resolve(res.data as T);
          return;
        }
        reject(new Error((body && body.message) || `请求失败(${status})`));
      },
      fail: (err) => {
        const msg = (err && err.errMsg) || '网络异常，请检查网络后重试';
        reject(new Error(msg));
      },
    });
  });
}

/** 请求并捕获错误（可选 toast），失败返回 null */
export async function requestSafe<T>(options: RequestOptions): Promise<T | null> {
  try {
    return await request<T>(options);
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    if (options.toast !== false) uni.showToast({ title: msg, icon: 'none' });
    return null;
  }
}

export function get<T>(url: string, params?: Record<string, unknown>): Promise<T> {
  return request<T>({ url, method: 'GET', data: params });
}

export function post<T>(url: string, data?: Record<string, unknown>): Promise<T> {
  return request<T>({ url, method: 'POST', data });
}

export function put<T>(url: string, data?: Record<string, unknown>): Promise<T> {
  return request<T>({ url, method: 'PUT', data });
}

export function del<T>(url: string, data?: Record<string, unknown>): Promise<T> {
  return request<T>({ url, method: 'DELETE', data });
}