/**
 * 业务码 → 中文标签 / 语义色类名 映射。
 * 码值口径来自 docs-biz/04-报警规则明细.md（level：normal|watch|danger；status：open|acked|resolved）。
 */

export interface MetricMeta {
  label: string;
  unit: string;
}

/** 测点类型（docs-biz/05 点表模板 §3 metric 枚举） */
export const METRIC_META: Record<string, MetricMeta> = {
  temperature: { label: '粮温', unit: '℃' },
  humidity: { label: '仓湿', unit: '%' },
  moisture: { label: '水分', unit: '%' },
  co2: { label: 'CO₂', unit: 'ppm' },
  o2: { label: 'O₂', unit: '%' },
  n2: { label: 'N₂', unit: '%' },
  ph3: { label: 'PH₃', unit: 'ppm' },
  pest_count: { label: '虫口', unit: '个' },
  online_rate: { label: '在线率', unit: '%' },
};

export function metricLabel(metric?: string | null): string {
  if (!metric) return '—';
  return METRIC_META[metric] ? METRIC_META[metric].label : metric;
}

export function metricUnit(metric?: string | null, fallback = ''): string {
  if (!metric) return fallback;
  return METRIC_META[metric] ? METRIC_META[metric].unit : fallback;
}

export const ALARM_LEVELS = ['normal', 'watch', 'danger'] as const;
export type AlarmLevel = (typeof ALARM_LEVELS)[number];

export const ALARM_LEVEL_LABELS: Record<string, string> = {
  normal: '正常',
  watch: '关注',
  danger: '危险',
};

export const ALARM_STATUS_LABELS: Record<string, string> = {
  open: '待处置',
  acked: '处置中',
  resolved: '已归档',
};

export const GRAIN_STATUS_LABELS: Record<string, string> = {
  normal: '正常',
  watch: '关注',
  danger: '危险',
};

export const PATROL_STATUS_LABELS: Record<string, string> = {
  pending: '待执行',
  in_progress: '进行中',
  done: '已完成',
};

export const WF_STATUS_LABELS: Record<string, string> = {
  running: '审批中',
  approved: '已通过',
  rejected: '已驳回',
};

export const HEALTH_GRADE_LABELS: Record<string, string> = {
  excellent: '优',
  good: '良',
  fair: '中',
  poor: '差',
};

/** 检查项结果 */
export const PATROL_RESULT_LABELS: Record<string, string> = {
  normal: '正常',
  abnormal: '异常',
};

export function labelOf(map: Record<string, string>, code?: string | null, fallback = '—'): string {
  if (!code) return fallback;
  return map[code] || code;
}

/** 业务状态 → 语义标签类名（配合 App.vue 的 .tag--* 使用，不写死色值） */
export function tagClass(code?: string | null): string {
  switch (code) {
    case 'normal':
    case 'excellent':
    case 'good':
    case 'resolved':
    case 'done':
    case 'approved':
    case 'success':
      return 'tag tag--success';
    case 'watch':
    case 'fair':
    case 'pending':
    case 'open':
    case 'warning':
      return 'tag tag--warning';
    case 'danger':
    case 'poor':
    case 'in_progress':
    case 'running':
    case 'rejected':
      return 'tag tag--danger';
    case 'acked':
    case 'info':
      return 'tag tag--info';
    default:
      return 'tag tag--neutral';
  }
}

/** 健康分 → 等级色（同一套语义 token） */
export function healthColorVar(grade?: string | null): string {
  switch (grade) {
    case 'excellent':
    case 'good':
      return 'var(--color-success)';
    case 'fair':
      return 'var(--color-warning)';
    case 'poor':
      return 'var(--color-danger)';
    default:
      return 'var(--color-primary)';
  }
}