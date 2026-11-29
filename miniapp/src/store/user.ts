/**
 * 极简登录态（reactive + storage 持久化，不引入 pinia）。
 * token 写入本地存储后由 api/request.ts 统一注入 Authorization 头。
 */
import { reactive } from 'vue';
import { fetchProfile, login as apiLogin, logout as apiLogout } from '@/api/auth';
import { REFRESH_TOKEN_KEY, TOKEN_KEY, USER_KEY, getStorage, removeStorage, setStorage } from '@/utils/storage';
import type { LoginPayload, LoginResult, UserInfo } from '@/api/types';

interface UserState {
  token: string;
  user: UserInfo | null;
}

const state = reactive<UserState>({
  token: getStorage<string>(TOKEN_KEY, ''),
  user: getStorage<UserInfo | null>(USER_KEY, null),
});

function persist(result: LoginResult): void {
  state.token = result.accessToken;
  state.user = result.user;
  setStorage(TOKEN_KEY, result.accessToken);
  setStorage(REFRESH_TOKEN_KEY, result.refreshToken);
  setStorage(USER_KEY, result.user);
}

export function isLoggedIn(): boolean {
  return !!state.token;
}

export function currentUser(): UserInfo | null {
  return state.user;
}

export function displayName(): string {
  if (!state.user) return '未登录';
  return state.user.nickname || state.user.username;
}

export function roleText(): string {
  if (!state.user || !state.user.roles || !state.user.roles.length) return '—';
  return state.user.roles.join(' / ');
}

/** 权限判断（'*' 表示全部；前缀通配如 user:*） */
export function hasPerm(code: string): boolean {
  const perms = (state.user && state.user.perms) || [];
  if (!perms.length) return true; // 无 perms 字段时不做前端拦截（由后端鉴权）
  for (let i = 0; i < perms.length; i += 1) {
    const p = perms[i];
    if (p === '*' || p === code) return true;
    if (p.endsWith(':*') && code.indexOf(p.slice(0, -1)) === 0) return true;
  }
  return false;
}

export async function login(payload: LoginPayload): Promise<void> {
  const result = await apiLogin(payload);
  persist(result);
}

/** 切换账号（mock 演示：用另一个内置账号重新登录） */
export async function switchAccount(username: string, password: string): Promise<void> {
  const result = await apiLogin({ username, password });
  persist(result);
}

export async function refreshProfile(): Promise<void> {
  if (!state.token) return;
  const user = await fetchProfile();
  if (user) {
    state.user = user;
    setStorage(USER_KEY, user);
  }
}

export async function logout(): Promise<void> {
  try {
    await apiLogout();
  } catch (e) {
    console.warn('[user] logout api failed', e);
  }
  clear();
}

export function clear(): void {
  state.token = '';
  state.user = null;
  removeStorage(TOKEN_KEY);
  removeStorage(REFRESH_TOKEN_KEY);
  removeStorage(USER_KEY);
}

export function useUserStore() {
  return {
    state,
    isLoggedIn,
    currentUser,
    displayName,
    roleText,
    hasPerm,
    login,
    switchAccount,
    refreshProfile,
    logout,
    clear,
  };
}