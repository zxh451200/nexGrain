/** 巡仓任务状态对应的 Badge 变体（语义 token，不写死色值）。 */
export const STATUS_VARIANT: Record<string, 'info' | 'success' | 'warning' | 'secondary' | 'destructive'> = {
  pending: 'warning',
  in_progress: 'info',
  done: 'success',
}

/** 检查项结果对应的 Badge 变体。 */
export const RESULT_VARIANT: Record<string, 'info' | 'success' | 'warning' | 'secondary' | 'destructive'> = {
  normal: 'success',
  abnormal: 'destructive',
  na: 'secondary',
}
