import { useState } from 'react'
import { Loader2, Search, Send, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Can } from '@/framework/auth/Can'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/framework/ui/card'
import { Skeleton } from '@/framework/ui/skeleton'
import { Textarea } from '@/framework/ui/textarea'
import { useKbAsk, useKbStatus, type KbAnswer, type KbHit } from './api'

const MAX_LEN = 200

function HitList({ hits }: { hits: KbHit[] }) {
  const { t } = useTranslation()
  if (hits.length === 0) {
    return <p className="text-sm text-muted-foreground">{t('kb.qa.hitsEmpty')}</p>
  }
  return (
    <div className="flex flex-col gap-2">
      {hits.map((hit, i) => (
        <div key={`${hit.docId}-${i}`} className="rounded-lg border border-border bg-background p-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="num text-xs text-muted-foreground">[{i + 1}]</span>
            <span className="text-sm font-medium text-foreground">{hit.title}</span>
            <Badge variant="secondary">{hit.category || t('kb.qa.uncategorized')}</Badge>
            <span className="num ms-auto text-xs text-muted-foreground">{t('kb.qa.score', { score: hit.score.toFixed(2) })}</span>
          </div>
          <p className="mt-1 whitespace-pre-wrap text-sm leading-relaxed text-muted-foreground">{hit.snippet}</p>
        </div>
      ))}
    </div>
  )
}

function AnswerView({ answer }: { answer: KbAnswer }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col gap-3">
      {answer.enabled ? (
        <div className="rounded-lg border border-border bg-muted/40 p-4">
          <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">{answer.answer || '-'}</p>
        </div>
      ) : (
        <div role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-warning">
          {t('kb.qa.aiDisabled')}
        </div>
      )}
      <div className="flex flex-col gap-2">
        <p className="text-xs font-medium text-muted-foreground">{t('kb.qa.hits', { n: answer.hits.length })}</p>
        <HitList hits={answer.hits} />
      </div>
    </div>
  )
}

/** 智能问答面板：提问 → 命中片段列表（标题 / 分类 / 评分 / 片段）+ AI 答案 + 引用。 */
export function KbAskPanel() {
  const { t } = useTranslation()
  const status = useKbStatus()
  const ask = useKbAsk()
  const [question, setQuestion] = useState('')
  const answer = ask.data

  const run = () => {
    const text = question.trim()
    if (!text || ask.isPending) return
    ask.mutate({ question: text })
  }

  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-2 space-y-0 p-4 md:p-6">
        <CardTitle className="flex items-center gap-2 text-base font-medium">
          <Sparkles className="size-4 text-primary" aria-hidden="true" />
          {t('kb.qa.title')}
        </CardTitle>
        {status.data ? (
          <span className="num text-xs text-muted-foreground">
            {t('kb.qa.index', { docs: status.data.docs, chunks: status.data.chunks })}
          </span>
        ) : null}
      </CardHeader>

      <CardContent className="flex flex-col gap-3">
        {status.data && !status.data.enabled ? (
          <div role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-warning">
            {t('kb.qa.aiDisabled')}
          </div>
        ) : null}

        <Textarea
          value={question}
          onChange={(e) => setQuestion(e.target.value.slice(0, MAX_LEN))}
          maxLength={MAX_LEN}
          rows={3}
          placeholder={t('kb.qa.placeholder')}
          aria-label={t('kb.qa.placeholder')}
        />

        <div className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
          <span className="num text-xs text-muted-foreground">
            {t('kb.qa.counter', { curr: question.length, max: MAX_LEN })}
          </span>
          <Can perm="kb:list">
            <Button
              type="button"
              className="min-h-11 w-full md:min-h-0 md:w-auto"
              disabled={ask.isPending || question.trim().length === 0}
              onClick={run}
            >
              {ask.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Send aria-hidden="true" />}
              {ask.isPending ? t('kb.qa.asking') : t('kb.qa.ask')}
            </Button>
          </Can>
        </div>

        {ask.isPending ? (
          <div className="space-y-2 rounded-lg border border-border bg-muted/40 p-4">
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-5/6" />
          </div>
        ) : answer ? (
          <AnswerView answer={answer} />
        ) : (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <Search className="size-4" aria-hidden="true" />
            {t('kb.qa.hint')}
          </p>
        )}
      </CardContent>
    </Card>
  )
}