/**
 * 本地存储封装（登录态持久化）。统一 key 前缀，避免与其它客户端冲突。
 */
export const TOKEN_KEY = 'nexgrain_access_token';
export const REFRESH_TOKEN_KEY = 'nexgrain_refresh_token';
export const USER_KEY = 'nexgrain_user';

export function getStorage<T>(key: string, fallback: T): T {
  try {
    const raw = uni.getStorageSync(key);
    if (raw === '' || raw === null || raw === undefined) return fallback;
    return raw as T;
  } catch (e) {
    return fallback;
  }
}

export function setStorage(key: string, value: unknown): void {
  try {
    uni.setStorageSync(key, value);
  } catch (e) {
    console.warn('[storage] set failed', key, e);
  }
}

export function removeStorage(key: string): void {
  try {
    uni.removeStorageSync(key);
  } catch (e) {
    console.warn('[storage] remove failed', key, e);
  }
}