import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { Play } from 'lucide-react'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useRuleDryRun, type RuleCondition, type RuleDryRunInput, type RuleDryRunResult } from './api'

interface FormValues {
  rule: string
  readings: string
}

const RULE_EXAMPLE = '{"logic":"and","conditions":[{"metric":"temp","op":"gt","value":25}],"level":"high"}'
const READINGS_EXAMPLE = '{"temp":28.5}'

const empty: FormValues = { rule: RULE_EXAMPLE, readings: READINGS_EXAMPLE }

/** 解析 JSON 对象，非对象或解析失败返回 null。 */
function parseObject(input: string): Record<string, unknown> | null {
  try {
    const parsed = JSON.parse(input) as unknown
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : null
  } catch {
    return null
  }
}

export interface RuleDryRunDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function RuleDryRunDialog({ open, onOpenChange }: RuleDryRunDialogProps) {
  const { t } = useTranslation()
  const dryRun = useRuleDryRun()
  const [result, setResult] = useState<RuleDryRunResult | null>(null)

  const schema = useMemo(
    () =>
      z
        .object({
          rule: z.string().trim().min(1, t('alarm.dryRun.validation.ruleRequired')),
          readings: z.string().trim().min(1, t('alarm.dryRun.validation.readingsRequired')),
        })
        .superRefine((values, ctx) => {
          const rule = parseObject(values.rule)
          if (!rule || !Array.isArray(rule.conditions)) {
            ctx.addIssue({ code: 'custom', path: ['rule'], message: t('alarm.dryRun.validation.ruleInvalid') })
          }
          if (!parseObject(values.readings)) {
            ctx.addIssue({ code: 'custom', path: ['readings'], message: t('alarm.dryRun.validation.readingsInvalid') })
          }
        }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) {
      form.reset(empty)
      setResult(null)
    }
  }, [open, form])

  const onSubmit = form.handleSubmit(async (values) => {
    const rule = parseObject(values.rule) ?? {}
    const readings = (parseObject(values.readings) ?? {}) as Record<string, number>
    const body: RuleDryRunInput = {
      logic: rule.logic === 'or' ? 'or' : 'and',
      conditions: Array.isArray(rule.conditions) ? (rule.conditions as RuleCondition[]) : [],
      level: typeof rule.level === 'string' ? rule.level : '',
      readings,
    }
    // 失败由 http 拦截器统一提示，这里只处理成功态
    const data = await dryRun.mutateAsync(body).catch(() => null)
    if (data) setResult(data)
  })

  const formId = 'alarm-dry-run-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('alarm.dryRun.title')}
      description={t('alarm.dryRun.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="submit" form={formId} disabled={dryRun.isPending}>
            <Play aria-hidden="true" />
            {t('alarm.dryRun.submit')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={1}>
            <FormField
              control={form.control}
              name="rule"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.dryRun.field.rule')}</FormLabel>
                  <FormControl>
                    <Textarea
                      {...field}
                      value={field.value as string}
                      spellCheck={false}
                      className="min-h-[120px] font-mono"
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="readings"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.dryRun.field.readings')}</FormLabel>
                  <FormControl>
                    <Textarea
                      {...field}
                      value={field.value as string}
                      spellCheck={false}
                      className="min-h-[100px] font-mono"
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>

      {result ? (
        <section className="mt-6 flex flex-col gap-2 rounded-lg border border-border bg-muted/40 p-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-medium text-foreground">{t('alarm.dryRun.result.matched')}</span>
            <Badge variant={result.matched ? 'success' : 'secondary'}>
              {result.matched ? t('alarm.dryRun.result.hit') : t('alarm.dryRun.result.miss')}
            </Badge>
            <span className="text-sm text-muted-foreground">{t('alarm.dryRun.result.level')}</span>
            <Badge variant="outline" className="num">
              {result.level || '-'}
            </Badge>
          </div>
          <p className="text-sm text-muted-foreground">{result.reason}</p>
        </section>
      ) : null}
    </ResponsiveDialog>
  )
}
