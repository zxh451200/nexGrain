import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { Sparkles } from 'lucide-react'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/framework/ui/card'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useAIRisk, type AiInput, type AiResult, type RiskAssessment } from './api'
import { RiskLevelBadge } from './RiskLevelBadge'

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

function RiskCard({ title, risk }: { title: string; risk: RiskAssessment }) {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-2 space-y-0 p-4">
        <CardTitle className="text-sm">{title}</CardTitle>
        <RiskLevelBadge level={risk.level} label={t(`alarm.level.${risk.level}`)} />
      </CardHeader>
      <CardContent className="space-y-2 p-4 pt-0">
        <p className="num text-2xl font-semibold text-foreground">{risk.score}</p>
        {risk.factors.length > 0 ? (
          <ul className="list-disc space-y-1 ps-4 text-xs text-muted-foreground">
            {risk.factors.map((factor) => (
              <li key={factor}>{factor}</li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-muted-foreground">{t('alarm.ai.noFactors')}</p>
        )}
      </CardContent>
    </Card>
  )
}

function AiResultView({ result }: { result: AiResult }) {
  const { t } = useTranslation()
  return (
    <section className="mt-6 flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-4">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm font-medium text-foreground">{t('alarm.ai.overall')}</span>
        <RiskLevelBadge level={result.level} label={t(`alarm.level.${result.level}`)} />
      </div>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <RiskCard title={t('alarm.ai.mold')} risk={result.mold} />
        <RiskCard title={t('alarm.ai.pest')} risk={result.pest} />
      </div>
    </section>
  )
}

export interface AiEvaluateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function AiEvaluateDialog({ open, onOpenChange }: AiEvaluateDialogProps) {
  const { t } = useTranslation()
  const ai = useAIRisk()
  const [result, setResult] = useState<AiResult | null>(null)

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
    const data = await ai.mutateAsync(body).catch(() => null)
    if (data) setResult(data)
  })

  const formId = 'alarm-ai-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('alarm.ai.title')}
      description={t('alarm.ai.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="submit" form={formId} disabled={ai.isPending}>
            <Sparkles aria-hidden="true" />
            {t('alarm.ai.submit')}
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

      {result ? <AiResultView result={result} /> : null}
    </ResponsiveDialog>
  )
}
