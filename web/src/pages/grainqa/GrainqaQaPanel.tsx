import { useState } from 'react'
import { FileText, Loader2, Send, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Can } from '@/framework/auth/Can'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/framework/ui/card'
import { Separator } from '@/framework/ui/separator'
import { Skeleton } from '@/framework/ui/skeleton'
import { Textarea } from '@/framework/ui/textarea'
import { useAskGrainqa, useGrainqaStatus, type QaAnswer } from './api'
import { GrainqaAdviceDialog } from './GrainqaAdviceDialog'

const MAX_LEN = 200

/** 快捷问题：点击即填入并直接提问。 */
const QUICK_KEYS = ['grainqa.quick.temp', 'grainqa.quick.alarm', 'grainqa.quick.week'] as const

function QaAnswerView({ answer }: { answer: QaAnswer }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-4">
      <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">{answer.answer}</p>
      {answer.sources.length > 0 ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">{t('grainqa.qa.sources')}</span>
          {answer.sources.map((src) => (
            <Badge key={src} variant="secondary">
              {src}
            </Badge>
          ))}
        </div>
      ) : null}
      <Separator />
      <p className="num text-xs text-muted-foreground">{t('grainqa.qa.model', { model: answer.model })}</p>
    </div>
  )
}

/** 顶部粮情问答区：提问、快捷提问、答案展示，并承载「生成处置建议」入口。 */
export function GrainqaQaPanel() {
  const { t } = useTranslation()
  const status = useGrainqaStatus()
  const aiDisabled = status.data?.enabled === false
  const ask = useAskGrainqa()
  const [question, setQuestion] = useState('')
  const [adviceOpen, setAdviceOpen] = useState(false)
  const answer = ask.data

  const run = (raw: string) => {
    const text = raw.trim()
    if (!text || aiDisabled || ask.isPending) return
    setQuestion(text)
    ask.mutate(text)
  }

  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-2 space-y-0 p-4 md:p-6">
        <CardTitle className="flex items-center gap-2 text-base font-medium">
          <Sparkles className="size-4 text-primary" aria-hidden="true" />
          {t('grainqa.qa.title')}
        </CardTitle>
        <Can perm="grainqa:edit">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="min-h-11 shrink-0 md:min-h-0"
            disabled={aiDisabled}
            onClick={() => setAdviceOpen(true)}
          >
            <FileText aria-hidden="true" />
            {t('grainqa.advice.open')}
          </Button>
        </Can>
      </CardHeader>

      <CardContent className="flex flex-col gap-3">
        {aiDisabled ? (
          <div role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-warning">
            {t('grainqa.qa.aiDisabled')}
          </div>
        ) : null}

        <Textarea
          value={question}
          onChange={(e) => setQuestion(e.target.value.slice(0, MAX_LEN))}
          maxLength={MAX_LEN}
          rows={3}
          placeholder={t('grainqa.qa.placeholder')}
          aria-label={t('grainqa.qa.placeholder')}
          disabled={aiDisabled}
        />

        <div className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
          <span className="num text-xs text-muted-foreground">
            {t('grainqa.qa.counter', { curr: question.length, max: MAX_LEN })}
          </span>
          <Can perm="grainqa:edit">
            <Button
              type="button"
              className="min-h-11 w-full md:min-h-0 md:w-auto"
              disabled={aiDisabled || ask.isPending || question.trim().length === 0}
              onClick={() => run(question)}
            >
              {ask.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Send aria-hidden="true" />}
              {ask.isPending ? t('grainqa.qa.asking') : t('grainqa.qa.ask')}
            </Button>
          </Can>
        </div>

        <Can perm="grainqa:edit">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs text-muted-foreground">{t('grainqa.qa.quickLabel')}</span>
            {QUICK_KEYS.map((key) => (
              <Button
                key={key}
                type="button"
                variant="secondary"
                size="sm"
                className="min-h-11 md:min-h-0"
                disabled={aiDisabled || ask.isPending}
                onClick={() => run(t(key))}
              >
                {t(key)}
              </Button>
            ))}
          </div>
        </Can>

        {ask.isPending ? (
          <div className="space-y-2 rounded-lg border border-border bg-muted/40 p-4">
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-5/6" />
          </div>
        ) : answer ? (
          <QaAnswerView answer={answer} />
        ) : null}
      </CardContent>

      <GrainqaAdviceDialog open={adviceOpen} onOpenChange={setAdviceOpen} />
    </Card>
  )
}