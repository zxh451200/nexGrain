/** 展示层格式化工具（不依赖任何第三方库）。 */

function pad2(n: number): string {
  return n < 10 ? `0${n}` : `${n}`;
}

/** 解析后端时间（RFC3339Nano / 2006-01-02 15:04:05 / 2006-01-02 等）。 */
export function parseTime(input?: string | number | null): Date | null {
  if (input === null || input === undefined || input === '') return null;
  if (typeof input === 'number') return new Date(input);
  const normalized = input.indexOf('T') < 0 ? input.replace(/-/g, '/') : input.replace(/\.\d+/, '').replace('Z', '');
  const d = new Date(normalized);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** 2026-10-18 09:30 */
export function formatDateTime(input?: string | number | null): string {
  const d = parseTime(input);
  if (!d) return '—';
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/** 2026-10-18 */
export function formatDate(input?: string | number | null): string {
  const d = parseTime(input);
  if (!d) return '—';
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

/** 09:30 */
export function formatTime(input?: string | number | null): string {
  const d = parseTime(input);
  if (!d) return '—';
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/** 相对时间：刚刚 / 5 分钟前 / 3 小时前 / 2 天前 / 日期 */
export function fromNow(input?: string | number | null): string {
  const d = parseTime(input);
  if (!d) return '—';
  const diff = Date.now() - d.getTime();
  if (diff < 60 * 1000) return '刚刚';
  if (diff < 60 * 60 * 1000) return `${Math.floor(diff / 60000)} 分钟前`;
  if (diff < 24 * 60 * 60 * 1000) return `${Math.floor(diff / 3600000)} 小时前`;
  if (diff < 7 * 24 * 60 * 60 * 1000) return `${Math.floor(diff / 86400000)} 天前`;
  return formatDate(input);
}

/** 是否与给定时间同一天 */
export function isSameDay(input?: string | number | null, ref: Date = new Date()): boolean {
  const d = parseTime(input);
  if (!d) return false;
  return d.getFullYear() === ref.getFullYear() && d.getMonth() === ref.getMonth() && d.getDate() === ref.getDate();
}

/** 数字保留小数；null/undefined 显示占位符 */
export function num(input?: number | null, digits = 1, placeholder = '—'): string {
  if (input === null || input === undefined || Number.isNaN(input)) return placeholder;
  return typeof input === 'number' ? input.toFixed(digits) : String(input);
}