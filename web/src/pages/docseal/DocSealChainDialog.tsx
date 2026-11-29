import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { useDocSealChain, useDocSealSpec, type DocSummary } from './api'
import { SigBadge } from './SigBadge'

export interface DocSealChainDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  row: DocSummary | null
}

function short(h: string) {
  return h ? h.slice(0, 16) + '…' : '—'
}

/** 单证留痕链（只读）：按版本展示摘要 / 前驱摘要，并给出链自洽校验结果与留痕口径。 */
export function DocSealChainDialog({ open, onOpenChange, row }: DocSealChainDialogProps) {
  const { t } = useTranslation()
  const { data: spec } = useDocSealSpec()
  const { data: chain } = useDocSealChain(row?.module ?? '', row?.docKey ?? '', open && !!row)

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('docseal.chain.title')}
      description={row ? row.module + ' · ' + row.docKey : ''}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-3">
        {chain ? (
          <>
            <div className="flex flex-wrap items-center gap-2 text-sm">
              <Badge variant={chain.verified ? 'success' : 'destructive'}>
                {t(chain.verified ? 'docseal.chainVerified' : 'docseal.chainBroken')}
              </Badge>
              <span className="text-muted-foreground">{(chain.algorithms?.length ? chain.algorithms : [chain.algorithm]).join(' / ')}</span>
              <SigBadge state={chain.sigState} />
              <span className="text-xs text-muted-foreground">
                {t('docseal.sig.count', { signed: chain.signedCount, total: chain.versions.length })}
              </span>
            </div>
            <ul className="flex flex-col gap-1">
              {chain.versions.map((v) => (
                <li key={v.version} className="flex flex-wrap items-center gap-2 rounded-md border border-border p-2 text-xs">
                  <span className="num text-muted-foreground">v{v.version}</span>
                  <Badge variant="outline">{v.alg}</Badge>
                  <SigBadge state={v.sigState} alg={v.sigAlg} title={v.signature} />
                  <span className="num" title={v.hash}>{short(v.hash)}</span>
                  <span className="text-muted-foreground">←</span>
                  <span className="num text-muted-foreground" title={v.prev}>{short(v.prev)}</span>
                </li>
              ))}
            </ul>
          </>
        ) : (
          <p className="text-sm text-muted-foreground">{t('docseal.chain.empty')}</p>
        )}
        {spec ? (
          <div className="flex flex-col gap-1">
            <p className="text-sm font-medium text-foreground">{t('docseal.spec.title')}</p>
            <ul className="flex flex-col gap-1 text-xs text-muted-foreground">
              {spec.rule.map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
            <p className="text-xs text-muted-foreground">{spec.note}</p>
          </div>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
