import { useEffect, useState } from 'react'
import { Copy, Loader2, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { ScrollArea } from '@/framework/ui/scroll-area'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Separator } from '@/framework/ui/separator'
import { Skeleton } from '@/framework/ui/skeleton'
import { useReportAdvice, type QaAnswer, type ReportPeriod } from './api'

export interface GrainqaAdviceDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** 生成指定周期的粮情处置建议，结果可滚动查看并一键复制。 */
export function GrainqaAdviceDialog({ open, onOpenChange }: GrainqaAdviceDialogProps) {
  const { t } = useTranslation()
  const advice = useReportAdvice()
  const [period, setPeriod] = useState<ReportPeriod>('week')
  const [result, setResult] = useState<QaAnswer | null>(null)

  useEffect(() => {
    if (open) {
      setPeriod('week')
      setResult(null)
    }
  }, [open])

  const generate = async () => {
    // 失败由 http 拦截器统一提示，这里只处理成功态
    const data = await advice.mutateAsync(period).catch(() => null)
    if (data) setResult(data)
  }

  const copy = async () => {
    if (!result) return
    try {
      await navigator.clipboard.writeText(result.answer)
      toast.success(t('grainqa.advice.copied'))
    } catch {
      // 剪贴板不可用时静默处理
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('grainqa.advice.title')}
      description={t('grainqa.advice.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="button" disabled={advice.isPending} onClick={generate}>
            {advice.isPending ? (
              <Loader2 className="animate-spin" aria-hidden="true" />
            ) : (
              <Sparkles aria-hidden="true" />
            )}
            {advice.isPending ? t('grainqa.advice.generating') : t('grainqa.advice.generate')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-1.5">
          <label className="text-sm font-medium text-foreground" htmlFor="grainqa-advice-period">
            {t('grainqa.advice.period')}
          </label>
          <Select value={period} onValueChange={(v) => setPeriod(v as ReportPeriod)}>
            <SelectTrigger id="grainqa-advice-period" className="min-h-11 md:min-h-0 md:w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="week">{t('grainqa.advice.periodWeek')}</SelectItem>
              <SelectItem value="month">{t('grainqa.advice.periodMonth')}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        {advice.isPending ? (
          <div className="space-y-2 rounded-lg border border-border bg-muted/40 p-4">
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-5/6" />
          </div>
        ) : result ? (
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-sm font-medium text-foreground">{t('grainqa.advice.result')}</span>
              <Button type="button" variant="outline" size="sm" className="min-h-11 md:min-h-0" onClick={copy}>
                <Copy aria-hidden="true" />
                {t('grainqa.advice.copy')}
              </Button>
            </div>
            <ScrollArea className="max-h-72 rounded-lg border border-border bg-muted/40 p-4">
              <p className="whitespace-pre-wrap pe-3 text-sm leading-relaxed text-foreground">{result.answer}</p>
            </ScrollArea>
            {result.sources.length > 0 ? (
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs text-muted-foreground">{t('grainqa.qa.sources')}</span>
                {result.sources.map((src) => (
                  <Badge key={src} variant="secondary">
                    {src}
                  </Badge>
                ))}
              </div>
            ) : null}
            <Separator />
            <p className="num text-xs text-muted-foreground">{t('grainqa.qa.model', { model: result.model })}</p>
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">{t('grainqa.advice.empty')}</p>
        )}
      </div>
    </ResponsiveDialog>
  )
}