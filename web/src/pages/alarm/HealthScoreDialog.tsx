import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { HeartPulse } from 'lucide-react'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/framework/ui/card'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { cn } from '@/lib/utils'
import { useHealthScore, type AiInput, type HealthDimension, type HealthGrade, type HealthResult } from './api'

interface FormValues {
  temp: string
  moisture: string
  co2: string
  days: string
  pestCount: string
  humidity: string
}

const empty: FormValues = { temp: '', moisture: '', co2: '', days: '', pestCount: '', humidity: '' }

const NUMBER_RE = /^-?\d*\.?\d*$/

/** 等级 → 语义色：优=chart-2 / 良=chart-3 / 中=chart-4 / 差=destructive */
const GRADE_CLASS: Record<HealthGrade, string> = {
  excellent: 'border-chart-2/30 bg-chart-2/10 text-chart-2',
  good: 'border-chart-3/30 bg-chart-3/10 text-chart-3',
  fair: 'border-chart-4/30 bg-chart-4/10 text-chart-4',
  poor: 'border-destructive/30 bg-destructive/10 text-destructive',
}

function DimensionRow({ dim }: { dim: HealthDimension }) {
  const { t } = useTranslation()
  const width = Math.max(0, Math.min(100, dim.score))
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2 text-xs">
        <span className="text-foreground">{t(`alarm.health.dim.${dim.key}`)}</span>
        <span className="num text-muted-foreground">{dim.score}</span>
      </div>
      <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
        <div className="h-full rounded-full bg-primary" style={{ width: `${width}%` }} />
      </div>
      {dim.note ? <p className="text-xs text-muted-foreground">{dim.note}</p> : null}
    </div>
  )
}

function HealthResultView({ result }: { result: HealthResult }) {
  const { t } = useTranslation()
  return (
    <section className="mt-6 flex flex-col gap-4 rounded-lg border border-border bg-muted/40 p-4">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-sm font-medium text-foreground">{t('alarm.health.score')}</span>
        <span className="num text-3xl font-semibold text-foreground">{result.score}</span>
        <Badge variant="outline" className={cn(GRADE_CLASS[result.grade])}>
          {t(`alarm.health.grade.${result.grade}`)}
        </Badge>
      </div>
      <Card>
        <CardHeader className="p-4 pb-2">
          <CardTitle className="text-sm">{t('alarm.health.dimension')}</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-3 p-4 pt-0 md:grid-cols-2">
          {result.dimensions.map((dim) => (
            <DimensionRow key={dim.key} dim={dim} />
          ))}
        </CardContent>
      </Card>
      <Card>
        <CardHeader className="p-4 pb-2">
          <CardTitle className="text-sm">{t('alarm.health.advice')}</CardTitle>
        </CardHeader>
        <CardContent className="p-4 pt-0">
          <ul className="list-disc space-y-1 ps-4 text-xs text-muted-foreground">
            {result.advice.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </section>
  )
}

export interface HealthScoreDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function HealthScoreDialog({ open, onOpenChange }: HealthScoreDialogProps) {
  const { t } = useTranslation()
  const score = useHealthScore()
  const [result, setResult] = useState<HealthResult | null>(null)

  const schema = useMemo(() => {
    const required = (key: string) => z.string().trim().min(1, t(key)).regex(NUMBER_RE, t(key))
    return z.object({
      temp: required('alarm.ai.validation.tempRequired'),
      moisture: required('alarm.ai.validation.moistureRequired'),
      co2: required('alarm.ai.validation.co2Required'),
      days: required('alarm.ai.validation.daysRequired'),
      pestCount: required('alarm.ai.validation.pestCountRequired'),
      humidity: z.string().trim().regex(NUMBER_RE, t('alarm.ai.validation.humidityInvalid')),
    })
  }, [t])

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) {
      form.reset(empty)
      setResult(null)
    }
  }, [open, form])

  const onSubmit = form.handleSubmit(async (values) => {
    const body: AiInput = {
      temp: Number(values.temp),
      moisture: Number(values.moisture),
      co2: Number(values.co2),
      days: Number(values.days),
      pestCount: Number(values.pestCount),
      ...(values.humidity.trim() !== '' ? { humidity: Number(values.humidity) } : {}),
    }
    // 失败由 http 拦截器统一提示，这里只处理成功态
    const data = await score.mutateAsync(body).catch(() => null)
    if (data) setResult(data)
  })

  const formId = 'alarm-health-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('alarm.health.title')}
      description={t('alarm.health.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="submit" form={formId} disabled={score.isPending}>
            <HeartPulse aria-hidden="true" />
            {t('alarm.health.submit')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="temp"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.ai.field.temp')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="moisture"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.ai.field.moisture')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="co2"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.ai.field.co2')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="days"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.ai.field.days')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="pestCount"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.ai.field.pestCount')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="humidity"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.ai.field.humidity')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>

      {result ? (
        <HealthResultView result={result} />
      ) : (
        <p className="mt-4 text-xs text-muted-foreground">{t('alarm.health.empty')}</p>
      )}
    </ResponsiveDialog>
  )
}